package forms

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

// fakeHost keeps objects in memory. Rights are switched as a whole.
type fakeHost struct {
	bundle.Host
	objects map[int64]*bundle.ObjectState
	// installed has the keys of the bundle's own classes that exist.
	installed []string
	forbidden bool
	folders   []string
	published []int64
	entries   []bundle.NewObject
	captcha   bundle.CaptchaSettings
	old       bool
	classes   []bundle.ClassDetail
	schemas   []bundle.Schema
	// formClass replaces the class of the forms and refuses other fields.
	formClass *bundle.ClassDetail
	// writable limits Can to these paths, nil allows all.
	writable []string
}

func (h *fakeHost) AccessFromRequest(r *http.Request) (bundle.Access, error) {
	if r.Header.Get("X-Test-User") == "" {
		return bundle.Access{}, bundle.ErrNoAccess
	}
	return bundle.Access{}, nil
}
func (h *fakeHost) Can(_ context.Context, _ bundle.Access, kind, path, right string) (bool, error) {
	if kind != bundle.KindObject || right != bundle.RightCreate {
		return false, nil
	}
	return h.writable == nil || slices.Contains(h.writable, path), nil
}
func (h *fakeHost) SystemAccess(string) bundle.Access { return bundle.Access{} }
func (h *fakeHost) Classes(context.Context) ([]bundle.ClassInfo, error) {
	var list []bundle.ClassInfo
	for i, class := range ownClasses() {
		if slices.Contains(h.installed, class.Key) {
			list = append(list, bundle.ClassInfo{Key: class.Key, ID: int64(i + 1)})
		}
	}
	for _, class := range h.classes {
		list = append(list, bundle.ClassInfo{Key: class.Key, Name: class.Name, ID: class.ID})
	}
	return list, nil
}
func (h *fakeHost) ListObjects(context.Context, bundle.Access, bundle.ObjectFilter) (bundle.ObjectPage, error) {
	page := bundle.ObjectPage{Total: int64(len(h.objects))}
	for _, id := range slices.Sorted(maps.Keys(h.objects)) {
		page.Items = append(page.Items, h.objects[id].Object)
	}
	return page, nil
}
func (h *fakeHost) GetObject(_ context.Context, _ bundle.Access, id int64) (*bundle.Object, error) {
	if state := h.objects[id]; state != nil {
		return &state.Object, nil
	}
	return nil, nil
}
func (h *fakeHost) ObjectState(_ context.Context, _ bundle.Access, id int64) (*bundle.ObjectState, error) {
	return h.objects[id], nil
}
func (h *fakeHost) ChildStates(context.Context, bundle.Access, int64) ([]bundle.ObjectState, error) {
	return nil, nil
}
func (h *fakeHost) EnsureFolder(_ context.Context, _ bundle.Access, path string) (int64, error) {
	h.folders = append(h.folders, path)
	return 1, nil
}
func (h *fakeHost) ObjectID(_ context.Context, _ bundle.Access, path string) (int64, error) {
	if slices.Contains(h.folders, path) {
		return 1, nil
	}
	for id, state := range h.objects {
		if state.Path == path {
			return id, nil
		}
	}
	return 0, nil
}
func (h *fakeHost) ImportObject(_ context.Context, _ bundle.Access, row bundle.ObjectImport, _ bool) (bundle.ObjectImportResult, error) {
	if h.forbidden {
		return bundle.ObjectImportResult{}, bundle.ErrForbidden
	}
	if row.ID == 0 {
		row.ID = int64(len(h.objects) + 10)
		h.objects[row.ID] = &bundle.ObjectState{ID: row.ID, Key: row.Key, Path: row.ParentPath + "/" + row.Key, ClassKey: row.ClassKey}
	}
	for name := range row.Data {
		if class := h.formClass; class != nil && findField(class, name) == nil {
			return bundle.ObjectImportResult{}, errors.New(name + ": unknown_field")
		}
	}
	// Like the core, keep the values and the languages that are not given.
	data := maps.Clone(h.objects[row.ID].Data)
	if data == nil {
		data = map[string]any{}
	}
	for name, value := range row.Data {
		languages, localized := value.(map[string]any)
		if stored, ok := data[name].(map[string]any); ok && localized {
			languages = maps.Clone(languages)
			for language, old := range stored {
				if _, given := languages[language]; !given {
					languages[language] = old
				}
			}
			value = languages
		}
		data[name] = value
	}
	row.Data = data
	if reflect.DeepEqual(h.objects[row.ID].Data, row.Data) && h.objects[row.ID].Published {
		return bundle.ObjectImportResult{ID: row.ID, Action: "unchanged"}, nil
	}
	h.objects[row.ID].Data = row.Data
	h.objects[row.ID].Published = h.objects[row.ID].Published || row.Publish
	return bundle.ObjectImportResult{ID: row.ID}, nil
}
func (h *fakeHost) PublishObject(_ context.Context, _ bundle.Access, id int64) error {
	h.published = append(h.published, id)
	return nil
}
func (h *fakeHost) InstallSchema(_ context.Context, _ bundle.Access, wanted bundle.Schema) error {
	if h.forbidden {
		return bundle.ErrForbidden
	}
	h.schemas = append(h.schemas, wanted)
	for _, class := range wanted.Classes {
		if class.Key == ClassKey || class.Key == EntryClassKey {
			h.installed, h.old = append(h.installed, class.Key), false
			continue
		}
		i := slices.IndexFunc(h.classes, func(c bundle.ClassDetail) bool { return c.Key == class.Key })
		if i < 0 {
			i = len(h.classes)
			h.classes = append(h.classes, bundle.ClassDetail{ID: int64(i + 3), Key: class.Key, Name: class.Name})
		}
		var definition struct{ Fields []newField }
		if err := json.Unmarshal(class.Definition, &definition); err != nil {
			return err
		}
		for _, field := range definition.Fields {
			target := findField(&h.classes[i], field.Name)
			if target == nil {
				h.classes[i].Fields = append(h.classes[i].Fields, bundle.ClassField{Name: field.Name, Type: field.Type, Title: field.Title})
				target = findField(&h.classes[i], field.Name)
			}
			for _, option := range field.Options {
				target.Options = append(target.Options, bundle.ClassOption{Value: option})
			}
		}
	}
	return nil
}
func (h *fakeHost) ClassDetail(_ context.Context, _ bundle.Access, id int64) (*bundle.ClassDetail, error) {
	if id > 2 {
		if h.forbidden {
			return nil, bundle.ErrForbidden
		}
		return &h.classes[id-3], nil
	}
	if id == 1 && h.formClass != nil {
		return h.formClass, nil
	}
	detail := &bundle.ClassDetail{ID: id}
	var definition struct{ Fields []bundle.ClassField }
	if err := json.Unmarshal(ownClasses()[id-1].Definition, &definition); err != nil {
		return nil, err
	}
	if detail.Fields = definition.Fields; h.old {
		detail.Fields = detail.Fields[:2]
	}
	return detail, nil
}
func (h *fakeHost) EachObject(context.Context, bundle.Access, bundle.ObjectQuery, func(bundle.Object) bool) error {
	return nil
}
func (h *fakeHost) GetDocument(_ context.Context, _ bundle.Access, id int64) (*bundle.Document, error) {
	switch id {
	case 40, 44:
		return &bundle.Document{ID: id, Type: "email", Path: "/emails/contact"}, nil
	case 41:
		return &bundle.Document{ID: id, Type: "document", Path: "/site/en", Published: true}, nil
	case 45:
		return &bundle.Document{ID: id, Type: "document", Path: "/site/draft"}, nil
	case 42:
		return nil, bundle.ErrForbidden
	}
	return nil, nil
}
func (h *fakeHost) DocumentURL(context.Context, bundle.Access, int64, bool) (string, error) {
	return "/en", nil
}
func (h *fakeHost) CreateObject(_ context.Context, _ bundle.Access, object bundle.NewObject) (bundle.CreatedObject, error) {
	h.entries = append(h.entries, object)
	return bundle.CreatedObject{ID: 1}, nil
}
func (h *fakeHost) Captcha(context.Context, bundle.Access) (bundle.CaptchaSettings, error) {
	saved := h.captcha
	saved.Secret = ""
	return saved, nil
}
func (h *fakeHost) SaveCaptcha(_ context.Context, _ bundle.Access, next bundle.CaptchaSettings) error {
	if h.forbidden {
		return bundle.ErrForbidden
	}
	if next.Secret == "wrong" {
		return &bundle.CaptchaError{Field: "secret"}
	}
	h.captcha, h.captcha.SecretSet = next, next.Secret != ""
	return nil
}
func (h *fakeHost) Languages(context.Context) ([]bundle.Language, error) {
	return []bundle.Language{{Code: "en", Name: "English", Active: true}, {Code: "de", Name: "Deutsch", IsDefault: true, Active: true, Fallbacks: []string{"en"}},
		{Code: "en_GB", Name: "British", Active: true, Fallbacks: []string{"en", "de", "fr"}}, {Code: "fr", Name: "Français"}}, nil
}
func (h *fakeHost) RemoveSchema(context.Context, bundle.Access, bundle.Schema) error { return nil }

var testType = form.FieldType{Name: "stars", Label: "Stars", Render: func(in form.FieldInput) template.HTML {
	return template.HTML(`<input class="own" ` + string(in.Attributes) + `>`)
}}

func ownClasses() []bundle.SchemaClass {
	return []bundle.SchemaClass{formClass(), submissionClass()}
}

func testForms(t *testing.T) (*Forms, *fakeHost) {
	t.Helper()
	f, err := New(
		WithFieldTypes(testType),
		WithChecks(Check{Name: "no-test", Label: "Not test", Run: func(v any) string {
			if v == "test" {
				return "Not test, please."
			}
			return ""
		}}),
		WithTargets(
			Target{Name: "contact", Label: "Contact", Configure: func(d *form.Definition, info Info) error {
				d.MinDuration(0).Flash("Thanks from " + info.Title)
				return nil
			}},
			Target{Name: "reply", Label: "Reply", Configure: func(d *form.Definition, _ Info) error {
				if _, ok := d.Field("email"); !ok {
					return errors.New("email is missing")
				}
				return nil
			}},
			Target{Name: "clash", Label: "Clash", Configure: func(d *form.Definition, _ Info) error { d.Hidden("a"); return nil }},
		))
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{objects: map[int64]*bundle.ObjectState{}, installed: []string{ClassKey, EntryClassKey}}
	f.BindHost(host)
	return f, host
}

func TestRules(t *testing.T) {
	f, _ := testForms(t)
	for source, want := range map[string]string{
		`{"kind":"text","min_length":2,"max_length":4}`:                "",
		`{"kind":"text","min_length":5,"max_length":4}`:                "length",
		`{"kind":"text","min_length":501}`:                             "length",
		`{"kind":"textarea","min_length":501}`:                         "",
		`{"kind":"text","max_length":10001}`:                           "length",
		`{"kind":"text","max_length":-1}`:                              "length",
		`{"kind":"date","max_length":4}`:                               "fit",
		`{"kind":"number","min":1,"max":0}`:                            "larger",
		`{"kind":"number","min":0,"max":0}`:                            "",
		`{"kind":"text","min":1}`:                                      "fit",
		`{"kind":"text","pattern":"[0-9]{4}"}`:                         "",
		`{"kind":"text","pattern":"[0-9"}`:                             "expression",
		`{"kind":"text","pattern":"a)(b"}`:                             "expression",
		`{"kind":"text","pattern":"(?=a)"}`:                            "expression",
		`{"kind":"text","pattern":"a{9999}"}`:                          "expression",
		`{"kind":"number","pattern":"1"}`:                              "fit",
		`{"kind":"text","checks":["no-test"]}`:                         "",
		`{"kind":"text","checks":["other"]}`:                           "not available",
		`{"kind":"text","checks":["no-test","no-test"]}`:               "not available",
		`{"kind":"checkbox","checks":["no-test"]}`:                     "fit",
		`{"kind":"stars","min":1,"pattern":".*"}`:                      "",
		`{"kind":"hidden"}`:                                            "not available",
		`{"kind":"file"}`:                                              "not available",
		`{"kind":"text","options":["a"]}`:                              "no options",
		`{"kind":"text","pattern":"` + strings.Repeat("a", 301) + `"}`: "expression",
	} {
		_, err := f.Definition("x", `[`+strings.Replace(source, "{", `{"name":"a","label":"A",`, 1)+`]`)
		if (want == "") != (err == nil) || (want != "" && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: got %v, want %q", source, err, want)
		}
	}
	d, err := f.Definition("x", `[{"name":"zip","kind":"text","label":"Zip","pattern":"[0-9]{4}","pattern_message":"Four digits","checks":["no-test"]},{"name":"s","kind":"stars","label":"S"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Validate(form.Input{Values: url.Values{"zip": {"12"}}}).Errors["zip"]; got != "Four digits" {
		t.Errorf("message %q", got)
	}
	if _, err := Definition("x", `[{"name":"s","kind":"stars","label":"S"}]`); err == nil {
		t.Error("own type without registration")
	}
}

func TestOptionsRefused(t *testing.T) {
	run := func(any) string { return "" }
	for name, option := range map[string]Option{
		"type":      WithFieldTypes(form.FieldType{Name: "x"}),
		"check":     WithChecks(Check{Name: "x"}),
		"target":    WithTargets(Target{Name: "x"}),
		"name":      WithChecks(Check{Name: "Bad Name", Run: run}),
		"duplicate": WithChecks(Check{Name: "x", Run: run}, Check{Name: "x", Run: run}),
	} {
		if _, err := New(option); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

const oneField = `[{"name":"a","kind":"text","label":"A <b>","required":true}]`

func TestAPI(t *testing.T) {
	f, host := testForms(t)
	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, adminRoute+"/api/"+path, strings.NewReader(body))
		r.Header.Set("X-Test-User", "1")
		w := httptest.NewRecorder()
		f.AdminHandler().ServeHTTP(w, r)
		out := map[string]any{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %d %q", path, w.Code, w.Body.String())
		}
		return w.Code, out
	}
	for _, route := range f.Manifest().Routes {
		if !strings.Contains(route.Path, "/api/") {
			continue
		}
		w := httptest.NewRecorder()
		f.AdminHandler().ServeHTTP(w, httptest.NewRequest(route.Method, route.Path, strings.NewReader("{}")))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s without a user = %d", route.Path, w.Code)
		}
	}
	if code, body := call("POST", "check", `{"fields":`+oneField+`}`); code != 200 || !strings.Contains(body["html"].(string), "A &lt;b&gt;") || !strings.Contains(body["html"].(string), "disabled") {
		t.Fatalf("check = %d %v", code, body)
	}
	if code, body := call("POST", "check", `{"fields":[{"name":"a","kind":"text","label":"A"},{"name":"a","kind":"text","label":"A"}]}`); code != 422 || body["field"] != float64(2) {
		t.Fatalf("problem = %d %v", code, body)
	}
	if code, body := call("POST", "test", `{"pattern":"[0-9]+","value":"12"}`); code != 200 || body["match"] != true {
		t.Fatalf("test = %d %v", code, body)
	}
	if code, _ := call("POST", "test", `{"pattern":"(","value":""}`); code != 422 {
		t.Fatalf("bad pattern = %d", code)
	}
	save := func(fields, more string) (int, map[string]any) {
		t.Helper()
		return call("POST", "save", `{"title":"Contact","key":"contact","fields":`+fields+more+`}`)
	}
	for name, more := range map[string]string{
		"publish without target": `,"publish":true`, "unknown target": `,"target":"other"`,
		"missing field": `,"target":"reply"`, "clash": `,"target":"clash"`, "bad key": `,"key":"../x"`, "no title": `,"title":" "`,
	} {
		if code, body := save(oneField, more); code != 422 {
			t.Errorf("%s = %d %v", name, code, body)
		}
	}
	if code, _ := save(oneField, `,"recipients":["x"]`); code != 400 {
		t.Errorf("unknown value = %d", code)
	}
	if len(host.objects) != 0 {
		t.Fatal("a refused form was written")
	}
	host.forbidden = true
	if code, _ := save(oneField, ""); code != 403 {
		t.Errorf("without object rights = %d", code)
	}
	host.forbidden = false
	code, created := save(oneField, `,"target":"contact"`)
	if code != 200 || created["published"] != false || !slices.Contains(host.folders, Folder) {
		t.Fatalf("draft = %d %v", code, created)
	}
	if _, err := f.Load(t.Context(), 10); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("draft is public: %v", err)
	}
	if code, _ = save(oneField, ""); code != 409 {
		t.Errorf("same key = %d", code)
	}
	if code, _ = save(oneField, `,"id":10,"base":"old"`); code != 409 {
		t.Errorf("overwrites newer work = %d", code)
	}
	if code, body := save(oneField, `,"id":10,"target":"contact","message":"Done","publish":true,"base":"`+created["base"].(string)+`"`); code != 200 || body["published"] != true {
		t.Fatalf("publish = %d %v", code, body)
	}
	// A draft that is saved already still goes public.
	saved := readContent(host.objects[10].Data, "de").fingerprint()
	if code, _ := save(oneField, `,"id":10,"target":"contact","message":"Done","publish":true,"base":"`+saved+`"`); code != 200 || len(host.published) != 1 {
		t.Fatalf("publish a saved draft = %d %v", code, host.published)
	}
	if code, body := call("GET", "form?id=10", ""); code != 200 || body["target"] != "contact" || len(body["fields"].([]any)) != 1 {
		t.Fatalf("open = %d %v", code, body)
	}
	if _, body := call("GET", "start", ""); len(body["forms"].([]any)) != 1 || len(body["targets"].([]any)) != 3 {
		t.Fatalf("start = %v", body)
	}
	host.objects[20] = &bundle.ObjectState{ID: 20, ClassKey: "customer", Published: true, Data: map[string]any{"fields": oneField}}
	for _, id := range []string{"20", "99", "x"} {
		if code, _ := call("GET", "form?id="+id, ""); code != 404 {
			t.Errorf("open %s = %d", id, code)
		}
	}
	if _, err := f.Load(t.Context(), 20); !errors.Is(err, ErrUnavailable) {
		t.Error("other classes must stay private")
	}
	d, err := f.Load(t.Context(), 10)
	if err != nil || d.Name() != "form-10" {
		t.Fatalf("load: %v", err)
	}
	if flash, _ := d.Success(); flash != "Done" {
		t.Errorf("message %q", flash)
	}
	f.targets = map[string]Target{}
	if _, err := f.Load(t.Context(), 10); err == nil {
		t.Error("a form without its target must not accept anything")
	}
}

func TestBrick(t *testing.T) {
	f, host := testForms(t)
	host.objects[5] = &bundle.ObjectState{ID: 5, ClassKey: ClassKey, Published: true, Data: content{Title: "T", Fields: oneField, Target: "contact"}.data("de", nil)}
	host.objects[6] = &bundle.ObjectState{ID: 6, ClassKey: ClassKey, Published: true, Data: content{Title: "T", Fields: "{", Target: "contact"}.data("de", nil)}
	brick := f.Brick("form")
	for _, tc := range []struct {
		value any
		shown bool
	}{
		{map[string]any{"type": "object", "id": float64(5)}, true},
		{map[string]any{"type": "object", "id": float64(6)}, false},
		{map[string]any{"type": "object", "id": float64(7)}, false},
		{map[string]any{"type": "document", "id": float64(5)}, false},
		{nil, false},
	} {
		data := map[string]any{"form": tc.value}
		response := site.NewResponse()
		vars, err := brick.Action(&site.BrickContext{Context: t.Context(), Data: data, Response: response})
		if err != nil || (len(response.Forms()) == 1) != tc.shown || vars["Unavailable"] != !tc.shown {
			t.Errorf("%v: %v %v", tc.value, vars, err)
		}
		if tc.shown {
			continue
		}
		result, err := site.RunBrickSubmit(t.Context(), site.DocumentFormRequest{}, site.BrickInstance{Data: data}, brick.Submit)
		if err != nil || len(result.Errors) == 0 {
			t.Errorf("submit %v: %v %v", tc.value, result, err)
		}
	}
}

// TestTexts finds every text of the builder in all catalogs.
func TestTexts(t *testing.T) {
	texts := map[string]bool{}
	for name, patterns := range map[string][]string{
		"admin/builder.html": {`\{\{t "([^"]+)"\}\}`},
		"admin/builder.js":   {`\bt\("([^"]+)"\)`, `\? "([A-Z][^"]+)"`, `: "([A-Z][a-z][^"]*)"`, `\["([A-Z][^"]+)"`, `", "([A-Z][^"]+\.)"\]`},
		"admin.go":           {`Text: "([^"]+)"`, `Text +=\s"([^"]+)"`, `refuse\([^,]+, "([^"]+)"\)`},
		"save.go":            {`refuse\([^,]+, "([^"]+)"\)`},
		"delivery.go":        {`Text: "([^"]+)"`},
		"definition.go":      {`Text: "([^"]+)"`, `return "([A-Z][^"]+)"`, `return nil, "([A-Z][^"]+)"`, `unfit = "([^"]+)"`},
		"forms.go":           {`&Problem\{Text: "([^"]+)"`},
		"bundle.go":          {`Label: "([^"]+)"`},
		"entries.go":         {`Text: "([^"]+)"`},
		"class.go":           {`Text: "([^"]+)"`, `refuse\([^,]+, "([^"]+)"\)`},
		"folder.go":          {`refuse\([^,]+, "([^"]+)"\)`},
	} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, pattern := range patterns {
			found := regexp.MustCompile(pattern).FindAllStringSubmatch(string(source), -1)
			if len(found) == 0 {
				t.Errorf("%s: %s finds nothing", name, pattern)
			}
			for _, match := range found {
				texts[match[1]] = true
			}
		}
	}
	all := catalogs()
	for _, language := range []string{"de", "fr", "it", "es"} {
		for text := range texts {
			if all[language][text] == "" {
				t.Errorf("%s: %q is missing", language, text)
			}
		}
		for text := range all[language] {
			if !texts[text] {
				t.Errorf("%s: %q is not used", language, text)
			}
		}
	}
}
