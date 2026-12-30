package forms

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

func inquiry() bundle.ClassDetail {
	return bundle.ClassDetail{ID: 3, Key: "inquiry", Name: "Inquiry", Fields: []bundle.ClassField{
		{Name: "name", Type: "input", Title: "Name"},
		{Name: "email", Type: "email"},
		{Name: "note", Type: "textarea", Localized: true},
		{Name: "count", Type: "number"},
		{Name: "news", Type: "checkbox"},
		{Name: "way", Type: "select", Options: []bundle.ClassOption{{Value: "Lake"}, {Value: "Forest"}}},
		{Name: "extras", Type: "multiselect", Options: []bundle.ClassOption{{Value: "a"}, {Value: "b"}}},
		{Name: "must", Type: "input", Required: true},
		{Name: "secret", Type: "password"},
		{Name: "intern", Type: "input", Locked: true},
	}}
}

const inquiryFields = `[
	{"name":"who","kind":"text","label":"N","object_field":"name"},
	{"name":"mail","kind":"email","label":"E","object_field":"email"},
	{"name":"text","kind":"textarea","label":"T","object_field":"note"},
	{"name":"many","kind":"number","label":"C","object_field":"count"},
	{"name":"news","kind":"checkbox","label":"K","object_field":"news"},
	{"name":"way","kind":"radio","label":"W","options":["Lake"],"object_field":"way"},
	{"name":"extras","kind":"checkboxes","label":"X","options":["a","b"],"object_field":"extras"},
	{"name":"other","kind":"text","label":"O"}]`

func TestOwnEntryClass(t *testing.T) {
	f, host := testForms(t)
	host.classes = []bundle.ClassDetail{inquiry()}
	save := func(class, fields string) (int, map[string]any) {
		return request(t, f, "save", `{"title":"T","key":"t","publish":true,"entries":true,"entry_class":"`+class+`","fields":`+fields+`}`)
	}
	one := func(field string) string { return `[{"name":"a","label":"A",` + field + `}]` }
	for name, tc := range map[string][2]string{
		"unknown class":     {"other", one(`"kind":"text","object_field":"name"`)},
		"form as class":     {ClassKey, one(`"kind":"text","object_field":"title"`)},
		"nothing assigned":  {"inquiry", one(`"kind":"text"`)},
		"unknown field":     {"inquiry", one(`"kind":"text","object_field":"nope"`)},
		"wrong type":        {"inquiry", one(`"kind":"text","object_field":"count"`)},
		"lines in one line": {"inquiry", one(`"kind":"textarea","object_field":"name"`)},
		"password":          {"inquiry", one(`"kind":"text","object_field":"secret"`)},
		"not required":      {"inquiry", one(`"kind":"text","object_field":"must"`)},
		"locked":            {"inquiry", one(`"kind":"text","object_field":"intern"`)},
		"other options":     {"inquiry", one(`"kind":"select","options":["Lake","Sea"],"object_field":"way"`)},
		"used twice":        {"inquiry", `[{"name":"a","kind":"text","label":"A","object_field":"name"},{"name":"b","kind":"text","label":"B","object_field":"name"}]`},
	} {
		if code, _ := save(tc[0], tc[1]); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
	if code, answer := request(t, f, "save", `{"title":"R","key":"r","entries":true,"entry_class":"inquiry","fields":`+one(`"kind":"text","required":true,"object_field":"must"`)+`}`); code != http.StatusOK {
		t.Errorf("required = %d %v", code, answer)
	}
	host.forbidden = true
	if code, _ := save("inquiry", inquiryFields); code != http.StatusUnprocessableEntity {
		t.Errorf("class without the right = %d", code)
	}
	host.forbidden = false
	code, answer := save("inquiry", inquiryFields)
	if code != http.StatusOK {
		t.Fatalf("save = %d %v", code, answer)
	}
	d, err := f.Load(t.Context(), int64(answer["id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	for page, stored := range map[string]string{"en": "en", "xx": "de"} {
		host.entries = nil
		s := form.NewSubmission(d.Name(), form.Locale{Language: page}, map[string]any{
			"who": "Ada", "mail": "ada@example.com", "text": "Hi", "many": 2.5, "news": true, "way": "Lake", "extras": []string{"a"}, "other": "lost",
		})
		for _, hook := range d.BeforeHooks() {
			if err := hook(t.Context(), s); err != nil {
				t.Fatal(err)
			}
		}
		want := map[string]any{"name": "Ada", "email": "ada@example.com", "note": map[string]any{stored: "Hi"}, "count": 2.5, "news": true, "way": "Lake", "extras": []string{"a"}}
		if len(host.entries) != 1 || host.entries[0].ClassKey != "inquiry" || host.entries[0].Published || !reflect.DeepEqual(host.entries[0].Data, want) {
			t.Errorf("%s: entries = %+v", page, host.entries)
		}
	}
	// A field that disappeared must not lose the answer without a word.
	host.classes[0].Fields = host.classes[0].Fields[1:]
	s := form.NewSubmission(d.Name(), form.Locale{}, map[string]any{"who": "Ada"})
	if err := d.BeforeHooks()[0](t.Context(), s); err == nil {
		t.Error("a missing object field is ignored")
	}
}

func TestOfferedClasses(t *testing.T) {
	f, host := testForms(t)
	host.classes = []bundle.ClassDetail{inquiry(), {ID: 4, Key: "photo", Fields: []bundle.ClassField{{Name: "image", Type: "asset"}}}}
	start := func() string {
		r := httptest.NewRequest(http.MethodGet, adminRoute+"/api/start", nil)
		r.Header.Set("X-Test-User", "1")
		w := httptest.NewRecorder()
		f.AdminHandler().ServeHTTP(w, r)
		return w.Body.String()
	}
	body := start()
	for text, want := range map[string]bool{`"key":"inquiry"`: true, `"name":"way"`: true, `"required":true`: true, `"key":"photo"`: false, `"secret"`: false, `"intern"`: false, `"key":"` + ClassKey: false} {
		if strings.Contains(body, text) != want {
			t.Errorf("%s offered = %v", text, !want)
		}
	}
	host.forbidden = true
	if strings.Contains(start(), "inquiry") {
		t.Error("a class without the right is offered")
	}
}

// A form with one language ignores its translations but keeps them.
func TestSingleLanguage(t *testing.T) {
	f, host := testForms(t)
	status, answer := request(t, f, "save", `{"key":"contact","single_language":true,`+translatedForm+`,"publish":true}`)
	if status != http.StatusOK {
		t.Fatalf("save = %d %v", status, answer)
	}
	id := int64(answer["id"].(float64))
	data := host.objects[id].Data
	if !strings.Contains(data["translations"].(string), "Thanks") {
		t.Error("the translations are gone")
	}
	if list := data[mailField].([]any); len(list) != 1 {
		t.Errorf("e-mail documents = %v", list)
	}
	saved := readContent(data)
	if !saved.SingleLanguage || saved.translated() || saved.languages() != nil {
		t.Errorf("content = %+v", saved)
	}
}

func TestPresets(t *testing.T) {
	source, err := os.ReadFile("admin/builder.js")
	if err != nil {
		t.Fatal(err)
	}
	patterns := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^  \["([^"]+)", "([^"]*)", "[^"]*"\],$`).FindAllStringSubmatch(string(source), -1) {
		patterns[match[1]] = strings.ReplaceAll(match[2], `\\`, `\`)
	}
	for name, values := range map[string][2][]string{
		"Email address":                {{"a@b.ch", "a.b+c@mail.example.com"}, {"a@b", "a b@c.ch", "a@b@c.ch"}},
		"Phone number":                 {{"+41 44 123 45 67", "044/123-45-67", "(044) 1234567"}, {"12", "call me"}},
		"Web address with https":       {{"https://example.com", "http://a.ch/b?c=d"}, {"example.com", "https://x", "ftp://a.ch"}},
		"IBAN":                         {{"CH93 0076 2011 6238 5295 7", "DE89370400440532013000"}, {"CH93", "93CH0076201162385295"}},
		"Swiss social security number": {{"756.1234.5678.97", "7561234567897"}, {"123.1234.5678.97", "756.12"}},
		"Letters and digits":           {{"Zürich8"}, {"a b", "a-b"}},
	} {
		pattern, ok := compilePattern(patterns[name])
		if !ok || patterns[name] == "" {
			t.Errorf("%s: %q is not valid", name, patterns[name])
			continue
		}
		for i, list := range values {
			for _, value := range list {
				if pattern.MatchString(value) != (i == 0) {
					t.Errorf("%s: %q", name, value)
				}
			}
		}
	}
}
