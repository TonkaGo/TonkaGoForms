package forms

import (
	"context"
	"log/slog"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// translationDomain holds the texts of all forms. The host names the domain
// like the bundle.
const translationDomain = "forms"

// texts lists what visitors read, whether it is a plain text or a key. A text
// that the form translates into all these languages is left out.
func (c content) texts(languages []string) []string {
	saved, _ := readLayout(c.Fields)
	var out []string
	add := func(text string, translation func(language string) string) {
		if len(languages) == 0 || slices.ContainsFunc(languages, func(l string) bool { return translation(l) == "" }) {
			out = append(out, text)
		}
	}
	for _, field := range saved.Fields {
		texts := field.Translations
		add(field.Label, func(l string) string { return texts[l].Label })
		add(field.Placeholder, func(l string) string { return texts[l].Placeholder })
		add(field.Help, func(l string) string { return texts[l].Help })
		add(field.PatternMessage, func(l string) string { return texts[l].PatternMessage })
		for _, option := range field.Options {
			add(option.Label, func(l string) string { return texts[l].Options[option.Value] })
		}
	}
	add(c.SubmitLabel, func(l string) string { return c.Translations[l].SubmitLabel })
	add(c.Message, func(l string) string { return c.Translations[l].Message })
	return out
}

// registerTexts offers the texts under Translations. The form is saved
// already, so a failure only goes to the log.
func (f *Forms) registerTexts(ctx context.Context, access bundle.Access, saved content) {
	host, ok := f.host.(bundle.TranslationHost)
	if !ok || saved.SingleLanguage {
		return
	}
	known, err := f.siteLanguages(ctx)
	var others []string
	for _, l := range known {
		if !l.Default {
			others = append(others, l.Code)
		}
	}
	if err == nil {
		err = host.RegisterTranslations(ctx, access, saved.texts(others))
	}
	if err != nil {
		slog.WarnContext(ctx, "form texts not registered for translation", "error", err)
	}
}
