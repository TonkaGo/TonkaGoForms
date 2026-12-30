# Set up forms in a project

Without any options, editors can save submissions in the CMS and send them
with an e-mail document:

```go
builder, err := forms.New()
```

Add options for steps, checks and field types that need code. Editors choose
from what you register and never enter code.

## Actions

An action is a step in Go, for example to pass a submission to another
system. Editors find it under **After sending** as **Action of the project**.

```go
builder, err := forms.New(
	forms.WithTargets(forms.Target{
		Name:  "crm",
		Label: "Send to the CRM",
		Configure: func(d *form.Definition, _ forms.Info) error {
			d.After(func(ctx context.Context, s *form.Submission) error {
				return crm.Add(ctx, s.Values)
			})
			return nil
		},
	}),
)
```

`crm.Add` stands for your own function. `Configure` gets the finished
[form definition](https://tonkago.github.io/TonkaGoDocs/Core/forms/) and can use
everything the Core offers: `Mail`, `SaveObject`, `Before`, `After`, `Captcha`,
`Redirect`. It runs on each request, so do not open connections there.

- `info` has the ID, key and title of the form.
- Return an error when the form lacks a field you need. The builder then refuses to save. `ReplyToField` checks its field by itself.
- `Name` is stored with the form. A form whose action no longer exists is not shown and accepts nothing.
- The editor's button text, message and page after sending replace yours.

## Checks

A check is a rule in Go that editors select for a field.

```go
forms.WithChecks(forms.Check{
	Name:  "voucher",
	Label: "Voucher number",
	Run: func(value any) string {
		if text, _ := value.(string); !strings.HasPrefix(text, "TG-") {
			return "A voucher number starts with TG-."
		}
		return ""
	},
})
```

`value` is a `string`, a `float64` for numbers, or what an own field type
returns. The message can be a translation key. Optional empty fields are not checked.

## Own field types

Register a Core [`form.FieldType`](https://tonkago.github.io/TonkaGoDocs/Core/forms/#own-field-types)
to offer it in the builder. The same type works in Go forms and templates.

```go
forms.WithFieldTypes(stars.Field)
```

[`examples/stars`](https://github.com/TonkaGo/TonkaGoForms/blob/main/examples/stars/stars.go)
is a complete star rating with a test. Its styles are in
[`form.css`](https://github.com/TonkaGo/TonkaGoForms/blob/main/examples/form-brick/form.css).
Copy both and change them.

## Show a form in your own template

The [form brick](brick.md) is the simplest way. In a page controller, load the
form by its object ID and use the same call for GET and POST:

```go
type Contact struct {
	site.Controller
	Forms *forms.Forms
}

func (p Contact) Contact(c *site.Context) error {
	d, err := p.Forms.Load(c, 42)
	if errors.Is(err, forms.ErrUnavailable) {
		return nil // the page stays without the form
	}
	if err != nil {
		return err
	}
	return c.Form(d)
}

func (p Contact) ContactSubmit(c *site.FormContext) error {
	d, err := p.Forms.Load(c, 42)
	if err != nil {
		return err
	}
	return forms.Handle(c, d)
}
```

`forms.Handle` shows the form again with a message when a step fails, for
example the e-mail. With `c.Handle` the visitor gets an error page instead.

The template prints `{{ .Form.Render }}` or places each field with
`{{ .Form.Field "email" }}`.

## Definition in a page property

A form can also live in a text property of a page instead of an object.
Register the page with its site and template:

```go
page, err := builder.Page("default", "site/documents/booking.html",
	"booking", "booking_fields",
	func(siteKey string, doc site.DocumentInfo, d *form.Definition) error {
		d.Flash("Demo only. Nothing was sent.")
		return nil
	})
```

Add `tonkago.WithControllers([]site.Registration{page})` to the options. Paste
the JSON of the builder into the property `booking_fields`. With an invalid
definition the page appears without the form and the log names the cause.

The definition is a list of fields or, with a limit for the columns, an object:

```json
{"stack": "small", "fields": [
  {"name": "first_name", "label": "First name", "kind": "text", "width": 6},
  {"name": "last_name", "label": "Last name", "kind": "text", "width": 6}
]}
```

`width` counts columns of 12. In Go, use
[`form.Width`](https://tonkago.github.io/TonkaGoDocs/Core/forms/#fields-side-by-side).

## Saved submissions

Submissions are unpublished objects of the class `form_entry` in
`/form-entries/<form key>`. `summary` holds labels and values as text, `values`
the same as JSON by field key. Read them with
[`bundle.ObjectQuery`](https://tonkago.github.io/TonkaGoDocs/Core/bundles/) or
export them from the object list. Plan how long you keep them, the bundle
deletes nothing.

## Security

- `Load` returns only published objects of the class `form_definition`.
- Labels, help and options are escaped. An own field type must escape its values itself.
- The builder saves with the rights of the user. All writes need the CSRF token.
- To choose an e-mail document, the user must be allowed to view it. Recipients are plain addresses without names or line breaks.
- The page after sending must be on the same website.
- Visitors can never read saved submissions.
- The Core protects submissions with a token, a rate limit, a hidden trap field and a minimum time. A form with a CAPTCHA refuses every submission while none is set up.
- Forms work only on a domain that is entered for the website.
