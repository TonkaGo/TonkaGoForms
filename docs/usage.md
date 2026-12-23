# Build a form in Studio

1. Open **Communication → Form builder** in Studio. Select **Add field**. Set a stable key and a human-readable label.
2. Choose text, email, phone, URL, number, date, time, local date-time, textarea, checkbox, select, radio or checkboxes. Enter one option per line for a list.
3. Mark required fields and use the drag handle or arrow buttons to change their order.
4. Download the definition or copy it from the JSON field before leaving the page. Paste a saved definition and choose **Load JSON** to continue editing. The preview is disabled and never submits.
5. Place the JSON in a text property named `booking_fields` on the intended page. Check inheritance, site and language before publishing. Assign the template registered below. An editor needs the normal document rights to save that property.

## Project integration

The project controls what happens on submission. This example is a sandbox.
It validates the submission and displays a notice without storing or sending data.

```go
import (
    "github.com/TonkaGo/TonkaGoCore"
    "github.com/TonkaGo/TonkaGoCore/site"
    "github.com/TonkaGo/TonkaGoCore/site/form"
    forms "github.com/TonkaGo/TonkaGoForms"
)

func bookingPage() (tonkago.RunOption, error) {
    page, err := forms.Page("default", "site/documents/booking.html",
        "booking", "booking_fields",
        func(siteKey string, doc site.DocumentInfo, d *form.Definition) error {
            d.Flash("Demo only. Nothing was sent.")
            return nil
        })
    if err != nil {
        return nil, err
    }
    return tonkago.WithControllers([]site.Registration{page}), nil
}
```

Include the returned option alongside the bundle in the application's
`tonkago.Run` options. Use the project's layout and render the form in
`site/documents/booking.html`.

```html
{{ define "content" }}
  {{ .Form.Render }}
{{ end }}
```

For a custom controller, call `forms.Definition("booking", source)` for GET
and POST. Pass the result to `c.Form` and `c.Handle` respectively. Use the
same trusted project settings in both actions. The source must come from
the document or approved configuration. Never use the submitted payload
as a definition.

## Boundaries

An empty or invalid definition makes the page answer with an error. Open the
page after you publish it. Forms work only on a domain that is entered for the website.

A definition can contain up to 64 fields and 64 KiB. Keys start with a
letter, followed by letters, digits or underscores. Use distinct keys.
Do not collect sensitive information in a test form. Labels and choices
are text. The project must explicitly configure deliveries, object writes,
file storage and any provider credentials. Restrict the fields sent to
each destination. Use native Core validation, CAPTCHA and flow APIs
where the project needs additional rules. Time inputs preserve local
minutes. Treat the site time zone explicitly.
