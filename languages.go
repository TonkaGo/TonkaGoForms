package forms

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

const maxLanguages = 50

var languageCode = regexp.MustCompile(`^[a-zA-Z]{2,3}([_-][a-zA-Z0-9]{2,8})*$`)

// fieldTexts are the texts of a field in another language. An empty text
// falls back to the next language and at last to the text of the field.
type fieldTexts struct {
	Label          string `json:"label,omitempty"`
	Help           string `json:"help,omitempty"`
	Placeholder    string `json:"placeholder,omitempty"`
	PatternMessage string `json:"pattern_message,omitempty"`
	// Options has the label for each value of the field.
	Options map[string]string `json:"options,omitempty"`
}

func (t fieldTexts) tooLong() bool {
	return len(t.Label) > 250 || len(t.Help) > 500 || len(t.Placeholder) > 250 || len(t.PatternMessage) > 250 || len(t.Options) > maxOptions ||
		slices.ContainsFunc(slices.Collect(maps.Values(t.Options)), func(label string) bool { return len(label) > 180 })
}

// formTexts is what differs between languages after sending.
type formTexts struct {
	SubmitLabel string `json:"submit_label,omitempty"`
	Message     string `json:"message,omitempty"`
	Redirect    string `json:"redirect,omitempty"`
	Mail        int64  `json:"mail,omitempty"`
	Confirm     int64  `json:"confirm,omitempty"`
}

func validLanguages[T any](translations map[string]T) bool {
	for language := range translations {
		if !languageCode.MatchString(language) {
			return false
		}
	}
	return len(translations) <= maxLanguages
}

// in returns the field with the texts of the first language that has one.
func (e field) in(languages []string) field {
	e.labels = map[string]string{}
	for _, language := range slices.Backward(languages) {
		texts := e.Translations[language]
		e.Label = cmp.Or(strings.TrimSpace(texts.Label), e.Label)
		e.Help = cmp.Or(strings.TrimSpace(texts.Help), e.Help)
		e.Placeholder = cmp.Or(strings.TrimSpace(texts.Placeholder), e.Placeholder)
		e.PatternMessage = cmp.Or(strings.TrimSpace(texts.PatternMessage), e.PatternMessage)
		for value, label := range texts.Options {
			if label = strings.TrimSpace(label); label != "" {
				e.labels[value] = label
			}
		}
	}
	return e
}

// in returns the form with what applies after sending in these languages.
func (c content) in(languages []string) content {
	for _, language := range slices.Backward(languages) {
		texts := c.Translations[language]
		c.SubmitLabel = cmp.Or(texts.SubmitLabel, c.SubmitLabel)
		// A message and a page exclude each other, the page wins. A language
		// with its own message must not end up on the page of another one.
		if texts.Message != "" && texts.Redirect == "" {
			c.Redirect = ""
		}
		c.Message = cmp.Or(texts.Message, c.Message)
		c.Redirect = cmp.Or(texts.Redirect, c.Redirect)
		c.Mail = cmp.Or(texts.Mail, c.Mail)
		c.Confirm = cmp.Or(texts.Confirm, c.Confirm)
	}
	return c
}

// translated tells whether the form has texts in other languages.
func (c content) translated() bool {
	return !c.SingleLanguage && (len(c.Translations) > 0 || strings.Contains(c.Fields, `"translations"`))
}

// languages lists the languages with own settings after sending, sorted.
func (c content) languages() []string {
	if c.SingleLanguage {
		return nil
	}
	return slices.Sorted(maps.Keys(c.Translations))
}

// mails lists the e-mail documents for the recipients and for the visitor, the
// ones of the default language first.
func (c content) mails() (mails, confirms []int64) {
	mails, confirms = []int64{c.Mail}, []int64{c.Confirm}
	for _, language := range c.languages() {
		texts := c.Translations[language]
		mails, confirms = append(mails, texts.Mail), append(confirms, texts.Confirm)
	}
	return mails, confirms
}

// languages is the order in which a page looks for texts: its language and
// the fallbacks from the settings. The default language is the form itself.
func (f *Forms) languages(ctx context.Context, language string) []string {
	if language == "" {
		return nil
	}
	out := []string{language}
	if f.host == nil {
		return out
	}
	known, err := f.host.Languages(ctx)
	if err != nil {
		slog.WarnContext(ctx, "languages not readable", "error", err)
		return out
	}
	find := func(code string) bundle.Language {
		if i := slices.IndexFunc(known, func(l bundle.Language) bool { return l.Code == code }); i >= 0 {
			return known[i]
		}
		return bundle.Language{}
	}
	page := find(language)
	if page.IsDefault {
		return out
	}
	for _, code := range page.Fallbacks {
		if find(code).IsDefault {
			break
		}
		out = append(out, code)
	}
	return out
}

// pageLanguage reads the language of the page from the context of a
// controller, "" for any other context.
func pageLanguage(ctx context.Context) string {
	switch c := ctx.(type) {
	case *site.BrickContext:
		return c.Language
	case *site.BrickFormContext:
		return c.Language
	case *site.FormContext:
		return c.Language
	case *site.Context:
		return c.Language
	}
	return ""
}
