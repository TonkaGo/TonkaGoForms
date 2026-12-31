package forms

import "maps"

const (
	// languageField names the language of the texts in the form itself, the
	// default language when it was saved. Only the current format has it.
	languageField = "language"
	// The fields with a value for each language.
	submitField   = "button_text"
	messageField  = "success_message"
	redirectField = "success_page"
	// mailField and confirmField are relations, so the core checks on every
	// save, also in the object editor and in imports, that the user may view
	// the e-mail document of each language.
	mailField    = "notification_email"
	confirmField = "confirmation_email"
)

// translatedField is a setting that differs between languages.
type translatedField struct {
	name  string
	read  func(texts *formTexts, value any)
	write func(texts formTexts) any
}

var translatedFields = []translatedField{
	{submitField, func(t *formTexts, v any) { t.SubmitLabel, _ = v.(string) }, func(t formTexts) any { return t.SubmitLabel }},
	{messageField, func(t *formTexts, v any) { t.Message, _ = v.(string) }, func(t formTexts) any { return t.Message }},
	{redirectField, func(t *formTexts, v any) { t.Redirect, _ = v.(string) }, func(t formTexts) any { return t.Redirect }},
	{mailField, func(t *formTexts, v any) { t.Mail = firstDocument(v) }, func(t formTexts) any { return mailDocument(t.Mail) }},
	{confirmField, func(t *formTexts, v any) { t.Confirm = firstDocument(v) }, func(t formTexts) any { return mailDocument(t.Confirm) }},
}

// readContent reads a stored form. defaultLanguage is the one of the website,
// "" keeps the language in which the form was saved.
func readContent(data map[string]any, defaultLanguage string) content {
	text := func(name string) string { value, _ := data[name].(string); return value }
	out := content{Title: text("title"), Fields: text("fields"), delivery: readDelivery(data)}
	out.SingleLanguage, _ = data["single_language"].(bool)
	saved := text(languageField)
	if saved == "" {
		readLegacy(&out, data)
		return out
	}
	out.Translations = readTranslations(data)
	base := out.Translations[saved]
	delete(out.Translations, saved)
	out.setTexts(base)
	if defaultLanguage != "" && defaultLanguage != saved {
		// The website has another default language now. What it lacks still
		// comes from the former one, which keeps its texts.
		out = out.in([]string{defaultLanguage})
		delete(out.Translations, defaultLanguage)
		if base != (formTexts{}) {
			out.Translations[saved] = base
		}
	}
	// The core checked every document of these relations.
	mails, confirms := out.mails()
	out.mailAllow, out.confirmAllow = documentSet(mails), documentSet(confirms)
	return out
}

// readTranslations collects the settings by language, without empty ones.
func readTranslations(data map[string]any) map[string]formTexts {
	out := map[string]formTexts{}
	for _, field := range translatedFields {
		values, _ := data[field.name].(map[string]any)
		for language, value := range values {
			texts := out[language]
			field.read(&texts, value)
			out[language] = texts
		}
	}
	maps.DeleteFunc(out, func(_ string, texts formTexts) bool { return texts == formTexts{} })
	return out
}

// data is the form as the object stores it. language is the default language
// of the website, stored is the current object. An import keeps every value it
// does not get, so what is gone has to be written empty.
func (c content) data(language string, stored map[string]any) map[string]any {
	data := c.delivery.data()
	data["title"], data["fields"], data["single_language"], data[languageField] = c.Title, c.Fields, c.SingleLanguage, language
	texts := maps.Clone(c.Translations)
	if texts == nil {
		texts = map[string]formTexts{}
	}
	texts[language] = formTexts{SubmitLabel: c.SubmitLabel, Message: c.Message, Redirect: c.Redirect, Mail: c.Mail, Confirm: c.Confirm}
	for _, field := range translatedFields {
		values := map[string]any{}
		old, _ := stored[field.name].(map[string]any)
		for known := range old {
			values[known] = field.write(formTexts{})
		}
		for known, t := range texts {
			values[known] = field.write(t)
		}
		data[field.name] = values
	}
	clearLegacy(data, stored)
	return data
}

func (c *content) setTexts(texts formTexts) {
	c.SubmitLabel, c.Message, c.Redirect, c.Mail, c.Confirm = texts.SubmitLabel, texts.Message, texts.Redirect, texts.Mail, texts.Confirm
}

// documentSet is the set of these e-mail documents.
func documentSet(ids []int64) map[int64]bool {
	out := map[int64]bool{}
	for _, id := range ids {
		if id > 0 {
			out[id] = true
		}
	}
	return out
}
