package forms

import (
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

func TestCleanFolder(t *testing.T) {
	for source, want := range map[string]string{
		"": "", "  ": "", "/requests": "/requests", " //requests / Contact 2027/ ": "/requests/Contact 2027",
	} {
		if got, ok := cleanFolder(source); !ok || got != want {
			t.Errorf("%q = %q, %v", source, got, ok)
		}
	}
	for _, source := range []string{"/", "//", "requests", "/a/../b", "/./a", `/a\b`, "/a\nb", "/" + strings.Repeat("a", 256), strings.Repeat("/abcd", 101)} {
		if got, ok := cleanFolder(source); ok {
			t.Errorf("%q accepted as %q", source, got)
		}
	}
}

func TestEntryFolder(t *testing.T) {
	f, host := testForms(t)
	host.writable = []string{"/requests", "/taken/deep"}
	host.objects[7] = &bundle.ObjectState{Object: bundle.Object{ID: 7, Path: "/taken"}}
	before := len(host.objects)
	var id int64
	save := func(folder, more string) int {
		t.Helper()
		code, answer := request(t, f, "save", `{"title":"T","key":"t","publish":true,"entry_folder":"`+folder+`","fields":[{"name":"a","kind":"text","label":"A"}]`+more+`}`)
		if code == http.StatusOK {
			id = int64(answer["id"].(float64))
		}
		return code
	}
	for name, folder := range map[string]string{"root": "/", "relative": "requests", "no right": "/secret", "below": "/requests/other", "traversal": "/requests/../secret", "in an object": "/taken/deep"} {
		if code := save(folder, `,"entries":true`); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, code)
		}
	}
	if len(host.objects) != before {
		t.Fatal("a refused form was written")
	}
	if code := save(" /requests/ ", `,"entries":true`); code != http.StatusOK {
		t.Fatalf("save = %d", code)
	}
	d, err := f.Load(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	host.folders = nil
	for _, hook := range d.BeforeHooks() {
		if err := hook(t.Context(), form.NewSubmission(d.Name(), form.Locale{}, map[string]any{"a": "x"})); err != nil {
			t.Fatal(err)
		}
	}
	if len(host.entries) != 1 || len(host.folders) != 1 || host.folders[0] != "/requests" {
		t.Fatalf("entries = %+v in %v", host.entries, host.folders)
	}
	// A path changed by hand in the object editor never reaches the host.
	if _, err := f.build(t.Context(), content{Title: "T", Fields: `[{"name":"a","kind":"text","label":"A"}]`, delivery: delivery{Entries: true, EntryFolder: "../x"}}, Info{Key: "t"}, nil); err == nil {
		t.Fatal("invalid stored folder accepted")
	}
}
