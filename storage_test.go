package forms

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func mailRelation(id int64) []any { return []any{map[string]any{"type": "document", "id": id}} }

// oldForm is what versions up to 2026.12.1 stored.
func oldForm() map[string]any {
	return map[string]any{
		"title": "Contact", "fields": oneField, "submit_label": "Senden", "message": "Danke", "redirect": "", "entries": true,
		"mail_document":    []any{map[string]any{"type": "document", "id": int64(40)}, map[string]any{"type": "document", "id": int64(44)}},
		"confirm_document": []any{}, "translations": `{"en":{"submit_label":"Send","message":"Thanks","mail":44}}`,
	}
}

func TestSettingsByLanguage(t *testing.T) {
	saved := content{Title: "T", SubmitLabel: "Senden", delivery: delivery{Mail: 40}, Translations: map[string]formTexts{"en": {SubmitLabel: "Send", Mail: 44, Confirm: 40}}}
	data := saved.data("de", nil)
	for name, want := range map[string]any{
		submitField:  map[string]any{"de": "Senden", "en": "Send"},
		messageField: map[string]any{"de": "", "en": ""},
		mailField:    map[string]any{"de": mailRelation(40), "en": mailRelation(44)},
		confirmField: map[string]any{"de": []any{}, "en": mailRelation(40)},
	} {
		if !reflect.DeepEqual(data[name], want) {
			t.Errorf("%s = %v", name, data[name])
		}
	}
	for _, name := range legacyFields {
		if _, ok := data[name]; ok {
			t.Errorf("%s is written into a class without it", name)
		}
	}
	if read := readContent(data, "de"); read.fingerprint() != saved.fingerprint() {
		t.Errorf("read = %+v", read)
	}
}

// A form of an older version is shown as before. Saving moves it.
func TestOldFormIsMoved(t *testing.T) {
	f, host := testForms(t)
	class, err := host.ClassDetail(t.Context(), bundle.Access{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range legacyFields { // existing classes keep them
		class.Fields = append(class.Fields, bundle.ClassField{Name: name})
	}
	host.formClass = class
	host.objects[7] = &bundle.ObjectState{ID: 7, Key: "contact", ClassKey: ClassKey, Published: true, Data: oldForm()}
	shown := func() string {
		out := ""
		for _, language := range []string{"de", "en"} {
			d, err := f.Load(&site.BrickContext{Context: t.Context(), Language: language}, 7)
			if err != nil {
				t.Fatal(err)
			}
			message, _ := d.Success()
			out += fmt.Sprint(message, d.Mails()[0].DocumentID, " ")
		}
		return out
	}
	before := shown()
	if before != "Danke 40 Thanks 44 " && before != "Danke40 Thanks44 " {
		t.Fatalf("shown = %q", before)
	}
	base := readContent(oldForm(), "de").fingerprint()
	body := `{"id":7,"key":"contact","title":"Contact","submit_label":"Senden","message":"Danke","entries":true,"mail":40,"fields":` + oneField + `,"base":"` + base + `","translations":{"en":{"submit_label":"Send","message":"Thanks","mail":44}}}`
	if code, answer := request(t, f, "save", body); code != http.StatusOK || answer["base"] != base {
		t.Fatalf("save = %d %v", code, answer)
	}
	if after := shown(); after != before {
		t.Errorf("shown = %q, before %q", after, before)
	}
	data := host.objects[7].Data
	if data["message"] != "" || data["translations"] != "" || len(data[legacyMailField].([]any)) != 0 {
		t.Errorf("the former fields still have values: %v", data)
	}
}

// The import keeps the languages it does not get, so a removed text has to be
// written empty.
func TestRemovedTranslation(t *testing.T) {
	f, host := testForms(t)
	save := func(more string) map[string]any {
		t.Helper()
		code, answer := request(t, f, "save", `{"key":"contact","title":"T","entries":true,"message":"Danke","fields":`+oneField+more+`}`)
		if code != http.StatusOK {
			t.Fatalf("save = %d %v", code, answer)
		}
		return answer
	}
	answer := save(`,"translations":{"en":{"message":"Thanks","mail":44},"de":{"message":"not the default"}}`)
	id := int64(answer["id"].(float64))
	if got := host.objects[id].Data[messageField].(map[string]any); got["de"] != "Danke" || got["en"] != "Thanks" {
		t.Fatalf("messages = %v", got)
	}
	save(fmt.Sprintf(`,"id":%d,"base":"%s"`, id, answer["base"]))
	if saved := readContent(host.objects[id].Data, "de"); len(saved.Translations) != 0 || saved.Message != "Danke" {
		t.Errorf("content = %+v", saved)
	}
}

// Another default language keeps every text.
func TestOtherDefaultLanguage(t *testing.T) {
	data := content{SubmitLabel: "Senden", delivery: delivery{Mail: 40, Redirect: "/danke"}, Translations: map[string]formTexts{"en": {Message: "Thanks"}, "fr": {Message: "Merci"}}}.data("de", nil)
	saved := readContent(data, "en")
	if saved.Message != "Thanks" || saved.Redirect != "" || saved.SubmitLabel != "Senden" || saved.Mail != 40 {
		t.Errorf("default = %+v", saved)
	}
	if _, twice := saved.Translations["en"]; twice || saved.Translations["de"].Redirect != "/danke" || saved.Translations["fr"].Message != "Merci" {
		t.Errorf("translations = %+v", saved.Translations)
	}
}

// Wrong shapes from the object editor or an import must not take a page down.
func TestDamagedSettings(t *testing.T) {
	for _, value := range []any{nil, "text", 5.0, []any{}, map[string]any{"de": nil}, map[string]any{"de": []any{"x"}}, map[string]any{"de": map[string]any{}}} {
		data := map[string]any{languageField: "de"}
		for _, field := range translatedFields {
			data[field.name] = value
		}
		if saved := readContent(data, "en"); saved.Mail != 0 || len(saved.mailAllow) != 0 || strings.TrimSpace(saved.Message) != "" {
			t.Errorf("%v = %+v", value, saved)
		}
	}
	// The former fields do not count any more.
	data := content{}.data("de", nil)
	data["translations"], data["mail"] = `{"en":{"mail":99}}`, 99.0
	if saved := readContent(data, "de"); len(saved.Translations) != 0 || saved.Mail != 0 || saved.mailLost {
		t.Errorf("content = %+v", saved)
	}
}

// The class may lose the former fields while a form still has their values.
func TestOldFormWithoutFormerFields(t *testing.T) {
	f, host := testForms(t)
	class, err := host.ClassDetail(t.Context(), bundle.Access{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	host.formClass, host.installed = class, []string{ClassKey, EntryClassKey}
	host.objects[7] = &bundle.ObjectState{ID: 7, Key: "contact", ClassKey: ClassKey, Published: true, Data: oldForm()}
	base := readContent(oldForm(), "de").fingerprint()
	body := `{"id":7,"key":"contact","title":"Contact","submit_label":"Send","message":"Hello","entries":true,"mail":40,"fields":` + oneField + `,"base":"` + base + `"}`
	if code, answer := request(t, f, "save", body); code != http.StatusOK {
		t.Fatalf("save = %d %v", code, answer)
	}
	if read := readContent(host.objects[7].Data, "de"); read.Message != "Hello" || read.Mail != 40 {
		t.Errorf("read = %+v", read)
	}
}
