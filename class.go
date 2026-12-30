package forms

import (
	"cmp"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

const permissionClasses = "classes.manage"

var (
	className = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)
	// reservedFields are columns of the objects in the core.
	reservedFields = []string{"id", "parent_id", "key", "path", "type", "class_id", "published", "data", "sort_index", "created_by", "created_at", "updated_at"}
)

// newField is a field of a class definition.
type newField struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Title   string   `json:"title,omitempty"`
	Options []string `json:"options,omitempty"`
}

// planFields finds an object field for each form field. It returns the object
// field by form field and what the class lacks. Fields that are already
// assigned stay, others are assigned when save names them. class is nil for a
// new one.
func planFields(list []field, class *bundle.ClassDetail, types map[string][]string, save []string) (map[string]string, []newField) {
	if class == nil {
		class = &bundle.ClassDetail{}
	}
	assigned, used, missing := map[string]string{}, map[string]bool{}, []newField{}
	suitable := func(f field, name string) *bundle.ClassField {
		target := findField(class, name)
		if target == nil || target.Locked || used[name] || !slices.Contains(types[string(f.Kind)], target.Type) {
			return nil
		}
		return target
	}
	assign := func(f field, target *bundle.ClassField) {
		assigned[f.Name], used[target.Name] = target.Name, true
		if options := missingOptions(f, target); len(options) > 0 && target.Type != "gender" {
			missing = append(missing, newField{Name: target.Name, Type: target.Type, Options: options})
		}
	}
	var open []field
	for _, f := range list {
		if target := suitable(f, f.ObjectField); target != nil {
			assign(f, target)
		} else if slices.Contains(save, f.Name) {
			open = append(open, f)
		}
	}
	var create []field
	for _, f := range open {
		if target := suitable(f, f.Name); target != nil {
			assign(f, target)
		} else {
			create = append(create, f)
		}
	}
	for _, f := range create {
		name := f.Name
		if slices.Contains(reservedFields, name) {
			name += "_value"
		}
		for used[name] || findField(class, name) != nil {
			name += "_2"
		}
		added := newField{Name: name, Type: types[string(f.Kind)][0], Title: f.Label}
		if added.Type == "select" || added.Type == "multiselect" {
			added.Options = optionKeys(f)
		}
		assigned[f.Name], used[name] = name, true
		missing = append(missing, added)
	}
	return assigned, missing
}

func optionKeys(f field) []string {
	var keys []string
	for _, o := range f.Options {
		keys = append(keys, strings.TrimSpace(o.Value))
	}
	return keys
}

// missingOptions are the keys that the object field does not accept.
func missingOptions(f field, target *bundle.ClassField) []string {
	allowed, limited := allowedValues(target)
	if !limited {
		return nil
	}
	return slices.DeleteFunc(optionKeys(f), func(key string) bool { return slices.Contains(allowed, key) })
}

// saveClass creates a class for the submissions of a form or adds what a class
// lacks. It never changes or removes an existing field. The host checks the
// right to manage classes.
func (f *Forms) saveClass(r *http.Request, access bundle.Access) (any, error) {
	var input struct {
		// Class is the key of an existing class, Name the name of a new one.
		Class  string          `json:"class"`
		Name   string          `json:"name"`
		Fields json.RawMessage `json:"fields"`
		// Save lists the form fields that still need an object field.
		Save []string `json:"save"`
	}
	if err := readJSON(r, &input); err != nil {
		return nil, err
	}
	host, ok := f.host.(bundle.SchemaHost)
	if !ok {
		return nil, errors.New("forms: the core version is too old")
	}
	if _, err := f.Definition("draft", string(input.Fields)); err != nil {
		return nil, err
	}
	saved, _ := readLayout(string(input.Fields)) // checked above
	var class *bundle.ClassDetail
	key := input.Class
	if key != "" {
		var err error
		if class, err = f.entryClass(r.Context(), access, key); err != nil {
			return nil, err
		}
		if class == nil {
			return nil, &Problem{Text: "Choose an object class that you may use."}
		}
	} else {
		if !className.MatchString(input.Name) {
			return nil, refuse(http.StatusUnprocessableEntity, "The class name starts with a letter and has only letters, digits and underscores.")
		}
		key = strings.ToLower(input.Name)
		// The host would extend a class with this key instead.
		classes, err := f.host.Classes(r.Context())
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == key || strings.EqualFold(c.Name, input.Name) }) {
			return nil, refuse(http.StatusConflict, "Another class already uses this name.")
		}
	}
	assigned, missing := planFields(saved.Fields, class, f.typesFor(), input.Save)
	if len(assigned) == 0 {
		return nil, &Problem{Text: "Choose at least one field."}
	}
	if len(missing) > 0 {
		definition, err := json.Marshal(map[string]any{"fields": missing})
		if err != nil {
			return nil, err
		}
		err = host.InstallSchema(r.Context(), access, bundle.Schema{Classes: []bundle.SchemaClass{{
			Key: key, Name: input.Name, GroupName: "Forms", Icon: "inbox", Definition: definition,
		}}})
		if errors.Is(err, bundle.ErrForbidden) || errors.Is(err, bundle.ErrNoAccess) {
			return nil, err
		}
		if err != nil {
			slog.WarnContext(r.Context(), "object class of a form refused", "class", key, "error", err)
			return nil, refuse(http.StatusUnprocessableEntity, "The class could not be saved. Add the fields in the class editor.")
		}
	}
	classes, err := f.host.Classes(r.Context())
	if err != nil {
		return nil, err
	}
	offered, err := f.entryClasses(r.Context(), access, classes)
	if err != nil {
		return nil, err
	}
	// Options from a select list cannot be added through the class.
	complete := true
	if class, err = f.entryClass(r.Context(), access, key); err != nil {
		return nil, err
	}
	for _, field := range saved.Fields {
		if class == nil {
			break
		}
		if target := findField(class, assigned[field.Name]); target != nil && len(missingOptions(field, target)) > 0 {
			complete = false
		}
	}
	return map[string]any{"class": key, "name": cmp.Or(input.Name, key), "assigned": assigned, "classes": offered, "complete": complete}, nil
}
