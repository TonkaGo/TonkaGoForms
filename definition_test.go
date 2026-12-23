package forms

import (
	"github.com/TonkaGo/TonkaGoCore/site/form"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestDefinition(t *testing.T) {
	source := `[{"name":"start","kind":"time","label":"Start","required":true},{"name":"tour","kind":"select","label":"Tour","options":["Forest","Lake"]}]`
	d, err := Definition("booking", source)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Fields()) != 2 || d.Fields()[0].Kind != form.KindTime {
		t.Fatal("field order")
	}
	if len(d.Validate(form.Input{Values: url.Values{"start": {"24:01"}, "tour": {"North"}}}).Errors) != 2 {
		t.Fatal("invalid submission")
	}
	if len(d.Validate(form.Input{Values: url.Values{"start": {"12:01"}, "tour": {"Forest"}}}).Errors) != 0 {
		t.Fatal("valid submission")
	}
	for _, bad := range []string{"[]", source + source, strings.Replace(source, "tour", "start", 1), strings.Replace(source, "start", "_csrf", 1), strings.Replace(source, "time", "html", 1), strings.Replace(source, "Lake", "Forest", 1), strings.Replace(source, "required", "smtp", 1)} {
		if _, err := Definition("booking", bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
func TestBuilder(t *testing.T) {
	b := Bundle()
	nav := b.Manifest().Navigation
	if len(nav) != 1 || !nav[0].Sidebar || nav[0].Group != "communication" || nav[0].Permission != "forms.manage" || nav[0].Route != "/admin/plugins/forms" {
		t.Fatalf("unexpected form builder navigation: %+v", nav)
	}
	if b.Manifest().Permissions[0] != "forms.manage" || len(b.(*Forms).Labels()) != 4 {
		t.Fatal("manifest or labels")
	}
	for _, route := range b.Manifest().Routes[:3] {
		w := httptest.NewRecorder()
		b.AdminHandler().ServeHTTP(w, httptest.NewRequest("GET", route.Path, nil))
		if w.Code != 200 || w.Body.Len() < 150 {
			t.Fatalf("%s returned %d", route.Path, w.Code)
		}
	}
}
