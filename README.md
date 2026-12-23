# TonkaGo Forms

Design a field list in Studio and use it with the native TonkaGo form
renderer and submission handler. Drag to reorder fields or use the arrow
buttons. Preview the result without sending any data.

![English form builder with a hiking trip request and live preview](docs/images/form-builder.png)

## Installation

Use Core v0.2.0-beta.25 or later. Add the bundle to the project binary.

```sh
go get github.com/TonkaGo/TonkaGoForms@v0.1.0-beta.2
```

Import `forms "github.com/TonkaGo/TonkaGoForms"` and register
`tonkago.WithBundle(forms.Bundle())` in the application options. Rebuild,
install the translation catalogs and grant **Manage forms** to the
appropriate roles. Open **Communication → Form builder** in Studio.
This editor needs no additional database tables.

[Build a working form](docs/usage.md) · [Core forms](https://tonkago.github.io/TonkaGoDocs/Core/forms/)

## Development

Run `go test -race ./...`, `go vet ./...` and `node --check admin/builder.js`.
The builder uses the shared Studio plugin styles and controls. The host
checks the session and the `forms.manage` permission before serving it.
