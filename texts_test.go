package forms

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

type translationHost struct {
	*fakeHost
	texts []string
	err   error
}

func (h *translationHost) RegisterTranslations(_ context.Context, _ bundle.Access, texts []string) error {
	h.texts = append(h.texts, texts...)
	return h.err
}

func TestTextsAreTranslated(t *testing.T) {
	f, fake := testForms(t)
	host := &translationHost{fakeHost: fake}
	f.BindHost(host)
	body := `{"key":"contact","title":"Kontakt","submit_label":"Senden","message":"Danke","entries":true,"fields":[
		{"name":"title","kind":"select","label":"form.title","placeholder":"Wählen","help":"Hilfe","options":["Frau","Herr"]},
		{"name":"zip","kind":"text","label":"PLZ","pattern":"[0-9]{4}","pattern_message":"Vier Ziffern"}]}`
	if status, answer := request(t, f, "save", body); status != http.StatusOK {
		t.Fatalf("save = %d %v", status, answer)
	}
	for _, text := range []string{"form.title", "Wählen", "Hilfe", "Frau", "Herr", "PLZ", "Vier Ziffern", "Senden", "Danke"} {
		if !slices.Contains(host.texts, text) {
			t.Errorf("%q is not registered", text)
		}
	}
	if slices.Contains(host.texts, "Kontakt") {
		t.Error("the internal title is registered")
	}
	host.err = errors.New("database")
	if status, answer := request(t, f, "save", strings.Replace(body, `"contact"`, `"second"`, 1)); status != http.StatusOK {
		t.Errorf("a missing registration stops the save: %d %v", status, answer)
	}

	d, err := f.Definition("contact", `[{"name":"title","kind":"select","label":"form.title","options":["Frau"]}]`)
	if err != nil {
		t.Fatal(err)
	}
	html := string(d.Render(form.RenderState{Locale: form.Locale{TranslateIn: func(domain, key string) string {
		return map[string]string{"forms/form.title": "Salutation", "forms/Frau": "Ms"}[domain+"/"+key]
	}}}))
	if !strings.Contains(html, "Salutation") || !strings.Contains(html, `value="Frau"`) || !strings.Contains(html, ">Ms<") {
		t.Errorf("html = %s", html)
	}
}
