package forms

import (
	"embed"
	"encoding/json"
	"html/template"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/bundle"
)

//go:embed admin/* translations/*.json
var files embed.FS

type builder struct{}

func Bundle() tonkago.Bundle { return builder{} }

func (builder) Manifest() tonkago.BundleManifest {
	return tonkago.BundleManifest{
		Key: "forms", Name: "TonkaGoForms", Version: "0.1.0-beta.2", Description: "Build native form definitions",
		Permissions:       []string{"forms.manage"},
		PermissionCatalog: []tonkago.BundlePermission{{Key: "forms.manage", Label: "Manage forms"}},
		Navigation:        []tonkago.BundleNavigationItem{{Key: "forms-builder", Label: "Form builder", Icon: "dynamic_form", Route: "/admin/plugins/forms", Sidebar: true, Group: "communication", Permission: "forms.manage"}},
		Routes:            []tonkago.BundleRoute{{Method: "GET", Path: "/admin/plugins/forms"}, {Method: "GET", Path: "/admin/plugins/forms/builder.js"}, {Method: "GET", Path: "/admin/plugins/forms/builder.css"}},
	}
}

func (builder) Labels() map[string]map[string]string {
	var out map[string]map[string]string
	data, err := files.ReadFile("translations/studio.json")
	if err != nil || json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// The host authenticates the session and checks forms.manage on every route.
// The builder has no write endpoint and never accepts visitor submissions.
func (builder) AdminHandler() http.Handler {
	mux := http.NewServeMux()
	for name, kind := range map[string]string{"builder.js": "text/javascript", "builder.css": "text/css"} {
		mux.HandleFunc("GET /admin/plugins/forms/"+name, func(w http.ResponseWriter, r *http.Request) {
			asset, err := files.ReadFile("admin/" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", kind+"; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(asset)
		})
	}
	mux.HandleFunc("GET /admin/plugins/forms", func(w http.ResponseWriter, r *http.Request) {
		t := bundle.Translator(r)
		page, err := template.New("builder.html").Funcs(template.FuncMap{"t": t}).ParseFS(files, "admin/builder.html")
		if err != nil {
			http.Error(w, "Template unavailable", 500)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(w, r.Header.Get("X-Tonkago-Language")); err != nil {
			return
		}
	})
	return mux
}
