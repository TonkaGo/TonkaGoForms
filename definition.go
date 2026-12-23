// Package forms converts editor field lists to native TonkaGo forms.
package forms

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

type field struct {
	Name     string
	Kind     form.Kind
	Label    string
	Required bool
	Options  []string
}

// Definition accepts an ordered field list. Projects add their own submission
// hooks, storage, captcha and delivery policy to the returned definition.
func Definition(name, source string) (*form.Definition, error) {
	if len(source) > 65536 || !regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$").MatchString(name) {
		return nil, errors.New("invalid form name or configuration size")
	}
	decoder := json.NewDecoder(bytes.NewBufferString(source))
	decoder.DisallowUnknownFields()
	var fields []field
	if err := decoder.Decode(&fields); err != nil {
		return nil, fmt.Errorf("decode form fields: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF || len(fields) == 0 || len(fields) > 64 {
		return nil, errors.New("expected one list of 1 to 64 fields")
	}
	d := form.New(name)
	valid := regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_]{0,63}$")
	for i, f := range fields {
		_, found := d.Field(f.Name)
		if !valid.MatchString(f.Name) || found || strings.TrimSpace(f.Label) == "" || len(f.Label) > 250 {
			return nil, fmt.Errorf("invalid field %d", i+1)
		}
		var opts []form.FieldOption
		opts = append(opts, form.Label(f.Label))
		if f.Required {
			opts = append(opts, form.Required())
		}
		switch f.Kind {
		case form.KindSelect, form.KindRadio, form.KindCheckboxes:
			if len(f.Options) == 0 || len(f.Options) > 100 {
				return nil, fmt.Errorf("invalid options for field %d", i+1)
			}
			seen := map[string]bool{}
			var choices []form.Choice
			for _, v := range f.Options {
				v = strings.TrimSpace(v)
				if v == "" || len(v) > 180 || seen[v] {
					return nil, fmt.Errorf("invalid option for field %d", i+1)
				}
				seen[v] = true
				choices = append(choices, form.Choice{Value: v, Label: v})
			}
			switch f.Kind {
			case form.KindSelect:
				d.Select(f.Name, choices, opts...)
			case form.KindRadio:
				d.Radio(f.Name, choices, opts...)
			case form.KindCheckboxes:
				d.Checkboxes(f.Name, choices, opts...)
			}
		case form.KindText:
			d.Text(f.Name, opts...)
		case form.KindEmail:
			d.Email(f.Name, opts...)
		case form.KindTextarea:
			d.Textarea(f.Name, opts...)
		case form.KindTel:
			d.Tel(f.Name, opts...)
		case form.KindURL:
			d.URL(f.Name, opts...)
		case form.KindNumber:
			d.Number(f.Name, opts...)
		case form.KindDate:
			d.Date(f.Name, opts...)
		case form.KindTime:
			d.Time(f.Name, opts...)
		case form.KindDateTimeLocal:
			d.DateTimeLocal(f.Name, opts...)
		case form.KindCheckbox:
			d.Checkbox(f.Name, opts...)
		default:
			return nil, fmt.Errorf("unsupported field type at %d", i+1)
		}
	}
	if err := d.Check(); err != nil {
		return nil, fmt.Errorf("validate form: %w", err)
	}
	return d, nil
}
