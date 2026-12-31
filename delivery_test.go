package forms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/bundle/bundletest"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

func request(t *testing.T, f *Forms, path, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, adminRoute+"/api/"+path, strings.NewReader(body))
	r.Header.Set("X-Test-User", "1")
	w := httptest.NewRecorder()
	f.AdminHandler().ServeHTTP(w, r)
	out := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %d %q", path, w.Code, w.Body.String())
	}
	return w.Code, out
}

func TestDeliverySteps(t *testing.T) {
	f, host := testForms(t)
	save := func(steps string) int {
		t.Helper()
		code, _ := request(t, f, "save", `{"title":"T","key":"t","publish":true,"fields":[{"name":"email","kind":"email","label":"E"}],`+steps+`}`)
		return code
	}
	for name, steps := range map[string]string{
		"nothing":            `"message":"Hi"`,
		"page instead":       `"mail":41`,
		"hidden document":    `"mail":42`,
		"missing document":   `"mail":43`,
		"negative document":  `"mail":-1,"entries":true`,
		"bad address":        `"mail":40,"mail_to":"office"`,
		"header in address":  `"mail":40,"mail_to":"a@example.com\r\nBcc: b@example.com"`,
		"name in address":    `"mail":40,"mail_to":"Office <a@example.com>"`,
		"too many addresses": `"mail":40,"mail_to":"` + strings.Repeat("a@example.com,", 11) + `"`,
		"other website":      `"entries":true,"redirect":"//evil.example"`,
		"script as page":     `"entries":true,"redirect":"javascript:alert(1)"`,
		"backslash":          `"entries":true,"redirect":"/\\\\evil.example"`,
		"unknown target":     `"entries":true,"target":"other"`,
	} {
		if code := save(steps); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
	if len(host.objects) != 0 {
		t.Fatal("a refused form was written")
	}
	if code := save(`"entries":true,"mail":40,"mail_to":"a@example.com, b@example.com","redirect":"/en/thanks","captcha":true`); code != 200 {
		t.Fatalf("save = %d", code)
	}
	d, err := f.Load(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	mails := d.Mails()
	if len(mails) != 1 || mails[0].DocumentID != 40 || len(mails[0].To) != 2 || mails[0].ReplyToField != "email" || mails[0].ToField != "" || mails[0].Optional {
		t.Errorf("mail = %+v", mails)
	}
	if _, redirect := d.Success(); redirect != "/en/thanks" || !d.Security().Captcha {
		t.Errorf("redirect %q, captcha %v", redirect, d.Security().Captcha)
	}
}

func TestEntriesAreSaved(t *testing.T) {
	f, host := testForms(t)
	d, err := f.build(t.Context(), content{Title: "Tour", Entries: true, Fields: `[
		{"name":"name","kind":"text","label":"Name"},
		{"name":"way","kind":"select","label":"Way","options":["Lake","Forest"]},
		{"name":"news","kind":"checkbox","label":"News"}]`}, Info{ID: 3, Key: "tour", Title: "Tour"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := form.NewSubmission(d.Name(), form.Locale{}, map[string]any{"name": "<b>Ada</b>", "way": "Lake", "news": true})
	for _, hook := range d.BeforeHooks() {
		if err := hook(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	if len(host.entries) != 1 || host.folders[0] != EntryFolder+"/tour" {
		t.Fatalf("entries = %+v in %v", host.entries, host.folders)
	}
	entry := host.entries[0]
	if entry.Published || entry.ClassKey != EntryClassKey || !objectKey.MatchString(entry.Key) {
		t.Errorf("entry = %+v", entry)
	}
	if entry.Data["summary"] != "Name: <b>Ada</b>\nWay: Lake\nNews: ✓" || !json.Valid([]byte(entry.Data["values"].(string))) {
		t.Errorf("data = %q", entry.Data)
	}
}

func TestLayout(t *testing.T) {
	d, err := Definition("a", `{"stack":"small","fields":[{"name":"zip","kind":"text","label":"Z","width":4}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if html := string(d.Render(form.RenderState{})); !strings.Contains(html, "--from-small") || !strings.Contains(html, "form-col-4") {
		t.Error(html)
	}
	for name, source := range map[string]string{
		"width": `[{"name":"a","kind":"text","label":"A","width":5}]`, "stack": `{"stack":"huge","fields":[{"name":"a","kind":"text","label":"A"}]}`,
		"unknown": `{"css":"x","fields":[{"name":"a","kind":"text","label":"A"}]}`, "no fields": `{"stack":"small"}`, "twice": `{"fields":[]} {}`,
	} {
		var problem *Problem
		if _, err := Definition("a", source); !errors.As(err, &problem) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCaptchaSettings(t *testing.T) {
	f, host := testForms(t)
	good := `{"provider":"turnstile","site_key":"0123456789","secret":"key-that-stays-here"}`
	host.forbidden = true
	if code, _ := request(t, f, "captcha", good); code != http.StatusForbidden {
		t.Errorf("without the right = %d", code)
	}
	host.forbidden = false
	if code, body := request(t, f, "captcha", `{"provider":"turnstile","site_key":"0123456789","secret":"wrong"}`); code != 422 || !strings.Contains(body["error"].(string), "secret key") {
		t.Errorf("wrong key = %d %v", code, body)
	}
	code, body := request(t, f, "captcha", good)
	if code != 200 || body["secret_set"] != true || body["provider"] != "turnstile" {
		t.Fatalf("save = %d %v", code, body)
	}
	if text, _ := json.Marshal(body); strings.Contains(string(text), "key-that-stays-here") {
		t.Error("the answer shows the secret key")
	}
}

// An installation with the classes of an older version has to update them.
func TestOldClassesNeedAnUpdate(t *testing.T) {
	f, host := testForms(t)
	host.objects[5] = &bundle.ObjectState{ID: 5, ClassKey: ClassKey, Data: map[string]any{"title": "Saved before"}}
	r := httptest.NewRequest(http.MethodGet, adminRoute+"/api/start", nil)
	r.Header.Set("X-Test-User", "1")
	for _, old := range []bool{false, true} {
		host.old = old
		w := httptest.NewRecorder()
		f.AdminHandler().ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), `"can_save":true`) == old {
			t.Errorf("old=%v: %s", old, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"title":"Saved before"`) {
			t.Error("saved forms disappear until the update")
		}
	}
}

// Saving creates only the classes that the form needs.
func TestSavingCreatesTheClasses(t *testing.T) {
	f, host := testForms(t)
	installed := func() []string {
		var keys []string
		for _, schema := range host.schemas {
			if err := bundletest.CheckSchema(schema); err != nil {
				t.Error(err)
			}
			for _, class := range schema.Classes {
				keys = append(keys, class.Key)
			}
		}
		host.schemas = nil
		return keys
	}
	save := func(key, more string) (int, map[string]any) {
		t.Helper()
		return request(t, f, "save", `{"title":"Contact","key":"`+key+`","fields":`+oneField+more+`}`)
	}
	host.installed = nil
	host.forbidden = true
	if code, body := save("contact", ""); code != http.StatusForbidden || !strings.Contains(fmt.Sprint(body["error"]), "manage classes") {
		t.Errorf("without the right = %d %v", code, body)
	}
	if len(host.folders)+len(host.objects) != 0 {
		t.Error("a refused form left something behind")
	}
	host.forbidden = false
	if code, body := save("contact", `,"publish":true`); code != http.StatusUnprocessableEntity || len(host.schemas) != 0 {
		t.Errorf("an invalid form creates classes: %d %v", code, body)
	}
	for _, step := range []struct {
		key, more string
		want      []string
	}{
		{"contact", "", []string{ClassKey}},
		{"second", "", nil},
		{"third", `,"entries":true`, []string{EntryClassKey}},
		{"fourth", `,"entries":true`, nil},
	} {
		if code, body := save(step.key, step.more); code != http.StatusOK {
			t.Fatalf("%s = %d %v", step.key, code, body)
		}
		if got := installed(); !slices.Equal(got, step.want) {
			t.Errorf("%s creates %v, want %v", step.key, got, step.want)
		}
	}
	if len(host.folders) != 1 {
		t.Errorf("an existing folder is created again: %v", host.folders)
	}
	host.old = true
	if code, body := save("fifth", ""); code != http.StatusOK || !slices.Equal(installed(), []string{ClassKey}) {
		t.Errorf("an old class stays old: %d %v", code, body)
	}
}

// The host keeps the stored value of a field that is missing or nil.
func TestClearedValuesAreWritten(t *testing.T) {
	for name, value := range (content{}).data() {
		if value == nil {
			t.Errorf("%s cannot be cleared", name)
		}
	}
	if saved := readContent(content{delivery: delivery{Mail: 40}}.data()); saved.Mail != 40 {
		t.Errorf("mail = %d", saved.Mail)
	}
}

// The e-mail documents are stored as one checked relation, so the core
// verifies the view right on every save, and a form sends only to an
// e-mail document from that checked set.
func TestMailDocumentIsACheckedReference(t *testing.T) {
	// The builder stores the default and the per-language e-mail
	// documents together in the relation.
	saved := content{Mail: 40, Translations: map[string]formTexts{"de": {Mail: 41}, "fr": {Mail: 40}}}
	list, _ := saved.data()[mailField].([]any)
	if len(list) != 2 {
		t.Fatalf("mail_document = %v", saved.data()[mailField])
	}
	if first, _ := list[0].(map[string]any); first["type"] != "document" || first["id"] != int64(40) {
		t.Errorf("default is not first: %v", list[0])
	}

	// A plain number from before the change is ignored, with a warning.
	old := map[string]any{"mail": float64(55)}
	if !needsMail(old) || readContent(old).Mail != 0 {
		t.Error("an unchecked plain number is still used")
	}

	// The object editor could put a per-language id into the
	// translations JSON without the core checking it. That id is not in
	// the checked relation, so the form must not send to it.
	f, _ := testForms(t)
	data := map[string]any{
		"title":         "T",
		"entries":       true,
		"fields":        `[{"name":"email","kind":"email","label":"E"}]`,
		"mail_document": []any{map[string]any{"type": "document", "id": int64(40)}},
		"translations":  `{"de":{"mail":99}}`,
	}
	d, err := f.build(t.Context(), readContent(data), Info{ID: 7, Key: "t", Title: "T"}, []string{"de"})
	if err != nil {
		t.Fatal(err)
	}
	for _, mail := range d.Mails() {
		if mail.DocumentID == 99 {
			t.Errorf("a smuggled e-mail document was honoured: %+v", d.Mails())
		}
	}
}

type passGuard struct{}

func (passGuard) Check(context.Context, *form.Definition, url.Values) form.Verdict {
	return form.Verdict{}
}

type fakeMail struct {
	err  error
	sent int
}

func (m *fakeMail) Send(context.Context, site.EmailMessage) (site.EmailReceipt, error) {
	m.sent++
	return site.EmailReceipt{}, m.err
}

// A visitor gets an e-mail only when the form asks for it, and only to the
// chosen e-mail field.
func TestConfirmation(t *testing.T) {
	const fields = `[{"name":"name","kind":"text","label":"N"},{"name":"email","kind":"email","label":"E"},{"name":"partner","kind":"email","label":"P"}]`
	f, host := testForms(t)
	save := func(steps string) int {
		code, _ := request(t, f, "save", `{"title":"T","key":"t","publish":true,"fields":`+fields+`,"mail":40,`+steps+`}`)
		return code
	}
	for name, steps := range map[string]string{
		"no document":      `"confirm_field":"email"`,
		"no e-mail field":  `"confirm_field":"name","confirm":40`,
		"unknown field":    `"confirm_field":"gone","confirm":40`,
		"hidden document":  `"confirm_field":"email","confirm":42`,
		"page instead":     `"confirm_field":"email","confirm":41`,
		"hidden language":  `"confirm_field":"email","confirm":40,"translations":{"de":{"confirm":42}}`,
		"reply to no mail": `"reply_field":"name"`,
	} {
		if code := save(steps); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
	if len(host.objects) != 0 {
		t.Fatalf("saved %v", host.objects)
	}
	mails := func(data map[string]any) []form.Mail {
		t.Helper()
		data["title"], data["fields"] = "T", fields
		d, err := f.build(t.Context(), readContent(data), Info{ID: 7, Key: "t", Title: "T"}, []string{"de"})
		if err != nil {
			t.Fatal(err)
		}
		return d.Mails()
	}
	if got := mails(content{delivery: delivery{Mail: 40}}.data()); len(got) != 1 || len(got[0].To) != 0 || got[0].ToField != "" || got[0].ReplyToField != "email" {
		// Without recipients the core uses the address of the document.
		t.Errorf("without a confirmation = %+v", got)
	}
	chosen := content{delivery: delivery{Mail: 40, ReplyField: "partner", ConfirmField: "partner", Confirm: 40}, Translations: map[string]formTexts{"de": {Confirm: 44}}}
	got := mails(chosen.data())
	if len(got) != 2 || got[0].ReplyToField != "partner" || got[1].ToField != "partner" || got[1].DocumentID != 44 || len(got[1].To) != 0 || !got[1].Optional {
		t.Errorf("mails = %+v", got)
	}
	// An id that the core did not check is not sent.
	data := chosen.data()
	data["translations"] = `{"de":{"confirm":99}}`
	if got := mails(data); len(got) != 1 {
		t.Errorf("a smuggled confirmation was honoured: %+v", got)
	}
}

// A visitor reads the success message only when the e-mail was sent. The
// submission stays saved and the form comes back with a message.
func TestFailedMailIsNoSuccess(t *testing.T) {
	checked := []any{map[string]any{"type": "document", "id": int64(40)}}
	for name, tc := range map[string]struct {
		data    map[string]any
		err     error
		success bool
		sent    int
	}{
		"sent":             {data: map[string]any{"mail_document": checked}, success: true, sent: 1},
		"not sent":         {data: map[string]any{"mail_document": checked}, err: errors.New("smtp is not configured"), sent: 1},
		"old number":       {data: map[string]any{"mail": float64(40)}},
		"unchecked number": {data: map[string]any{"mail_document": checked, "translations": `{"de":{"mail":99}}`}},
		"no e-mail chosen": {data: map[string]any{}, success: true},
	} {
		t.Run(name, func(t *testing.T) {
			f, host := testForms(t)
			tc.data["title"], tc.data["entries"], tc.data["message"] = "T", true, "Thanks"
			tc.data["fields"] = `[{"name":"email","kind":"email","label":"E"}]`
			host.objects[7] = &bundle.ObjectState{ID: 7, Key: "t", ClassKey: ClassKey, Published: true, Data: tc.data}
			mail := &fakeMail{err: tc.err}
			result, err := site.RunBrickSubmit(t.Context(), site.DocumentFormRequest{
				Language: "de", Guard: passGuard{}, Email: mail,
				Values: url.Values{form.FieldForm: {"form-7"}, "email": {"ada@example.com"}},
			}, site.BrickInstance{Data: map[string]any{"form": map[string]any{"type": "object", "id": float64(7)}}}, f.Brick("form").Submit)
			if err != nil {
				t.Fatal(err)
			}
			if tc.success != (result.Flash == "Thanks") || tc.success != (result.Errors[form.FormError] == "") {
				t.Errorf("result = %+v", result)
			}
			if len(host.entries) != 1 || mail.sent != tc.sent {
				t.Errorf("entries = %d, mails = %d", len(host.entries), mail.sent)
			}
		})
	}
}
