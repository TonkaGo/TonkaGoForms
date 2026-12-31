package forms

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// save writes the object with the rights of the user, like the object editor.
func (f *Forms) save(r *http.Request, access bundle.Access) (any, error) {
	var input document
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	language, err := f.defaultLanguage(r.Context())
	if err != nil {
		return nil, err
	}
	next := input.content()
	delete(next.Translations, language) // the form itself has these texts
	if err := f.checkContent(next); err != nil {
		return nil, err
	}
	if err := f.checkEntries(r.Context(), access, next); err != nil {
		return nil, err
	}
	if err := f.checkRedirects(r.Context(), access, next); err != nil {
		return nil, err
	}
	mails, confirms := next.mails()
	if next.mailAllow, err = f.checkMails(r.Context(), access, mails); err != nil {
		return nil, err
	}
	if next.confirmAllow, err = f.checkMails(r.Context(), access, confirms); err != nil {
		return nil, err
	}
	if err := f.checkDelivery(r.Context(), input, next); err != nil {
		return nil, err
	}
	id, err := f.store(r, access, input, next, language)
	if err != nil {
		return nil, err
	}
	f.registerTexts(r.Context(), access, next)
	state, err := f.state(r, access, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "key": state.Key, "base": next.fingerprint(), "published": state.Published}, nil
}

// checkContent checks everything that needs no other data of the website.
func (f *Forms) checkContent(form content) error {
	if form.Title == "" || len(form.Title) > 200 || len(form.SubmitLabel) > 100 || len(form.Message) > 500 || len(form.Redirect) > 300 || len(form.MailTo) > 1000 {
		return refuse(http.StatusUnprocessableEntity, "Enter a title and keep the texts short.")
	}
	if !validLanguages(form.Translations) {
		return refuse(http.StatusUnprocessableEntity, "A translation is too long or has an unknown language.")
	}
	if _, err := f.Definition("draft", form.Fields); err != nil {
		return err
	}
	for _, texts := range form.Translations {
		if len(texts.SubmitLabel) > 100 || len(texts.Message) > 500 || len(texts.Redirect) > 300 {
			return refuse(http.StatusUnprocessableEntity, "A translation is too long or has an unknown language.")
		}
	}
	return nil
}

// checkEntries checks the class and the folder of the saved submissions.
func (f *Forms) checkEntries(ctx context.Context, access bundle.Access, form content) error {
	if !form.Entries {
		return nil
	}
	if form.EntryClass != "" {
		if err := f.checkEntryClass(ctx, access, form); err != nil {
			return err
		}
	}
	if form.EntryFolder == "" {
		return nil
	}
	if _, ok := cleanFolder(form.EntryFolder); !ok {
		return refuse(http.StatusUnprocessableEntity, "The folder starts with a slash, for example /requests/contact.")
	}
	return f.checkFolder(ctx, access, form.EntryFolder)
}

// checkRedirects checks the pages that open after sending, in all languages.
func (f *Forms) checkRedirects(ctx context.Context, access bundle.Access, form content) error {
	redirects := []string{form.Redirect}
	for _, language := range form.languages() {
		redirects = append(redirects, form.Translations[language].Redirect)
	}
	for _, redirect := range redirects {
		id, ok := pageID(redirect)
		if !ok {
			continue
		}
		visible, err := f.canSee(ctx, access, id, "document")
		if err != nil {
			return err
		}
		if !visible {
			return refuse(http.StatusUnprocessableEntity, "Choose a page of the website.")
		}
	}
	return nil
}

// checkMails checks the e-mail documents of all languages and returns those the
// form may use. The stored object keeps them as a checked relation, where the
// core verifies them again.
func (f *Forms) checkMails(ctx context.Context, access bundle.Access, mails []int64) (map[int64]bool, error) {
	allowed := map[int64]bool{}
	for _, id := range mails {
		if id == 0 {
			continue
		}
		visible, err := f.canSee(ctx, access, id, "email")
		if err != nil {
			return nil, err
		}
		if !visible {
			return nil, refuse(http.StatusUnprocessableEntity, "Choose an e-mail document.")
		}
		if id > 0 {
			allowed[id] = true
		}
	}
	return allowed, nil
}

// canSee tells whether the user may see a document of this type.
func (f *Forms) canSee(ctx context.Context, access bundle.Access, id int64, kind string) (bool, error) {
	page, err := f.host.GetDocument(ctx, access, id)
	if errors.Is(err, bundle.ErrNotFound) || errors.Is(err, bundle.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return page != nil && page.Type == kind, nil
}

// checkDelivery builds the destination of every language. Each one can have its
// own page and e-mail, so all have to work.
func (f *Forms) checkDelivery(ctx context.Context, input document, form content) error {
	versions := [][]string{nil}
	for _, language := range form.languages() {
		versions = append(versions, []string{language})
	}
	for _, languages := range versions {
		if form.Target == "" && !form.in(languages).delivers() && !input.Publish {
			continue
		}
		if _, err := f.build(ctx, form, Info{ID: input.ID, Key: input.Key, Title: form.Title}, languages); err != nil {
			if _, ok := errors.AsType[*Problem](err); ok {
				return err
			}
			slog.WarnContext(ctx, "form target refused", "target", form.Target, "error", err)
			return refuse(http.StatusUnprocessableEntity, "The destination does not fit these fields.")
		}
	}
	return nil
}

// store writes the checked form as an object and returns its ID.
func (f *Forms) store(r *http.Request, access bundle.Access, input document, form content, language string) (int64, error) {
	host, ok := f.host.(bundle.ObjectImportHost)
	if !ok {
		return 0, errors.New("forms: the core version is too old")
	}
	row := bundle.ObjectImport{ClassKey: ClassKey, ID: input.ID, Publish: input.Publish}
	var stored map[string]any
	if input.ID > 0 {
		state, err := f.unchanged(r, access, input, language)
		if err != nil {
			return 0, err
		}
		stored = state.Data
	} else {
		if err := checkNewKey(r.Context(), host, access, input.Key); err != nil {
			return 0, err
		}
		row.ParentPath, row.Key = Folder, input.Key
	}
	row.Data = form.data(language, stored)
	if err := f.install(r, access, form); err != nil {
		return 0, err
	}
	if err := f.dropRemoved(r.Context(), access, row.Data); err != nil {
		return 0, err
	}
	if row.ID == 0 {
		if err := f.ensureFormFolder(r.Context(), host, access); err != nil {
			return 0, err
		}
	}
	result, err := host.ImportObject(r.Context(), access, row, false)
	if err != nil {
		return 0, err
	}
	if input.Publish && result.Action == "unchanged" {
		// The import has nothing to write when the draft is saved already.
		if err := f.host.PublishObject(r.Context(), access, result.ID); err != nil {
			return 0, err
		}
	}
	return result.ID, nil
}

// unchanged returns the stored form. It refuses to overwrite a locked form or
// the work of somebody else.
func (f *Forms) unchanged(r *http.Request, access bundle.Access, input document, language string) (*bundle.ObjectState, error) {
	state, err := f.state(r, access, input.ID)
	if err != nil {
		return nil, err
	}
	if state.Locked || readContent(state.Data, language).fingerprint() != input.Base {
		return nil, bundle.ErrConflict
	}
	return state, nil
}

// checkNewKey refuses an invalid key and one that another form has.
func checkNewKey(ctx context.Context, host bundle.ObjectImportHost, access bundle.Access, key string) error {
	if !objectKey.MatchString(key) {
		return refuse(http.StatusUnprocessableEntity, "The key has only lowercase letters, digits and hyphens.")
	}
	existing, err := host.ObjectID(ctx, access, Folder+"/"+key)
	if err != nil {
		return err
	}
	if existing > 0 {
		return refuse(http.StatusConflict, "Another form already uses this key.")
	}
	return nil
}

// ensureFormFolder creates the folder of the forms if it is missing. That needs
// rights at the top level. Once it is there, the rights on the folder are
// enough and the import checks them.
func (f *Forms) ensureFormFolder(ctx context.Context, host bundle.ObjectImportHost, access bundle.Access) error {
	folder, err := host.ObjectID(ctx, access, Folder)
	if err != nil || folder != 0 {
		return err
	}
	_, err = f.host.EnsureFolder(ctx, access, Folder)
	return err
}
