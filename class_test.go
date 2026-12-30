package forms

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/bundle/bundletest"
)

// every kind and every reserved name has to give a class that the core accepts.
const classFields = `[
	{"name":"name","kind":"text","label":"Name","required":true},
	{"name":"text","kind":"textarea","label":"Message"},
	{"name":"email","kind":"email","label":"E-mail"},
	{"name":"phone","kind":"tel","label":"Phone"},
	{"name":"web","kind":"url","label":"Web"},
	{"name":"count","kind":"number","label":"Count"},
	{"name":"day","kind":"date","label":"Day"},
	{"name":"at","kind":"time","label":"At"},
	{"name":"when","kind":"datetime-local","label":"When"},
	{"name":"ok","kind":"checkbox","label":"OK"},
	{"name":"type","kind":"select","label":"Type","options":[{"value":"a","label":"A text"},"b"]},
	{"name":"way","kind":"radio","label":"Way","options":["Lake"]},
	{"name":"extras","kind":"checkboxes","label":"Extras","options":["x","y"]}]`

func TestCreateClass(t *testing.T) {
	f, host := testForms(t)
	names := `["name","text","email","phone","web","count","day","at","when","ok","type","way"]`
	create := func(name string) (int, map[string]any) {
		return request(t, f, "class", `{"name":"`+name+`","fields":`+classFields+`,"save":`+names+`}`)
	}
	for _, name := range []string{"", "1st", "My class", "Größe", "form_definition"} {
		if code, _ := create(name); code != http.StatusUnprocessableEntity && code != http.StatusConflict {
			t.Errorf("%q = %d", name, code)
		}
	}
	host.classes = []bundle.ClassDetail{inquiry()}
	if code, _ := create("INQUIRY"); code != http.StatusConflict {
		t.Errorf("existing class = %d", code)
	}
	if len(host.schemas) != 0 {
		t.Fatal("a refused class was written")
	}
	code, answer := create("Request")
	if code != http.StatusOK || answer["class"] != "request" || answer["complete"] != true {
		t.Fatalf("create = %d %v", code, answer)
	}
	if err := bundletest.CheckSchema(host.schemas[0]); err != nil {
		t.Error(err)
	}
	assigned := answer["assigned"].(map[string]any)
	if assigned["type"] != "type_value" || assigned["name"] != "name" || assigned["extras"] != nil || len(assigned) != 12 {
		t.Errorf("assigned = %v", assigned)
	}
	// The form can be saved with the answer as it is.
	var list []map[string]any
	if err := json.Unmarshal([]byte(classFields), &list); err != nil {
		t.Fatal(err)
	}
	for _, field := range list {
		if name, ok := assigned[field["name"].(string)]; ok {
			field["object_field"] = name
		}
	}
	fields, _ := json.Marshal(list)
	if code, answer := request(t, f, "save", `{"title":"T","key":"t","publish":true,"entries":true,"entry_class":"request","fields":`+string(fields)+`}`); code != http.StatusOK {
		t.Errorf("save = %d %v", code, answer)
	}
	host.forbidden = true
	if code, _ := create("Another"); code != http.StatusForbidden {
		t.Errorf("without the right = %d", code)
	}
}

func TestReservedNames(t *testing.T) {
	var list []field
	var names []string
	for _, name := range reservedFields {
		list, names = append(list, field{Name: name, Kind: "text", Label: name}), append(names, name)
	}
	_, missing := planFields(list, nil, new(Forms).typesFor(), names)
	definition, _ := json.Marshal(map[string]any{"fields": missing})
	if err := bundletest.CheckSchema(bundle.Schema{Classes: []bundle.SchemaClass{{Key: "a", Name: "A", Definition: definition}}}); err != nil || len(missing) != len(names) {
		t.Error(len(missing), err)
	}
}

func TestExtendClass(t *testing.T) {
	f, host := testForms(t)
	host.classes = []bundle.ClassDetail{inquiry()}
	fields := `[
		{"name":"who","kind":"text","label":"N","object_field":"name"},
		{"name":"email","kind":"email","label":"E"},
		{"name":"count","kind":"text","label":"C"},
		{"name":"name","kind":"text","label":"N2"},
		{"name":"way","kind":"select","label":"W","options":["Lake","Sea"],"object_field":"way"},
		{"name":"unsaved","kind":"text","label":"U"}]`
	code, answer := request(t, f, "class", `{"class":"inquiry","fields":`+fields+`,"save":["email","count","name"]}`)
	if code != http.StatusOK {
		t.Fatalf("extend = %d %v", code, answer)
	}
	want := map[string]any{"who": "name", "email": "email", "count": "count_2", "name": "name_2", "way": "way"}
	if !reflect.DeepEqual(answer["assigned"], want) {
		t.Errorf("assigned = %v", answer["assigned"])
	}
	var written struct{ Fields []newField }
	if err := json.Unmarshal(host.schemas[0].Classes[0].Definition, &written); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(written.Fields, []newField{
		{Name: "way", Type: "select", Options: []string{"Sea"}},
		{Name: "count_2", Type: "input", Title: "C"},
		{Name: "name_2", Type: "input", Title: "N2"},
	}) {
		t.Errorf("written = %+v", written.Fields)
	}
	// Nothing is missing any more.
	host.schemas = nil
	if code, _ := request(t, f, "class", `{"class":"inquiry","fields":[{"name":"email","kind":"email","label":"E"}],"save":["email"]}`); code != http.StatusOK || len(host.schemas) != 0 {
		t.Errorf("complete class = %d, written %d", code, len(host.schemas))
	}
	for name, body := range map[string]string{
		"unknown class": `{"class":"other","fields":` + fields + `,"save":["email"]}`,
		"own class":     `{"class":"` + ClassKey + `","fields":` + fields + `,"save":["email"]}`,
		"nothing":       `{"class":"inquiry","fields":[{"name":"a","kind":"text","label":"A"}],"save":[]}`,
	} {
		if code, _ := request(t, f, "class", body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
}
