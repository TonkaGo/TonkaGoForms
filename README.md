# TonkaGo Forms

Editors build forms in Studio, with rules and a live preview. The project
decides in Go what happens with a submission.

![Form builder with a tour feedback form, rules and preview](docs/images/form-builder.png)

- Forms are saved as objects, with drafts, versions and rights.
- Rules for length, numbers and format, with your own messages and a test field.
- Own checks, field types and destinations from project code.
- A [brick as a template](docs/brick.md) to place forms on any page.

## Installation

Use Core v0.2.0-beta.27 or later.

```sh
go get github.com/TonkaGo/TonkaGoForms@v0.1.0-beta.3
```

Register the bundle with at least one destination. The example shows a message
and stores nothing.

```go
builder, err := forms.New(forms.WithTargets(forms.Target{
	Name: "demo", Label: "Demo",
	Configure: func(d *form.Definition, _ forms.Info) error {
		d.Flash("Thank you.")
		return nil
	},
}))
// Handle err, then add tonkago.WithBundle(builder) to tonkago.Run.
```

Rebuild, run `translations install` and give **Manage forms** to the right
roles. The bundle has no database tables of its own.

[Build a form](docs/usage.md) · [Set up a project](docs/project.md) · [Form brick](docs/brick.md) · [Core forms](https://tonkago.github.io/TonkaGoDocs/Core/forms/)

## Upgrade from beta.2

`forms.Bundle()`, `forms.Definition` and `forms.Page` keep working. A page with an
invalid definition now appears without the form instead of an error.

## Development

Run `go test -race ./...`, `go vet ./...` and `node --check admin/builder.js`.
The host checks the session, `forms.manage` and the CSRF token before the bundle
gets a request.
