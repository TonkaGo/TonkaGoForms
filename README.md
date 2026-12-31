# TonkaGo Forms

Build forms in Studio and choose what happens with each submission: save it in
the CMS, send an e-mail or hand it to project code.

![Form builder with the list of forms, the fields and the preview](docs/images/form-builder.png)

- All forms in one list, with drafts, versions, rights and trash.
- One form for all languages, with the language switcher of the object editor.
- Fields side by side on wide screens and below each other on phones.
- Rules for length, numbers and format, with your own messages and a test field.
- CAPTCHA from Cloudflare, Google or hCaptcha, set up in Studio.
- Own checks, field types and actions from project code.
- A [brick as a template](docs/brick.md) to place forms on any page.

## Installation

Use Core 2026.12.0 or later and Studio 2026.12.0 or later.

In a project that started from the [Skeleton](https://github.com/TonkaGo/skeleton):

```bash
tonkago require forms
bash scripts/update.sh
```

The [project tool](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/project-tool.md) adds the matching version, registers the bundle and prepares
its database.

To place forms with the [form brick](docs/brick.md), register the bundle yourself in
`cmd/tonkago/main.go` instead:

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
roles. The first form that you save creates the object class for forms. This
needs the right to manage classes. The bundle has no database tables of its own.

[Build a form](docs/usage.md) · [Set up a project](docs/project.md) · [Form brick](docs/brick.md) · [Core forms](https://docs.tonkago.com/Core/forms/)

## Upgrade

After an update that adds settings, someone with the right to manage classes
saves any form once. This adds the new fields to the object class, your forms
stay as they are.

**From 2026.12.1 or older:** Open and save each form once. This moves its texts
for all languages into translatable fields; until then it works as before. When
all forms are saved, you can remove `submit_label`, `message`, `redirect`,
`translations`, `mail_document` and `confirm_document` from the class
`FormDefinition`. An older version of the bundle cannot read moved forms: make a
backup before the update.

**From v1.0.0-rc.1:** Update Core and Studio first. Run `translations install`,
then save a form as described above. If you made one form per language, add the
translations to one of them, choose it on the pages of all languages and delete
the others.

**From beta.3:** Save a form as described above. To list the forms by title in
the brick, add `"display": "select"` to the setting in your copy of `brick.json`.

**From beta.2:** `forms.Bundle()`, `forms.Definition` and `forms.Page` keep working.
A page with an invalid definition now appears without the form instead of an error.

## Development

Run `go test -race ./...`, `go vet ./...` and `node --check admin/builder.js`.
The host checks the session, `forms.manage` and the CSRF token before the bundle
gets a request.
