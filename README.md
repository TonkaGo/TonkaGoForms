# TonkaGo Forms

Build forms in Studio and choose what happens with each submission: save it in
the CMS, send an e-mail or hand it to project code.

![Form builder with the list of forms, the fields and the preview](docs/images/form-builder.png)

- All forms in one list, with drafts, versions, rights and trash.
- Fields side by side on wide screens and below each other on phones.
- Rules for length, numbers and format, with your own messages and a test field.
- CAPTCHA from Cloudflare, Google or hCaptcha, set up in Studio.
- Own checks, field types and actions from project code.
- A [brick as a template](docs/brick.md) to place forms on any page.

## Installation

Use Core v0.2.0-beta.28 or later.

```sh
go get github.com/TonkaGo/TonkaGoForms@v0.1.0-beta.4
```

Create the bundle and register it with the [form brick](docs/brick.md):

```go
builder, err := forms.New()
if err != nil {
	return err
}
return tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithBundle(builder),
	tonkago.WithBrickController("form", builder.Brick("form")),
)
```

Rebuild, run `translations install` and give **Manage forms** to the right
roles. Open **Form builder** once and choose **Install**. The bundle has no
database tables of its own.

[Build a form](docs/usage.md) · [Set up a project](docs/project.md) · [Form brick](docs/brick.md) · [Core forms](https://tonkago.github.io/TonkaGoDocs/Core/forms/)

## Upgrade

**From beta.3:** Open **Form builder** and choose **Install** once. This adds the
new settings to the object class and creates the class for submissions. Your
forms stay as they are. To list the forms by title in the brick, add
`"display": "select"` to the setting in your copy of `brick.json`.

**From beta.2:** `forms.Bundle()`, `forms.Definition` and `forms.Page` keep working.
A page with an invalid definition now appears without the form instead of an error.

## Development

Run `go test -race ./...`, `go vet ./...` and `node --check admin/builder.js`.
The host checks the session, `forms.manage` and the CSRF token before the bundle
gets a request.
