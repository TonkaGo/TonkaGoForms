package forms

import (
	"context"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// translationDomain holds the texts of all forms. The host names the domain
// like the bundle.
const translationDomain = "forms"

// texts lists what visitors read, whether it is a plain text or a key.
func (c content) texts() []string {
	saved, _ := readLayout(c.Fields)
	var out []string
	for _, field := range saved.Fields {
		out = append(out, field.Label, field.Placeholder, field.Help, field.PatternMessage)
		out = append(out, field.Options...)
	}
	return append(out, c.SubmitLabel, c.Message)
}

// registerTexts offers the texts under Translations. The form is saved
// already, so a failure only goes to the log.
func (f *Forms) registerTexts(ctx context.Context, access bundle.Access, saved content) {
	host, ok := f.host.(bundle.TranslationHost)
	if !ok {
		return
	}
	if err := host.RegisterTranslations(ctx, access, saved.texts()); err != nil {
		slog.WarnContext(ctx, "form texts not registered for translation", "error", err)
	}
}
