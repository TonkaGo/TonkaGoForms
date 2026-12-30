package forms

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const (
	maxSource  = 256 << 10
	maxFields  = 64
	maxOptions = 100
	maxLength  = 10000
	maxPattern = 300
)

type field struct {
	Name           string    `json:"name"`
	Kind           form.Kind `json:"kind"`
	Label          string    `json:"label"`
	Required       bool      `json:"required"`
	Help           string    `json:"help"`
	Placeholder    string    `json:"placeholder"`
	Options        []option  `json:"options"`
	MinLength      int       `json:"min_length"`
	MaxLength      int       `json:"max_length"`
	Min            *float64  `json:"min"`
	Max            *float64  `json:"max"`
	Pattern        string    `json:"pattern"`
	PatternMessage string    `json:"pattern_message"`
	Checks         []string  `json:"checks"`
	// Width counts columns of 12, 0 is the whole row.
	Width int `json:"width"`
	// ObjectField stores the value when the form has an own object class.
	ObjectField string `json:"object_field"`
	// Translations has the texts by language.
	Translations map[string]fieldTexts `json:"translations"`
	// labels are the translated options, see in.
	labels map[string]string
}

// option is one choice of a field. The value is saved, the label is shown. In
// JSON a plain text is both.
type option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func (o *option) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &o.Value) == nil {
		o.Label = o.Value
		return nil
	}
	type plain option
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	err := decoder.Decode((*plain)(o))
	o.Label = cmp.Or(strings.TrimSpace(o.Label), o.Value)
	return err
}

// layout is a field list with settings for the whole form. A plain list of
// fields is valid too.
type layout struct {
	Stack  form.Stack `json:"stack"`
	Fields []field    `json:"fields"`
}

func readLayout(source string) (layout, bool) {
	var out layout
	target := any(&out)
	if strings.HasPrefix(strings.TrimSpace(source), "[") {
		target = &out.Fields
	}
	decoder := json.NewDecoder(strings.NewReader(source))
	decoder.DisallowUnknownFields()
	return out, decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

// Problem is a mistake in a field list that the editor can correct. Text is
// English, the builder shows it in the language of the user.
type Problem struct {
	// Field counts from 1, 0 concerns the whole form.
	Field int
	Text  string
}

func (p *Problem) Error() string {
	if p.Field > 0 {
		return fmt.Sprintf("form field %d: %s", p.Field, p.Text)
	}
	return "form: " + p.Text
}

var (
	formName  = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	fieldName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)

	widths = []int{0, 3, 4, 6, 8, 9, 12}
	stacks = []form.Stack{"", form.StackSmall, form.StackMedium, form.StackLarge}

	textKinds   = []form.Kind{form.KindText, form.KindEmail, form.KindTel, form.KindURL, form.KindTextarea}
	choiceKinds = []form.Kind{form.KindSelect, form.KindRadio, form.KindCheckboxes}
)

// Definition builds a form from an ordered field list with the built-in field
// types. Projects add their own submission hooks, storage, captcha and
// delivery policy to it. Use Forms.Definition for own types and checks.
func Definition(name, source string) (*form.Definition, error) {
	return new(Forms).Definition(name, source)
}

// Definition builds a form from an ordered field list, including the field
// types and checks of the project. It has the texts of the default language.
func (f *Forms) Definition(name, source string) (*form.Definition, error) {
	return f.definition(name, source, nil)
}

func (f *Forms) definition(name, source string, languages []string) (*form.Definition, error) {
	if !formName.MatchString(name) {
		return nil, errors.New("invalid form name")
	}
	if len(source) > maxSource {
		return nil, &Problem{Text: "The form is too large."}
	}
	saved, ok := readLayout(source)
	if !ok || !slices.Contains(stacks, saved.Stack) {
		return nil, &Problem{Text: "The definition is not a valid field list."}
	}
	fields := saved.Fields
	if len(fields) == 0 || len(fields) > maxFields {
		return nil, &Problem{Text: "A form needs 1 to 64 fields."}
	}
	d := form.New(name).StackBelow(saved.Stack).TranslationDomain(translationDomain)
	for i, entry := range fields {
		if !validLanguages(entry.Translations) || slices.ContainsFunc(slices.Collect(maps.Values(entry.Translations)), fieldTexts.tooLong) {
			return nil, &Problem{Field: i + 1, Text: "A translation is too long or has an unknown language."}
		}
		if text := f.add(d, entry.in(languages)); text != "" {
			return nil, &Problem{Field: i + 1, Text: text}
		}
	}
	if err := d.Check(); err != nil {
		return nil, fmt.Errorf("validate form: %w", err)
	}
	return d, nil
}

// add appends one field and returns what is wrong with it.
func (f *Forms) add(d *form.Definition, entry field) string {
	if !fieldName.MatchString(entry.Name) {
		return "The key starts with a letter and has only letters, digits and underscores."
	}
	if _, taken := d.Field(entry.Name); taken {
		return "Another field already uses this key."
	}
	if strings.TrimSpace(entry.Label) == "" || len(entry.Label) > 250 {
		return "Enter a label with at most 250 characters."
	}
	if len(entry.Help) > 500 || len(entry.Placeholder) > 250 || len(entry.PatternMessage) > 250 {
		return "A text is too long."
	}
	if !slices.Contains(widths, entry.Width) {
		return "Choose one of the offered widths."
	}
	options := []form.FieldOption{form.Width(entry.Width), form.Label(entry.Label), form.Help(entry.Help), form.Placeholder(entry.Placeholder)}
	if entry.Required {
		options = append(options, form.Required())
	}
	custom, isCustom := f.types[string(entry.Kind)]
	rules, text := f.rules(entry, isCustom)
	if text != "" {
		return text
	}
	options = append(options, rules...)
	needsChoices := slices.Contains(choiceKinds, entry.Kind) || isCustom && custom.Choices
	var choices []form.Choice
	if needsChoices {
		if choices, text = readChoices(entry.Options); text != "" {
			return text
		}
		for i, c := range choices {
			choices[i].Label = cmp.Or(entry.labels[c.Value], c.Label)
		}
	} else if len(entry.Options) > 0 {
		return "This field type has no options."
	}
	switch entry.Kind {
	case form.KindSelect:
		d.Select(entry.Name, choices, options...)
	case form.KindRadio:
		d.Radio(entry.Name, choices, options...)
	case form.KindCheckboxes:
		d.Checkboxes(entry.Name, choices, options...)
	case form.KindText:
		d.Text(entry.Name, options...)
	case form.KindEmail:
		d.Email(entry.Name, options...)
	case form.KindTextarea:
		d.Textarea(entry.Name, options...)
	case form.KindTel:
		d.Tel(entry.Name, options...)
	case form.KindURL:
		d.URL(entry.Name, options...)
	case form.KindNumber:
		d.Number(entry.Name, options...)
	case form.KindDate:
		d.Date(entry.Name, options...)
	case form.KindTime:
		d.Time(entry.Name, options...)
	case form.KindDateTimeLocal:
		d.DateTimeLocal(entry.Name, options...)
	case form.KindCheckbox:
		d.Checkbox(entry.Name, options...)
	default:
		if !isCustom {
			return "This field type is not available."
		}
		d.Custom(entry.Name, custom, append(options, form.Options(choices))...)
	}
	return ""
}

func readChoices(options []option) ([]form.Choice, string) {
	if len(options) == 0 || len(options) > maxOptions {
		return nil, "Enter 1 to 100 options."
	}
	choices := make([]form.Choice, 0, len(options))
	for _, o := range options {
		value := strings.TrimSpace(o.Value)
		if value == "" || len(value) > 180 || len(o.Label) > 180 || slices.ContainsFunc(choices, func(c form.Choice) bool { return c.Value == value }) {
			return nil, "An option is empty, too long or listed twice."
		}
		choices = append(choices, form.Choice{Value: value, Label: o.Label})
	}
	return choices, ""
}

// rules reads length, range, pattern and checks. A rule that the field type
// ignores is refused, so nobody relies on it.
func (f *Forms) rules(entry field, isCustom bool) ([]form.FieldOption, string) {
	const unfit = "This rule does not fit the field type."
	var options []form.FieldOption
	isText := slices.Contains(textKinds, entry.Kind) || isCustom
	if entry.MinLength != 0 || entry.MaxLength != 0 {
		limit := 500
		if entry.Kind == form.KindTextarea {
			limit = maxLength
		}
		if entry.MaxLength != 0 {
			limit = entry.MaxLength
		}
		switch {
		case !isText:
			return nil, unfit
		case entry.MinLength < 0 || entry.MaxLength < 0 || limit > maxLength || entry.MinLength > limit:
			return nil, "Check the minimum and maximum length."
		}
		options = append(options, form.MinLen(entry.MinLength), form.MaxLen(entry.MaxLength))
	}
	if entry.Min != nil || entry.Max != nil {
		if entry.Kind != form.KindNumber && !isCustom {
			return nil, unfit
		}
		if entry.Min != nil && entry.Max != nil && *entry.Min > *entry.Max {
			return nil, "The smallest number is larger than the largest one."
		}
		if entry.Min != nil {
			options = append(options, form.Min(*entry.Min))
		}
		if entry.Max != nil {
			options = append(options, form.Max(*entry.Max))
		}
	}
	if entry.Pattern != "" {
		if !isText {
			return nil, unfit
		}
		if _, ok := compilePattern(entry.Pattern); !ok {
			return nil, "The regular expression is not valid."
		}
		options = append(options, form.Pattern(entry.Pattern, entry.PatternMessage))
	}
	for i, name := range entry.Checks {
		check, ok := f.checks[name]
		if !ok || slices.Contains(entry.Checks[:i], name) {
			return nil, "A check of this field is not available."
		}
		if entry.Kind == form.KindCheckbox || entry.Kind == form.KindCheckboxes {
			return nil, unfit
		}
		options = append(options, form.Check(check.Run))
	}
	return options, ""
}

// compilePattern accepts what form.Pattern can use: RE2 needs no protection
// against slow expressions, but form.Pattern panics on an invalid one.
func compilePattern(pattern string) (*regexp.Regexp, bool) {
	if len(pattern) > maxPattern || !utf8.ValidString(pattern) {
		return nil, false
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, false
	}
	whole, err := regexp.Compile(`^(?:` + pattern + `)$`)
	return whole, err == nil
}
