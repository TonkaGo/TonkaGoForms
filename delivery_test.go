package forms

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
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
	if len(mails) != 1 || mails[0].DocumentID != 40 || len(mails[0].To) != 2 || mails[0].ReplyToField != "email" || mails[0].ToField != "" || !mails[0].Optional {
		t.Errorf("mail = %+v", mails)
	}
	if _, redirect := d.Success(); redirect != "/en/thanks" || !d.Security().Captcha {
		t.Errorf("redirect %q, captcha %v", redirect, d.Security().Captcha)
	}
}

func TestEntriesAreSaved(t *testing.T) {
	f, host := testForms(t)
	d, err := f.build(content{Title: "Tour", delivery: delivery{Entries: true}, Fields: `[
		{"name":"name","kind":"text","label":"Name"},
		{"name":"way","kind":"select","label":"Way","options":["Lake","Forest"]},
		{"name":"news","kind":"checkbox","label":"News"}]`}, Info{ID: 3, Key: "tour", Title: "Tour"})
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
	host.objects[5] = &bundle.ObjectState{Object: bundle.Object{ID: 5, ClassKey: ClassKey, Data: map[string]any{"title": "Saved before"}}}
	r := httptest.NewRequest(http.MethodGet, adminRoute+"/api/start", nil)
	r.Header.Set("X-Test-User", "1")
	for _, old := range []bool{false, true} {
		host.old = old
		w := httptest.NewRecorder()
		f.AdminHandler().ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), `"installed":true`) == old {
			t.Errorf("old=%v: %s", old, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"title":"Saved before"`) {
			t.Error("saved forms disappear until the update")
		}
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

// A plain number could name a document that the user may not view.
func TestMailDocumentIsACheckedReference(t *testing.T) {
	old := map[string]any{"mail": float64(40), "entries": true}
	if saved := readContent(old); saved.Mail != 0 || !needsMail(old) {
		t.Errorf("old number is used: %+v", saved.delivery)
	}
	old["mail_document"] = []any{}
	if needsMail(old) {
		t.Error("a form saved without e-mail still asks for one")
	}
	for name, value := range map[string]any{
		"number": float64(40),
		"object": []any{map[string]any{"type": "object", "id": float64(40)}},
		"text":   []any{"40"},
	} {
		if saved := readContent(map[string]any{"mail_document": value}); saved.Mail != 0 {
			t.Errorf("%s = %d", name, saved.Mail)
		}
	}
	for _, id := range []any{float64(40), int64(40), json.Number("40")} {
		if saved := readContent(map[string]any{"mail_document": []any{map[string]any{"type": "document", "id": id}}}); saved.Mail != 40 {
			t.Errorf("%T = %d", id, saved.Mail)
		}
	}
	var definition struct {
		Fields []struct {
			Name, Type string
			Allowed    []string
			Types      []string `json:"allowed_document_types"`
		}
	}
	if err := json.Unmarshal(schema().Classes[0].Definition, &definition); err != nil {
		t.Fatal(err)
	}
	for _, field := range definition.Fields {
		if field.Name == "mail" {
			t.Error("the unchecked number is back")
		}
		if field.Name == mailField && field.Type == "relations" && len(field.Allowed) == 1 && field.Allowed[0] == "document" && len(field.Types) == 1 && field.Types[0] == "email" {
			return
		}
	}
	t.Error("no document relation for the e-mail")
}
