package forms

import (
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
	"testing"
)

func TestSiteScope(t *testing.T) {
	config := func(_ string, _ site.DocumentInfo, d *form.Definition) error { d.Flash("Thank you"); return nil }
	page, err := Page("main", "site/documents/booking.html", "booking", "schema", config)
	if err != nil {
		t.Fatal(err)
	}
	doc := site.DocumentInfo{Properties: map[string]string{"schema": `[{"kind":"text","name":"subject","label":"Subject","required":true}]`}}
	response := site.NewResponse()
	if _, err = page.Controller(t.Context(), site.DocumentRequest{SiteKey: "main", Document: doc, Response: response}); err != nil || len(response.Forms()) != 1 {
		t.Fatalf("render: %v", err)
	}
	broken := site.DocumentInfo{Properties: map[string]string{"schema": "{"}}
	response = site.NewResponse()
	if _, err = page.Controller(t.Context(), site.DocumentRequest{SiteKey: "main", Document: broken, Response: response}); err != nil || len(response.Forms()) != 0 {
		t.Fatalf("an invalid definition must leave the page intact: %v", err)
	}
	if result, err := page.Form(t.Context(), site.DocumentFormRequest{SiteKey: "main", Document: broken}); err != nil || len(result.Errors) == 0 {
		t.Fatalf("invalid definition on POST: %v", err)
	}
	if _, err = page.Controller(t.Context(), site.DocumentRequest{SiteKey: "other", Document: doc}); err == nil {
		t.Fatal("cross-site GET")
	}
	if _, err = page.Form(t.Context(), site.DocumentFormRequest{SiteKey: "other", Document: doc}); err == nil {
		t.Fatal("cross-site POST")
	}
}
