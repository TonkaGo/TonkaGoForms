// Package stars is an example of an own form field type: a rating with one to
// five stars. Copy it into your project and change it.
package stars

import (
	"html/template"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const most = 5

var markup = template.Must(template.New("stars").Parse(
	`<span class="stars">{{range .Stars}}<label><input type="radio" id="{{$.ID}}-{{.}}" value="{{.}}" {{$.Attributes}}{{if eq . $.Value}} checked{{end}}>` +
		`<span aria-hidden="true">★</span><span class="stars-number">{{.}}</span></label>{{end}}</span>`))

// Field is the field type. The form stores the rating as a number.
var Field = form.FieldType{
	Name:     "stars",
	Label:    "Stars",
	Group:    true,
	Render:   render,
	Validate: validate,
	Display: func(value any, _ *form.Field, _ form.Locale) string {
		number, _ := value.(float64)
		return strconv.Itoa(int(number)) + "/" + strconv.Itoa(most)
	},
}

func render(in form.FieldInput) template.HTML {
	values := make([]string, most)
	for i := range values {
		values[i] = strconv.Itoa(i + 1)
	}
	var b strings.Builder
	if err := markup.Execute(&b, struct {
		form.FieldInput
		Stars []string
	}{in, values}); err != nil {
		return ""
	}
	return template.HTML(b.String())
}

func validate(value string, _ *form.Field, _ form.Locale) (any, string) {
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 || number > most {
		return nil, "Choose one to five stars."
	}
	return float64(number), ""
}
