package forms

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const (
	// EntryClassKey is the object class of saved submissions.
	EntryClassKey = "form_entry"
	// EntryFolder holds one folder of submissions for each form.
	EntryFolder = "/form-entries"

	// mailField stores the e-mail documents as a relation, so the core
	// checks on every save (also in the object editor and in imports)
	// that the user may view each of them. It holds the default e-mail
	// document and every per-language one; the form honours a chosen
	// e-mail only when it is in this checked set.
	mailField = "mail_document"
	// confirmField does the same for the e-mails to the visitor.
	confirmField = "confirm_document"

	maxRecipients = 10
)

// delivery is what happens with a submission.
type delivery struct {
	// Target is a destination in project code.
	Target string `json:"target"`
	// Entries saves submissions as objects.
	Entries bool `json:"entries"`
	// EntryClass is the object class for them, "" is EntryClassKey.
	EntryClass string `json:"entry_class"`
	// EntryFolder is the path of the object folder for them, "" is a folder
	// with the key of the form in EntryFolder.
	EntryFolder string `json:"entry_folder"`
	// Mail is the id of an e-mail document, MailTo a list of recipients.
	// Without recipients the mail goes to the address of the document.
	Mail   int64  `json:"mail"`
	MailTo string `json:"mail_to"`
	// ReplyField is the e-mail field that gets the answers to this mail, ""
	// is the first one.
	ReplyField string `json:"reply_field"`
	// ConfirmField is the e-mail field whose address gets the e-mail document
	// Confirm. Without it the visitor receives nothing.
	ConfirmField string `json:"confirm_field"`
	Confirm      int64  `json:"confirm"`
	// Message or Redirect is what the visitor sees after sending. Redirect
	// is the ID of a page or a path.
	Message  string `json:"message"`
	Redirect string `json:"redirect"`
	// Captcha asks for the CAPTCHA of the website.
	Captcha bool `json:"captcha"`
}

// delivers tells whether a submission ends up somewhere without a target.
func (d delivery) delivers() bool { return d.Entries || d.Mail > 0 }

func readDelivery(data map[string]any) delivery {
	text := func(name string) string { value, _ := data[name].(string); return value }
	flag := func(name string) bool { value, _ := data[name].(bool); return value }
	out := delivery{Target: text("target"), Entries: flag("entries"), EntryClass: text("entry_class"), EntryFolder: text("entry_folder"), MailTo: text("mail_to"), Message: text("message"), Redirect: text("redirect"), Captcha: flag("captcha"), ReplyField: text("reply_field"), ConfirmField: text("confirm_field")}
	out.Mail, out.Confirm = firstDocument(data[mailField]), firstDocument(data[confirmField])
	return out
}

// firstDocument is the default e-mail document of a checked relation.
func firstDocument(relation any) int64 {
	if list, _ := relation.([]any); len(list) > 0 {
		if reference, _ := list[0].(map[string]any); reference["type"] == "document" {
			return number(reference["id"])
		}
	}
	return 0
}

// number reads a document id stored as a JSON number or int.
func number(value any) int64 {
	switch id := value.(type) {
	case float64:
		return int64(id)
	case int64:
		return id
	case json.Number:
		out, _ := id.Int64()
		return out
	}
	return 0
}

// mailReferences reads the checked set of e-mail document ids from the
// relation. The form honours a chosen e-mail only when it is in
// this set, so an e-mail document the user may not view cannot be
// smuggled in through the object editor or an import.
func mailReferences(relation any) map[int64]bool {
	allowed := map[int64]bool{}
	if list, _ := relation.([]any); len(list) > 0 {
		for _, entry := range list {
			if reference, _ := entry.(map[string]any); reference["type"] == "document" {
				if id := number(reference["id"]); id > 0 {
					allowed[id] = true
				}
			}
		}
	}
	return allowed
}

// needsMail reports that a form still carries only the plain number that
// versions up to v1.0.0-rc.2 stored. Nobody checked the view right on
// that document when the form was saved outside the builder, so it is
// ignored until the builder saves the form again as a checked relation.
func needsMail(data map[string]any) bool {
	return data[mailField] == nil && number(data["mail"]) > 0
}

// mailDocuments returns the relation entries for these e-mail documents
// without duplicates. The default document comes first.
func mailDocuments(ids []int64) []any {
	refs := []any{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			refs = append(refs, map[string]any{"type": "document", "id": id})
		}
	}
	return refs
}

// data writes the delivery fields other than the e-mail documents, which
// content.data stores as the checked mail_document relation. Zero and
// empty texts overwrite; a missing value would keep the old one.
func (d delivery) data() map[string]any {
	return map[string]any{"target": d.Target, "entries": d.Entries, "entry_class": d.EntryClass, "entry_folder": d.EntryFolder, "mail_to": d.MailTo, "message": d.Message, "redirect": d.Redirect, "captcha": d.Captcha, "reply_field": d.ReplyField, "confirm_field": d.ConfirmField}
}

// recipients reads plain addresses, separated by commas.
func (d delivery) recipients() ([]string, bool) {
	var out []string
	for address := range strings.SplitSeq(d.MailTo, ",") {
		address = strings.TrimSpace(address)
		if address == "" {
			continue
		}
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address != address || strings.ContainsAny(address, "\r\n") {
			return nil, false
		}
		out = append(out, address)
	}
	return out, len(out) <= maxRecipients
}

// pageID reads a page after sending that is stored as a document ID.
func pageID(redirect string) (int64, bool) {
	id, err := strconv.ParseInt(redirect, 10, 64)
	return id, err == nil && id > 0
}

// pageAddress is the current address of a page. Without a published page the
// visitor stays on the form and sees the message.
func (f *Forms) pageAddress(ctx context.Context, id int64) string {
	host, ok := f.host.(bundle.DocumentURLHost)
	if !ok {
		return ""
	}
	access := f.host.SystemAccess("page after sending")
	page, err := f.host.GetDocument(ctx, access, id)
	if err == nil && page != nil && page.Published {
		var address string
		if address, err = host.DocumentURL(ctx, access, id, false); err == nil && address != "" {
			return address
		}
	}
	slog.WarnContext(ctx, "page after sending not available", "document", id, "error", err)
	return ""
}

// deliver adds the chosen steps to the form.
func (f *Forms) deliver(d *form.Definition, saved content, info Info) error {
	chosen := saved.delivery
	if chosen.Message != "" {
		d.Flash(chosen.Message)
	}
	if chosen.Redirect != "" {
		if !strings.HasPrefix(chosen.Redirect, "/") || strings.HasPrefix(chosen.Redirect, "//") || strings.ContainsAny(chosen.Redirect, "\\\r\n") {
			return &Problem{Text: "The page after sending starts with a slash, for example /en/thanks."}
		}
		d.Redirect(chosen.Redirect)
	}
	if chosen.Captcha {
		d.Captcha()
	}
	if chosen.Mail > 0 {
		to, ok := chosen.recipients()
		if !ok {
			return &Problem{Text: "Enter at most 10 valid e-mail addresses, separated by commas."}
		}
		// Not optional, even when the submission is saved: nobody may
		// notice it there, so the visitor must not read a success message.
		message := form.Mail{DocumentID: chosen.Mail, To: to, ReplyToField: chosen.ReplyField}
		if message.ReplyToField == "" {
			for _, field := range d.Fields() {
				if field.Kind == form.KindEmail {
					message.ReplyToField = field.Name
					break
				}
			}
		} else if !isEmailField(d, message.ReplyToField) {
			return &Problem{Text: "The field for replies is not an e-mail field of this form."}
		}
		d.Mail(message)
	}
	if chosen.ConfirmField != "" {
		if !isEmailField(d, chosen.ConfirmField) {
			return &Problem{Text: "Choose the e-mail field for the confirmation."}
		}
		if chosen.Confirm <= 0 {
			return &Problem{Text: "Choose an e-mail document for the confirmation."}
		}
		// Optional: the submission has arrived already. An error would make
		// the visitor send it again. The e-mail log shows the failure.
		d.Mail(form.Mail{DocumentID: chosen.Confirm, ToField: chosen.ConfirmField, Optional: true})
	}
	if chosen.Entries {
		folder, ok := cleanFolder(chosen.EntryFolder)
		if !ok {
			return &Problem{Text: "The folder starts with a slash, for example /requests/contact."}
		}
		if folder == "" {
			folder = EntryFolder + "/" + info.Key
		}
		targets := objectFields(saved.Fields)
		// Before the mail: a failed mail must not lose the submission.
		d.Before(func(ctx context.Context, s *form.Submission) error {
			return f.saveEntry(ctx, d, s, info, folder, chosen.EntryClass, targets)
		})
	}
	return nil
}

func isEmailField(d *form.Definition, name string) bool {
	field, ok := d.Field(name)
	return ok && field.Kind == form.KindEmail
}

// saveEntry stores a submission as an unpublished object, in the class of the
// project when the form has one. Visitors have no rights on objects and never
// see it.
func (f *Forms) saveEntry(ctx context.Context, d *form.Definition, s *form.Submission, info Info, folder, class string, targets map[string]string) error {
	access := f.host.SystemAccess("save form entry")
	parent, err := f.host.EnsureFolder(ctx, access, folder)
	if err != nil {
		return fmt.Errorf("folder for form entries: %w", err)
	}
	var data map[string]any
	if class != "" {
		if data, err = f.objectData(ctx, access, s, class, targets); err != nil {
			// The server log hides error texts, so the message tells what to do.
			slog.ErrorContext(ctx, "form entry not saved: the object class or one of its fields is missing, open the form in the form builder", "form", info.ID, "error", err)
		}
	} else {
		class = EntryClassKey
		data, err = entryData(d, s, info)
	}
	if err != nil {
		return fmt.Errorf("form entry: %w", err)
	}
	_, err = f.host.CreateObject(ctx, access, bundle.NewObject{
		ParentID: &parent, ClassKey: class, Key: time.Now().UTC().Format("20060102-150405-") + strings.ToLower(rand.Text()[:8]),
		Data: data,
	})
	if err != nil {
		return fmt.Errorf("save form entry: %w", err)
	}
	slog.InfoContext(ctx, "form entry saved", "form", info.ID)
	return nil
}

// entryData is a submission in the class of this bundle.
func entryData(d *form.Definition, s *form.Submission, info Info) (map[string]any, error) {
	values, err := json.Marshal(s.Values)
	return map[string]any{"form": info.Title, "summary": summary(d, s), "values": string(values)}, err
}

// summary lists label and value in the order of the form.
func summary(d *form.Definition, s *form.Submission) string {
	var b strings.Builder
	for _, field := range d.Fields() {
		value, sent := s.Values[field.Name]
		if !sent || field.Kind == form.KindFile {
			continue
		}
		text := fmt.Sprint(value)
		switch typed := value.(type) {
		case nil:
			text = ""
		case bool:
			text = map[bool]string{true: "✓", false: "–"}[typed]
		case []string:
			text = strings.Join(typed, ", ")
		}
		if i := slices.IndexFunc(field.Choices, func(c form.Choice) bool { return c.Value == text }); i >= 0 {
			text = s.Locale.T(field.Choices[i].Label)
		}
		fmt.Fprintf(&b, "%s: %s\n", s.Locale.T(field.Label), text)
	}
	return strings.TrimSpace(b.String())
}
