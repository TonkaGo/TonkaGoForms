package forms

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const translatedForm = `"title":"Kontakt","submit_label":"Senden","message":"Danke","entries":true,"mail":40,
	"fields":[{"name":"title","kind":"select","label":"Anrede","placeholder":"Wählen","options":["Frau","Herr"],
		"translations":{"en":{"label":"Salutation","options":{"Frau":"Ms","Alt":"Old"}},"fr":{"label":"Civilité","placeholder":"Choisir"}}}],
	"translations":{"en":{"submit_label":"Send","message":"Thanks","mail":44},"en_GB":{"redirect":"/gb/thanks"},"fr":{}}`

func TestLanguages(t *testing.T) {
	f, host := testForms(t)
	status, answer := request(t, f, "save", `{"key":"contact",`+translatedForm+`,"publish":true}`)
	if status != http.StatusOK {
		t.Fatalf("save = %d %v", status, answer)
	}
	id := int64(answer["id"].(float64))
	if saved := host.objects[id].Data["translations"].(string); strings.Contains(saved, "fr") {
		t.Errorf("saved = %s", saved)
	}
	for language, want := range map[string]struct {
		texts             []string
		message, redirect string
		mail              int64
	}{
		"":      {[]string{"Anrede", "Wählen", ">Frau<", "Senden"}, "Danke", "", 40},
		"de":    {[]string{"Anrede", "Wählen", ">Frau<", "Senden"}, "Danke", "", 40},
		"en":    {[]string{"Salutation", "Wählen", ">Ms<", `value="Frau"`, ">Herr<", "Send<"}, "Thanks", "", 44},
		"en_GB": {[]string{"Salutation", "Wählen", ">Ms<", "Send<"}, "Thanks", "/gb/thanks", 44},
		"fr":    {[]string{"Civilité", "Choisir", ">Frau<", "Senden"}, "Danke", "", 40},
	} {
		show := &site.BrickContext{Context: t.Context(), Language: language}
		send := &site.BrickFormContext{FormContext: site.NewFormContext(t.Context(), site.DocumentFormRequest{Language: language})}
		shown, err := f.Load(show, id)
		if err != nil {
			t.Fatal(err)
		}
		sent, err := f.Load(send, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range []*form.Definition{shown, sent} {
			html := string(d.Render(form.RenderState{}))
			for _, text := range want.texts {
				if !strings.Contains(html, text) {
					t.Errorf("%q: %q is missing in %s", language, text, html)
				}
			}
			if message, redirect := d.Success(); message != want.message || redirect != want.redirect {
				t.Errorf("%q: after sending = %q %q", language, message, redirect)
			}
			if mails := d.Mails(); len(mails) != 1 || mails[0].DocumentID != want.mail {
				t.Errorf("%q: mails = %+v", language, mails)
			}
		}
	}
}

func TestLanguagesInTheBuilder(t *testing.T) {
	f, _ := testForms(t)
	if status, answer := request(t, f, "check", `{"language":"en",`+translatedForm+`}`); status != http.StatusOK || !strings.Contains(answer["html"].(string), "Salutation") || !strings.Contains(answer["html"].(string), "Send<") {
		t.Errorf("preview = %d %v", status, answer)
	}
	field := func(more string) string { return `"fields":[{"name":"a","kind":"text","label":"A"` + more + `}]` }
	for name, more := range map[string]string{
		"page as e-mail":     field("") + `,"entries":true,"translations":{"en":{"mail":41}}`,
		"forbidden e-mail":   field("") + `,"entries":true,"translations":{"en":{"mail":42}}`,
		"foreign address":    field("") + `,"entries":true,"translations":{"en":{"redirect":"https://example.com"}}`,
		"unknown language":   field("") + `,"entries":true,"translations":{"../x":{"message":"A"}}`,
		"long message":       field("") + `,"entries":true,"translations":{"en":{"message":"` + strings.Repeat("a", 501) + `"}}`,
		"long label":         field(`,"translations":{"en":{"label":"` + strings.Repeat("a", 251) + `"}}`),
		"language of a text": field(`,"translations":{"e n":{"label":"A"}}`),
	} {
		if status, answer := request(t, f, "save", `{"key":"a","title":"A",`+more+`}`); status != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %v", name, status, answer)
		}
	}
}

func TestOnlyMissingTranslationsAreRegistered(t *testing.T) {
	saved := content{SubmitLabel: "Senden", Message: "Danke", Translations: map[string]formTexts{"en": {SubmitLabel: "Send"}},
		Fields: `[{"name":"a","kind":"select","label":"A","options":["x","y"],"translations":{"en":{"label":"B","options":{"x":"X"}}}}]`}
	got := slices.DeleteFunc(saved.texts([]string{"en"}), func(text string) bool { return text == "" })
	if !slices.Equal(got, []string{"y", "Danke"}) {
		t.Errorf("texts = %q", got)
	}
}

func TestPageAfterSending(t *testing.T) {
	f, _ := testForms(t)
	for redirect, want := range map[string]string{"41": "/en", "45": "", "/old/path": "/old/path"} {
		d, err := f.build(t.Context(), content{Title: "A", Fields: oneField, delivery: delivery{Entries: true, Message: "Thanks", Redirect: redirect}}, Info{ID: 1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if message, got := d.Success(); got != want || message != "Thanks" {
			t.Errorf("%s = %q %q", redirect, got, message)
		}
	}
	for redirect, want := range map[string]int{"41": http.StatusOK, "40": http.StatusUnprocessableEntity, "42": http.StatusUnprocessableEntity, "43": http.StatusUnprocessableEntity} {
		if status, answer := request(t, f, "save", `{"key":"a`+redirect+`","title":"A","entries":true,"fields":`+oneField+`,"translations":{"en":{"redirect":"`+redirect+`"}}}`); status != want {
			t.Errorf("save %s = %d %v", redirect, status, answer)
		}
	}
}

func TestOptionKeys(t *testing.T) {
	const source = `[{"name":"a","kind":"radio","label":"A","options":[{"value":"ms","label":"Frau"},"Herr",{"value":"x"}],"translations":{"en":{"options":{"ms":"Ms"}}}}]`
	f, _ := testForms(t)
	for language, want := range map[string]string{"": "Frau", "en": "Ms"} {
		d, err := f.definition("x", source, []string{language})
		if err != nil {
			t.Fatal(err)
		}
		html := string(d.Render(form.RenderState{}))
		for _, text := range []string{`value="ms"`, want, `value="Herr"`, `value="x"`} {
			if !strings.Contains(html, text) {
				t.Errorf("%q: %q is missing in %s", language, text, html)
			}
		}
	}
	if texts := (content{Fields: source}).texts([]string{"en"}); slices.Contains(texts, "Frau") || slices.Contains(texts, "ms") || !slices.Contains(texts, "Herr") {
		t.Errorf("texts = %q", texts)
	}
	for _, options := range []string{`{"value":"a"},{"value":"a","label":"B"}`, `{"label":"B"}`, `{"value":"a","other":1}`, `1`} {
		if _, err := f.Definition("x", `[{"name":"a","kind":"radio","label":"A","options":[`+options+`]}]`); err == nil {
			t.Errorf("accepted %s", options)
		}
	}
}
