package forms

import (
	"cmp"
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

const maxBody = 256 << 10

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
	installed := slices.ContainsFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == ClassKey })
	saved := []entry{}
	for page := 1; installed; page++ {
		list, err := f.host.ListObjects(r.Context(), access, bundle.ObjectFilter{ClassKey: ClassKey, Page: page, PerPage: 100})
		if errors.Is(err, bundle.ErrForbidden) {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, object := range list.Items {
			saved = append(saved, entry{ID: object.ID, Title: cmp.Or(readContent(object.Data).Title, object.Key), Published: object.Published})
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
	return map[string]any{
		"installed": installed, "forms": saved,
		"types": translated(f.typeList), "checks": translated(f.checkList), "targets": translated(f.targetList),
	}, nil
}

// document is a form as the builder edits it. Base is the state it started
// from, so that nobody overwrites the work of others.
type document struct {
	ID          int64           `json:"id"`
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Target      string          `json:"target"`
	SubmitLabel string          `json:"submit_label"`
	Message     string          `json:"message"`
	Fields      json.RawMessage `json:"fields"`
	Base        string          `json:"base"`
	Published   bool            `json:"published"`
	Publish     bool            `json:"publish,omitempty"`
}

func (d document) content() content {
	return content{Title: strings.TrimSpace(d.Title), Target: d.Target, SubmitLabel: strings.TrimSpace(d.SubmitLabel), Message: strings.TrimSpace(d.Message), Fields: string(d.Fields)}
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
	saved := readContent(state.Data)
	fields := json.RawMessage(saved.Fields)
	if !json.Valid(fields) {
		fields = json.RawMessage("[]")
	}
	return document{ID: id, Key: state.Key, Title: saved.Title, Target: saved.Target, SubmitLabel: saved.SubmitLabel,
		Message: saved.Message, Fields: fields, Base: saved.fingerprint(), Published: state.Published}, nil
}

// check validates the form and returns the preview as visitors will see it.
func (f *Forms) check(r *http.Request, _ bundle.Access) (any, error) {
	var input document
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	d, err := f.Definition("preview", string(input.Fields))
	if err != nil {
		return nil, err
	}
	if label := strings.TrimSpace(input.SubmitLabel); label != "" {
		d.SubmitLabel(label)
	}
	html := d.Render(form.RenderState{
		Preview: true, Emitted: map[string]bool{"js": true},
		Locale: form.Locale{Language: r.Header.Get("X-Tonkago-Language")},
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

// save writes the object with the rights of the user, like the object editor.
func (f *Forms) save(r *http.Request, access bundle.Access) (any, error) {
	var input document
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	next := input.content()
	if next.Title == "" || len(next.Title) > 200 || len(next.SubmitLabel) > 100 || len(next.Message) > 500 {
		return nil, refuse(http.StatusUnprocessableEntity, "Enter a title and keep the texts short.")
	}
	if _, err := f.Definition("draft", next.Fields); err != nil {
		return nil, err
	}
	if next.Target != "" || input.Publish {
		if _, err := f.build(next, Info{ID: input.ID, Key: input.Key, Title: next.Title}); err != nil {
			var problem *Problem
			if errors.As(err, &problem) {
				return nil, err
			}
			slog.WarnContext(r.Context(), "form target refused", "target", next.Target, "error", err)
			return nil, refuse(http.StatusUnprocessableEntity, "The destination does not fit these fields.")
		}
	}
	host, ok := f.host.(bundle.ObjectImportHost)
	if !ok {
		return nil, errors.New("forms: the core version is too old")
	}
	row := bundle.ObjectImport{ClassKey: ClassKey, ID: input.ID, Data: next.data(), Publish: input.Publish}
	if input.ID > 0 {
		state, err := f.state(r, access, input.ID)
		if err != nil {
			return nil, err
		}
		if state.Locked || readContent(state.Data).fingerprint() != input.Base {
			return nil, bundle.ErrConflict
		}
	} else {
		if !objectKey.MatchString(input.Key) {
			return nil, refuse(http.StatusUnprocessableEntity, "The key has only lowercase letters, digits and hyphens.")
		}
		existing, err := host.ObjectID(r.Context(), access, Folder+"/"+input.Key)
		if err != nil {
			return nil, err
		}
		if existing > 0 {
			return nil, refuse(http.StatusConflict, "Another form already uses this key.")
		}
		if _, err := f.host.EnsureFolder(r.Context(), access, Folder); err != nil {
			return nil, err
		}
		row.ParentPath, row.Key = Folder, input.Key
	}
	result, err := host.ImportObject(r.Context(), access, row, false)
	if err != nil {
		return nil, err
	}
	if input.Publish && result.Action == "unchanged" {
		// The import has nothing to write when the draft is saved already.
		if err := f.host.PublishObject(r.Context(), access, result.ID); err != nil {
			return nil, err
		}
	}
	state, err := f.state(r, access, result.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": result.ID, "key": state.Key, "base": next.fingerprint(), "published": state.Published}, nil
}

// setup installs the object class. It needs the right to manage classes.
func (f *Forms) setup(r *http.Request, access bundle.Access) (any, error) {
	host, ok := f.host.(bundle.SchemaHost)
	if !ok {
		return nil, errors.New("forms: the core version is too old")
	}
	if err := host.InstallSchema(r.Context(), access, schema()); err != nil {
		return nil, err
	}
	return map[string]any{"installed": true}, nil
}

func schema() bundle.Schema {
	return bundle.Schema{Classes: []bundle.SchemaClass{{
		Key: ClassKey, Name: "FormDefinition", GroupName: "Forms", Icon: "dynamic_form",
		Definition: json.RawMessage(`{"fields":[
			{"name":"title","type":"input","required":true,"title":"Title"},
			{"name":"target","type":"input","title":"Destination","tooltip":"Edit this form in the form builder."},
			{"name":"submit_label","type":"input","title":"Button text"},
			{"name":"message","type":"input","title":"Message after sending"},
			{"name":"fields","type":"textarea","required":true,"title":"Fields (JSON)"}
		]}`),
	}}}
}
