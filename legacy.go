package forms

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// Versions up to 2026.12.1 stored the texts of the default language in plain
// fields, those of the other languages as JSON in one field and all e-mail
// documents in one relation. Such a form works unchanged until the builder
// saves it in the current format.
const (
	legacyMailField    = "mail_document"
	legacyConfirmField = "confirm_document"
)

// legacyFields are no longer part of the class. Existing classes keep them.
var legacyFields = []string{"submit_label", "message", "redirect", "translations", legacyMailField, legacyConfirmField}

func readLegacy(out *content, data map[string]any) {
	text := func(name string) string { value, _ := data[name].(string); return value }
	out.setTexts(formTexts{SubmitLabel: text("submit_label"), Message: text("message"), Redirect: text("redirect"), Mail: firstDocument(data[legacyMailField]), Confirm: firstDocument(data[legacyConfirmField])})
	out.mailAllow, out.mailLost = mailReferences(data[legacyMailField]), needsMail(data)
	out.confirmAllow = mailReferences(data[legacyConfirmField])
	if saved := text("translations"); saved != "" && json.Unmarshal([]byte(saved), &out.Translations) != nil {
		out.Translations = nil // changed by hand, the form still works
	}
}

// clearLegacy empties the former fields that the stored object still has.
func clearLegacy(data, stored map[string]any) {
	for _, name := range legacyFields {
		switch stored[name].(type) {
		case string:
			data[name] = ""
		case []any:
			data[name] = []any{}
		}
	}
}

// dropRemoved leaves out the former fields that somebody removed from the
// class. A draft can still have them, but the core refuses unknown fields.
func (f *Forms) dropRemoved(ctx context.Context, access bundle.Access, data map[string]any) error {
	host, ok := f.host.(bundle.ObjectQueryHost)
	if !ok {
		return nil
	}
	classes, err := f.host.Classes(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(classes, func(c bundle.ClassInfo) bool { return c.Key == ClassKey })
	if i < 0 {
		return nil
	}
	class, err := host.ClassDetail(ctx, access, classes[i].ID)
	if err != nil || class == nil {
		return err
	}
	for _, name := range legacyFields {
		if findField(class, name) == nil {
			delete(data, name)
		}
	}
	return nil
}

// mailReferences reads the checked set of e-mail document ids from the
// relation. The form honours a chosen e-mail only when it is in this set, so
// an e-mail document the user may not view cannot be smuggled into the
// translations through the object editor or an import.
func mailReferences(relation any) map[int64]bool {
	list, _ := relation.([]any)
	ids := make([]int64, 0, len(list))
	for _, entry := range list {
		ids = append(ids, documentID(entry))
	}
	return documentSet(ids)
}

// needsMail reports that a form still carries only the plain number that
// versions up to v1.0.0-rc.2 stored. Nobody checked the view right on
// that document when the form was saved outside the builder, so it is
// ignored until the builder saves the form again as a checked relation.
func needsMail(data map[string]any) bool {
	return data[legacyMailField] == nil && number(data["mail"]) > 0
}
