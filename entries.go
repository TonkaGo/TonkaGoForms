package forms

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

var (
	plainText = []string{"input", "textarea"}
	oneOf     = []string{"select", "gender", "input", "textarea"}

	// objectTypes tells which object fields can store a form field. Only types
	// that take the value as it is are listed, nothing is converted.
	objectTypes = map[form.Kind][]string{
		form.KindText:          {"input", "textarea", "firstname", "lastname"},
		form.KindTextarea:      {"textarea"},
		form.KindEmail:         {"email", "input", "textarea"},
		form.KindTel:           plainText,
		form.KindURL:           plainText,
		form.KindNumber:        {"number"},
		form.KindDate:          {"date"},
		form.KindTime:          {"time"},
		form.KindDateTimeLocal: {"datetime"},
		form.KindCheckbox:      {"checkbox"},
		form.KindSelect:        oneOf,
		form.KindRadio:         oneOf,
		form.KindCheckboxes:    {"multiselect"},
	}
	genders = []string{"male", "female", "other", "unknown"}
)

// objectField is a field of an object class as the builder offers it.
type objectField struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Type  string `json:"type"`
	// Required makes the form field required too.
	Required bool `json:"required"`
	// Options are the only accepted values, nil accepts all.
	Options []string `json:"options,omitempty"`
}

// objectClass is a class in which a form can save submissions.
type objectClass struct {
	Key    string        `json:"key"`
	Name   string        `json:"name"`
	Fields []objectField `json:"fields"`
}

// entryClasses lists the classes the user may use that have a suitable field.
func (f *Forms) entryClasses(ctx context.Context, access bundle.Access, classes []bundle.ClassInfo) ([]objectClass, error) {
	out := []objectClass{}
	for _, info := range classes {
		detail, err := f.classDetail(ctx, access, info)
		if err != nil {
			return nil, err
		}
		if detail == nil {
			continue
		}
		class := objectClass{Key: detail.Key, Name: cmp.Or(detail.Name, detail.Key)}
		for _, field := range detail.Fields {
			if !field.Locked && storable(field.Type) {
				options, _ := allowedValues(&field)
				class.Fields = append(class.Fields, objectField{Name: field.Name, Title: cmp.Or(field.Title, field.Name), Type: field.Type, Required: field.Required, Options: options})
			}
		}
		if len(class.Fields) > 0 {
			out = append(out, class)
		}
	}
	slices.SortFunc(out, func(a, b objectClass) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

func storable(objectType string) bool {
	for _, types := range objectTypes {
		if slices.Contains(types, objectType) {
			return true
		}
	}
	return false
}

// classDetail returns nil for a class of this bundle or without the right.
func (f *Forms) classDetail(ctx context.Context, access bundle.Access, info bundle.ClassInfo) (*bundle.ClassDetail, error) {
	host, ok := f.host.(bundle.ObjectQueryHost)
	if !ok || info.Key == ClassKey || info.Key == EntryClassKey {
		return nil, nil
	}
	detail, err := host.ClassDetail(ctx, access, info.ID)
	if errors.Is(err, bundle.ErrForbidden) || errors.Is(err, bundle.ErrNotFound) {
		return nil, nil
	}
	return detail, err
}

func (f *Forms) entryClass(ctx context.Context, access bundle.Access, key string) (*bundle.ClassDetail, error) {
	classes, err := f.host.Classes(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == key })
	if i < 0 {
		return nil, nil
	}
	return f.classDetail(ctx, access, classes[i])
}

// typesFor lists the object field types by field type for the builder. An own
// field type of the project is stored as text.
func (f *Forms) typesFor() map[string][]string {
	out := map[string][]string{}
	for name := range f.types {
		out[name] = plainText
	}
	for kind, types := range objectTypes {
		out[string(kind)] = types
	}
	return out
}

// checkEntryClass tells whether the class can store the fields that point to it.
func (f *Forms) checkEntryClass(ctx context.Context, access bundle.Access, chosen content) error {
	class, err := f.entryClass(ctx, access, chosen.EntryClass)
	if err != nil {
		return err
	}
	if class == nil {
		return &Problem{Text: "Choose an object class that you may use."}
	}
	saved, _ := readLayout(chosen.Fields)
	types, used := f.typesFor(), map[string]bool{}
	for i, field := range saved.Fields {
		if field.ObjectField == "" {
			continue
		}
		target := findField(class, field.ObjectField)
		if target == nil || target.Locked || !slices.Contains(types[string(field.Kind)], target.Type) {
			return &Problem{Field: i + 1, Text: "The object field is missing or does not fit this field type."}
		}
		if target.Required && !field.Required {
			return &Problem{Field: i + 1, Text: "The object field is required. Make this form field required too."}
		}
		if used[target.Name] {
			return &Problem{Field: i + 1, Text: "Another field is already saved in this object field."}
		}
		used[target.Name] = true
		if allowed, limited := allowedValues(target); limited && slices.ContainsFunc(field.Options, func(o option) bool { return !slices.Contains(allowed, strings.TrimSpace(o.Value)) }) {
			return &Problem{Field: i + 1, Text: "The keys of the options must be options of the object field too."}
		}
	}
	if len(used) == 0 {
		return &Problem{Text: "Choose the object field for at least one form field."}
	}
	return nil
}

func findField(class *bundle.ClassDetail, name string) *bundle.ClassField {
	if i := slices.IndexFunc(class.Fields, func(c bundle.ClassField) bool { return c.Name == name }); i >= 0 {
		return &class.Fields[i]
	}
	return nil
}

// allowedValues are the only values an object field accepts.
func allowedValues(field *bundle.ClassField) (values []string, limited bool) {
	switch field.Type {
	case "gender":
		return genders, true
	case "select", "multiselect":
		for _, option := range field.Options {
			values = append(values, option.Value)
		}
		return values, true
	}
	return nil, false
}

// objectFields maps the form fields to the object fields.
func objectFields(source string) map[string]string {
	saved, _ := readLayout(source)
	out := map[string]string{}
	for _, field := range saved.Fields {
		if field.ObjectField != "" {
			out[field.Name] = field.ObjectField
		}
	}
	return out
}

// objectData is a submission as data of the chosen class. A translatable
// object field gets the value in the language of the page.
func (f *Forms) objectData(ctx context.Context, access bundle.Access, s *form.Submission, classKey string, targets map[string]string) (map[string]any, error) {
	class, err := f.entryClass(ctx, access, classKey)
	if err != nil {
		return nil, err
	}
	if class == nil {
		return nil, fmt.Errorf("object class %q is not available", classKey)
	}
	data := map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(targets)) {
		value, sent := s.Values[name]
		if !sent {
			continue
		}
		target := findField(class, targets[name])
		if target == nil {
			return nil, fmt.Errorf("object class %q has no field %q", classKey, targets[name])
		}
		if target.Localized {
			language, err := f.entryLanguage(ctx, s.Locale.Language)
			if err != nil {
				return nil, err
			}
			value = map[string]any{language: value}
		}
		data[target.Name] = value
	}
	return data, nil
}

// entryLanguage is the page language, or the default one when it is unknown.
func (f *Forms) entryLanguage(ctx context.Context, page string) (string, error) {
	known, err := f.siteLanguages(ctx)
	if err != nil {
		return "", err
	}
	if len(known) == 0 || slices.ContainsFunc(known, func(l language) bool { return l.Code == page }) {
		return page, nil
	}
	return known[0].Code, nil
}
