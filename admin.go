package forms

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const maxBody = 512 << 10

var objectKey = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// refusal is an answer for the user, Text is English.
type refusal struct {
	Status int
	Text   string
	Field  int
}

func (r *refusal) Error() string { return r.Text }

func refuse(status int, text string) error { return &refusal{Status: status, Text: text} }

// answer writes the result as JSON or explains the error in the language of
// the user. Causes that the user cannot change go to the log.
func (f *Forms) answer(handle func(*http.Request, bundle.Access) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		status, body := http.StatusOK, any(nil)
		access, err := bundle.Access{}, bundle.ErrNoAccess
		if f.host != nil {
			access, err = f.host.AccessFromRequest(r)
		}
		if err == nil {
			body, err = handle(r, access)
		}
		if err != nil {
			problem := f.explain(r, err)
			status = problem.Status
			body = map[string]any{"error": bundle.Translator(r)(problem.Text), "field": problem.Field}
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

func (f *Forms) explain(r *http.Request, err error) *refusal {
	var known *refusal
	var problem *Problem
	switch {
	case errors.As(err, &known):
		return known
	case errors.As(err, &problem):
		return &refusal{Status: http.StatusUnprocessableEntity, Text: problem.Text, Field: problem.Field}
	case errors.Is(err, bundle.ErrNoAccess), errors.Is(err, bundle.ErrForbidden):
		return &refusal{Status: http.StatusForbidden, Text: "You do not have the rights for this."}
	case errors.Is(err, bundle.ErrNotFound):
		return &refusal{Status: http.StatusNotFound, Text: "The form was not found."}
	case errors.Is(err, bundle.ErrConflict):
		return &refusal{Status: http.StatusConflict, Text: "The form was changed or is locked. Open it again."}
	}
	slog.ErrorContext(r.Context(), "form builder request failed", "path", r.URL.Path, "error", err)
	return &refusal{Status: http.StatusInternalServerError, Text: "The server could not finish the request."}
}

func readJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return refuse(http.StatusBadRequest, "The request is not valid.")
	}
	return nil
}

type entry struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Published bool   `json:"published"`
}

// start is what the builder needs to open.
func (f *Forms) start(r *http.Request, access bundle.Access) (any, error) {
	classes, err := f.host.Classes(r.Context())
	if err != nil {
		return nil, err
	}
	// Forms of an older version are listed before the update too.
	exists := slices.ContainsFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == ClassKey })
	saved := []entry{}
	for page := 1; exists; page++ {
		list, err := f.host.ListObjects(r.Context(), access, bundle.ObjectFilter{ClassKey: ClassKey, Page: page, PerPage: 100})
		if errors.Is(err, bundle.ErrForbidden) {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, object := range list.Items {
			saved = append(saved, entry{ID: object.ID, Title: cmp.Or(readContent(object.Data, "").Title, object.Key), Published: object.Published})
		}
		if len(list.Items) == 0 || int64(len(saved)) >= list.Total {
			break
		}
	}
	slices.SortFunc(saved, func(a, b entry) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	t := bundle.Translator(r)
	translated := func(list []choice) []choice {
		out := make([]choice, len(list))
		for i, c := range list {
			c.Label = t(c.Label)
			out[i] = c
		}
		return out
	}
	languages, err := f.siteLanguages(r.Context())
	if err != nil {
		return nil, err
	}
	entryClasses, err := f.entryClasses(r.Context(), access, classes)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"classes": entryClasses, "fits": f.typesFor(),
		"manage_classes": access.Has(permissionClasses),
		// Saving creates or updates the classes for those who may do that.
		"can_save": access.Has(permissionClasses) || f.complete(r, access, classes, formClass()),
		"forms":    saved, "languages": languages,
		"captcha": f.captcha(r, access),
		"types":   translated(f.typeList), "checks": translated(f.checkList), "targets": translated(f.targetList),
	}, nil
}

type language struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// siteLanguages lists the active languages, the default one first.
func (f *Forms) siteLanguages(ctx context.Context) ([]language, error) {
	known, err := f.host.Languages(ctx)
	if err != nil {
		return nil, err
	}
	out := []language{}
	for _, l := range known {
		if l.IsDefault {
			out = slices.Insert(out, 0, language{Code: l.Code, Name: l.Name, Default: true})
		} else if l.Active {
			out = append(out, language{Code: l.Code, Name: l.Name})
		}
	}
	return out, nil
}

// complete tells whether the class exists with all fields of this version.
func (f *Forms) complete(r *http.Request, access bundle.Access, classes []bundle.ClassInfo, wanted bundle.SchemaClass) bool {
	i := slices.IndexFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == wanted.Key })
	if i < 0 {
		return false
	}
	host, ok := f.host.(bundle.ObjectQueryHost)
	if !ok {
		return true
	}
	detail, err := host.ClassDetail(r.Context(), access, classes[i].ID)
	if err != nil || detail == nil {
		return true // the user may not see the class, saving explains it
	}
	var definition struct {
		Fields []struct{ Name string }
	}
	_ = json.Unmarshal(wanted.Definition, &definition) // constant
	for _, field := range definition.Fields {
		if !slices.ContainsFunc(detail.Fields, func(c bundle.ClassField) bool { return c.Name == field.Name }) {
			return false
		}
	}
	return true
}

type captchaView struct {
	Provider  string  `json:"provider"`
	SiteKey   string  `json:"site_key"`
	Secret    string  `json:"secret,omitempty"`
	SecretSet bool    `json:"secret_set"`
	MinScore  float64 `json:"min_score"`
	Fixed     bool    `json:"fixed"`
	// Editable tells that the user may change it.
	Editable bool `json:"editable"`
}

// captcha is the CAPTCHA of the website without its secret key, nil when the
// core cannot tell.
func (f *Forms) captcha(r *http.Request, access bundle.Access) *captchaView {
	host, ok := f.host.(bundle.CaptchaHost)
	if !ok {
		return nil
	}
	saved, err := host.Captcha(r.Context(), access)
	if err != nil {
		slog.WarnContext(r.Context(), "captcha setting not readable", "error", err)
		return nil
	}
	return &captchaView{Provider: saved.Provider, SiteKey: saved.SiteKey, SecretSet: saved.SecretSet, MinScore: saved.MinScore, Fixed: saved.Fixed, Editable: access.Has("settings.manage")}
}

// saveCaptcha needs the right to change system settings, the host checks it.
func (f *Forms) saveCaptcha(r *http.Request, access bundle.Access) (any, error) {
	var input captchaView
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	host, ok := f.host.(bundle.CaptchaHost)
	if !ok {
		return nil, errors.New("forms: the core version is too old")
	}
	err := host.SaveCaptcha(r.Context(), access, bundle.CaptchaSettings{Provider: input.Provider, SiteKey: input.SiteKey, Secret: input.Secret, MinScore: input.MinScore})
	var invalid *bundle.CaptchaError
	switch {
	case errors.As(err, &invalid):
		text := map[string]string{"site_key": captchaSiteKeyText, "secret": captchaSecretText, "min_score": captchaScoreText}[invalid.Field]
		return nil, refuse(http.StatusUnprocessableEntity, cmp.Or(text, captchaProviderText))
	case errors.Is(err, bundle.ErrConflict):
		return nil, refuse(http.StatusConflict, "The server configuration sets the CAPTCHA. It cannot be changed here.")
	case err != nil:
		return nil, err
	}
	return f.captcha(r, access), nil
}

const (
	captchaProviderText = "Choose a CAPTCHA provider."
	captchaSiteKeyText  = "The site key is not valid."
	captchaSecretText   = "Enter the secret key of this provider. The current one is missing or was not accepted."
	captchaScoreText    = "The score is a number from 0 to 1."
)

// document is a form as the builder edits it. Base is the state it started
// from, so that nobody overwrites the work of others.
type document struct {
	ID          int64           `json:"id"`
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	SubmitLabel string          `json:"submit_label"`
	Fields      json.RawMessage `json:"fields"`
	// Translations is what differs in other languages.
	Translations   map[string]formTexts `json:"translations"`
	SingleLanguage bool                 `json:"single_language"`
	delivery
	Base      string `json:"base"`
	Published bool   `json:"published"`
	Publish   bool   `json:"publish,omitempty"`
	// Language is the language of the preview, "" for the default one.
	Language string `json:"language,omitempty"`
}

func (d document) content() content {
	steps := d.delivery
	steps.Message, steps.Redirect, steps.MailTo = strings.TrimSpace(steps.Message), strings.TrimSpace(steps.Redirect), strings.TrimSpace(steps.MailTo)
	if folder, ok := cleanFolder(steps.EntryFolder); ok {
		steps.EntryFolder = folder
	}
	translations := map[string]formTexts{}
	for language, texts := range d.Translations {
		texts = formTexts{SubmitLabel: strings.TrimSpace(texts.SubmitLabel), Message: strings.TrimSpace(texts.Message), Redirect: strings.TrimSpace(texts.Redirect), Mail: texts.Mail, Confirm: texts.Confirm}
		if texts != (formTexts{}) {
			translations[language] = texts
		}
	}
	return content{Title: strings.TrimSpace(d.Title), SubmitLabel: strings.TrimSpace(d.SubmitLabel), Fields: string(d.Fields), Translations: translations, SingleLanguage: d.SingleLanguage, delivery: steps}
}

func (c content) fingerprint() string {
	data, _ := json.Marshal(c) // only strings
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// state loads the newest draft of a form that the user may view.
func (f *Forms) state(r *http.Request, access bundle.Access, id int64) (*bundle.ObjectState, error) {
	host, ok := f.host.(bundle.ObjectStateHost)
	if !ok {
		return nil, errors.New("forms: the core version is too old")
	}
	state, err := host.ObjectState(r.Context(), access, id)
	if err != nil {
		return nil, err
	}
	if state == nil || state.ClassKey != ClassKey {
		return nil, bundle.ErrNotFound
	}
	return state, nil
}

func (f *Forms) open(r *http.Request, access bundle.Access) (any, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		return nil, bundle.ErrNotFound
	}
	state, err := f.state(r, access, id)
	if err != nil {
		return nil, err
	}
	language, err := f.defaultLanguage(r.Context())
	if err != nil {
		return nil, err
	}
	saved := readContent(state.Data, language)
	fields := json.RawMessage(saved.Fields)
	if !json.Valid(fields) {
		fields = json.RawMessage("[]")
	}
	return document{ID: id, Key: state.Key, Title: saved.Title, SubmitLabel: saved.SubmitLabel, Translations: saved.Translations, SingleLanguage: saved.SingleLanguage, delivery: saved.delivery, Fields: fields, Base: saved.fingerprint(), Published: state.Published}, nil
}

// check validates the form and returns the preview as visitors will see it.
func (f *Forms) check(r *http.Request, _ bundle.Access) (any, error) {
	var input document
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	languages := f.languages(r.Context(), input.Language)
	d, err := f.definition("preview", string(input.Fields), languages)
	if err != nil {
		return nil, err
	}
	if label := input.content().in(languages).SubmitLabel; label != "" {
		d.SubmitLabel(label)
	}
	html := d.Render(form.RenderState{
		Preview: true, Emitted: map[string]bool{"js": true},
		Locale: form.Locale{Language: cmp.Or(input.Language, r.Header.Get("X-Tonkago-Language"))},
	})
	return map[string]any{"html": string(html)}, nil
}

// test tries a regular expression with the engine that checks submissions.
func (f *Forms) test(r *http.Request, _ bundle.Access) (any, error) {
	var input struct {
		Pattern string `json:"pattern"`
		Value   string `json:"value"`
	}
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	pattern, ok := compilePattern(input.Pattern)
	if !ok {
		return nil, &Problem{Text: "The regular expression is not valid."}
	}
	return map[string]any{"match": pattern.MatchString(strings.TrimSpace(input.Value))}, nil
}

// install creates the classes that the form needs, or adds the fields that an
// older version lacks. The host checks the right to manage classes, others get
// told whom to ask.
func (f *Forms) install(r *http.Request, access bundle.Access, form content) error {
	classes, err := f.host.Classes(r.Context())
	if err != nil {
		return err
	}
	wanted := []bundle.SchemaClass{formClass()}
	if form.Entries && form.EntryClass == "" {
		wanted = append(wanted, submissionClass())
	}
	wanted = slices.DeleteFunc(wanted, func(class bundle.SchemaClass) bool { return f.complete(r, access, classes, class) })
	if len(wanted) == 0 {
		return nil
	}
	host, ok := f.host.(bundle.SchemaHost)
	if !ok {
		return errors.New("forms: the core version is too old")
	}
	err = host.InstallSchema(r.Context(), access, bundle.Schema{Classes: wanted})
	if errors.Is(err, bundle.ErrForbidden) || errors.Is(err, bundle.ErrNoAccess) {
		return refuse(http.StatusForbidden, "The object classes for forms are missing or from an older version. Someone with the right to manage classes has to save this form once.")
	}
	return err
}

// formClass stores the forms themselves. Only what differs between languages
// is translatable. An existing class gets new fields but not the layout.
func formClass() bundle.SchemaClass {
	return bundle.SchemaClass{
		Key: ClassKey, Name: "FormDefinition", GroupName: "Forms", Icon: "dynamic_form",
		Definition: json.RawMessage(`{"fields":[
			{"name":"title","type":"input","required":true,"title":"Title"},
			{"name":"fields","type":"textarea","required":true,"title":"Fields (JSON)","tooltip":"Edit this form in the form builder."},
			{"name":"language","type":"input","title":"Language of the texts in the fields"},
			{"name":"single_language","type":"checkbox","title":"One language only"},
			{"name":"button_text","type":"input","localized":true,"title":"Button text"},
			{"name":"success_message","type":"input","localized":true,"title":"Message after sending"},
			{"name":"success_page","type":"input","localized":true,"title":"Page after sending"},
			{"name":"notification_email","type":"relations","localized":true,"max_items":1,"allowed":["document"],"allowed_document_types":["email"],"title":"E-mail document"},
			{"name":"mail_to","type":"input","title":"Recipients"},
			{"name":"reply_field","type":"input","title":"Field for replies"},
			{"name":"confirmation_email","type":"relations","localized":true,"max_items":1,"allowed":["document"],"allowed_document_types":["email"],"title":"Confirmation e-mail"},
			{"name":"confirm_field","type":"input","title":"Confirmation to this field"},
			{"name":"entries","type":"checkbox","title":"Save submissions"},
			{"name":"entry_class","type":"input","title":"Object class of the submissions"},
			{"name":"entry_folder","type":"input","title":"Folder of the submissions"},
			{"name":"target","type":"input","title":"Destination"},
			{"name":"captcha","type":"checkbox","title":"CAPTCHA"}
		],"layout":[
			{"type":"panel","title":"Form","children":[{"type":"field","field":"title"},{"type":"field","field":"fields"},{"type":"field","field":"language"},{"type":"field","field":"single_language"}]},
			{"type":"panel","title":"After sending","children":[{"type":"field","field":"button_text"},{"type":"field","field":"success_message"},{"type":"field","field":"success_page"}]},
			{"type":"panel","title":"E-mails","children":[{"type":"field","field":"notification_email"},{"type":"field","field":"mail_to"},{"type":"field","field":"reply_field"},{"type":"field","field":"confirmation_email"},{"type":"field","field":"confirm_field"}]},
			{"type":"panel","title":"Submissions","children":[{"type":"field","field":"entries"},{"type":"field","field":"entry_class"},{"type":"field","field":"entry_folder"},{"type":"field","field":"target"},{"type":"field","field":"captcha"}]}
		]}`),
	}
}

// submissionClass stores submissions of forms without an own class.
func submissionClass() bundle.SchemaClass {
	return bundle.SchemaClass{
		Key: EntryClassKey, Name: "FormEntry", GroupName: "Forms", Icon: "inbox",
		Definition: json.RawMessage(`{"fields":[
			{"name":"form","type":"input","title":"Form"},
			{"name":"summary","type":"textarea","title":"Submission"},
			{"name":"values","type":"textarea","title":"Values (JSON)"}
		]}`),
	}
}
