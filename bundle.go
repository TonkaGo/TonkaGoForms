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

const (
	adminRoute       = "/admin/plugins/forms"
	permissionManage = "forms.manage"
)

var (
	_ tonkago.Bundle        = (*Forms)(nil)
	_ tonkago.LabelProvider = (*Forms)(nil)
	_ bundle.HostAware      = (*Forms)(nil)
)

// Manifest describes the bundle.
func (f *Forms) Manifest() tonkago.BundleManifest {
	return tonkago.BundleManifest{
		Key: "forms", Name: "TonkaGoForms", Version: "1.0.0-rc.4", Description: "Build native form definitions",
		MinCore: "1.0.0-rc.9", MinStudio: "1.0.0-rc.2",
		Permissions:       []string{permissionManage},
		PermissionCatalog: []tonkago.BundlePermission{{Key: permissionManage, Label: "Manage forms"}},
		Navigation:        []tonkago.BundleNavigationItem{{Key: "forms-builder", Label: "Form builder", Icon: "dynamic_form", Route: adminRoute, Sidebar: true, Group: "communication", Permission: permissionManage}},
		Routes: []tonkago.BundleRoute{
			{Method: "GET", Path: adminRoute},
			{Method: "GET", Path: adminRoute + "/builder.js"},
			{Method: "GET", Path: adminRoute + "/builder.css"},
			{Method: "GET", Path: adminRoute + "/api/start"},
			{Method: "GET", Path: adminRoute + "/api/form"},
			{Method: "POST", Path: adminRoute + "/api/check"},
			{Method: "POST", Path: adminRoute + "/api/test"},
			{Method: "POST", Path: adminRoute + "/api/save"},
			{Method: "POST", Path: adminRoute + "/api/setup"},
			{Method: "POST", Path: adminRoute + "/api/captcha"},
			{Method: "POST", Path: adminRoute + "/api/class"},
		},
	}
}

func catalogs() map[string]map[string]string {
	var out map[string]map[string]string
	data, err := files.ReadFile("translations/studio.json")
	if err != nil || json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// Labels are the Studio texts in German, French, Italian and Spanish.
func (f *Forms) Labels() map[string]map[string]string { return catalogs() }

// AdminHandler serves the builder. The host checks the session, forms.manage
// and, for writes, the CSRF token on every route before it. It never accepts
// visitor submissions.
func (f *Forms) AdminHandler() http.Handler {
	mux := http.NewServeMux()
	for name, kind := range map[string]string{"builder.js": "text/javascript", "builder.css": "text/css"} {
		mux.HandleFunc("GET "+adminRoute+"/"+name, func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("GET "+adminRoute, servePage)
	mux.HandleFunc("GET "+adminRoute+"/api/start", f.answer(f.start))
	mux.HandleFunc("GET "+adminRoute+"/api/form", f.answer(f.open))
	mux.HandleFunc("POST "+adminRoute+"/api/check", f.answer(f.check))
	mux.HandleFunc("POST "+adminRoute+"/api/test", f.answer(f.test))
	mux.HandleFunc("POST "+adminRoute+"/api/save", f.answer(f.save))
	mux.HandleFunc("POST "+adminRoute+"/api/setup", f.answer(f.setup))
	mux.HandleFunc("POST "+adminRoute+"/api/captcha", f.answer(f.saveCaptcha))
	mux.HandleFunc("POST "+adminRoute+"/api/class", f.answer(f.saveClass))
	return mux
}

func servePage(w http.ResponseWriter, r *http.Request) {
	t := bundle.Translator(r)
	page, err := template.New("builder.html").Funcs(template.FuncMap{"t": t}).ParseFS(files, "admin/builder.html")
	if err != nil {
		http.Error(w, "Template unavailable", http.StatusInternalServerError)
		return
	}
	// The catalog keys are the English texts of the script.
	texts := map[string]string{}
	for text := range catalogs()["de"] {
		texts[text] = t(text)
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, map[string]any{"Language": r.Header.Get("X-Tonkago-Language"), "Texts": texts})
}
