package forms

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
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

	// mailField is a relation: the core checks on every save that the user
	// may view the document, also in the object editor and in imports.
	mailField = "mail_document"

	maxRecipients = 10
)

// delivery is what happens with a submission.
type delivery struct {
	// Target is a destination in project code.
	Target string `json:"target"`
	// Entries saves submissions as objects.
	Entries bool `json:"entries"`
	// Mail is the id of an e-mail document, MailTo a list of recipients.
	// Without recipients the mail goes to the address of the document.
	Mail   int64  `json:"mail"`
	MailTo string `json:"mail_to"`
	// Message or Redirect is what the visitor sees after sending.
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
	out := delivery{Target: text("target"), Entries: flag("entries"), MailTo: text("mail_to"), Message: text("message"), Redirect: text("redirect"), Captcha: flag("captcha")}
	if list, _ := data[mailField].([]any); len(list) > 0 {
		if reference, _ := list[0].(map[string]any); reference["type"] == "document" {
			out.Mail = number(reference["id"])
		}
	}
	return out
}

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

// needsMail tells whether a form still has only the number that versions up
// to v1.0.0-rc.1 stored. Nobody checked the rights on that document when the
// form was saved outside the builder, so it is not used.
func needsMail(data map[string]any) bool {
	return data[mailField] == nil && number(data["mail"]) > 0
}

func (d delivery) data() map[string]any {
	// Zero and empty texts overwrite, a missing value would keep the old one.
	mails := []any{}
	if d.Mail > 0 {
		mails = append(mails, map[string]any{"type": "document", "id": d.Mail})
	}
	return map[string]any{"target": d.Target, "entries": d.Entries, mailField: mails, "mail_to": d.MailTo, "message": d.Message, "redirect": d.Redirect, "captcha": d.Captcha}
}

// recipients reads plain addresses, separated by commas.
func (d delivery) recipients() ([]string, bool) {
	var out []string
	for _, address := range strings.Split(d.MailTo, ",") {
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

// deliver adds the chosen steps to the form.
func (f *Forms) deliver(d *form.Definition, chosen delivery, info Info) error {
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
		// A saved submission is not lost when the mail fails.
		message := form.Mail{DocumentID: chosen.Mail, To: to, Optional: chosen.Entries}
		for _, field := range d.Fields() {
			if field.Kind == form.KindEmail {
				message.ReplyToField = field.Name
				break
			}
		}
		d.Mail(message)
	}
	if chosen.Entries {
		// Before the mail: a failed mail must not lose the submission.
		d.Before(func(ctx context.Context, s *form.Submission) error { return f.saveEntry(ctx, d, s, info) })
	}
	return nil
}

// saveEntry stores a submission as an unpublished object. Visitors have no
// rights on objects and never see it.
func (f *Forms) saveEntry(ctx context.Context, d *form.Definition, s *form.Submission, info Info) error {
	access := f.host.SystemAccess("save form entry")
	parent, err := f.host.EnsureFolder(ctx, access, EntryFolder+"/"+info.Key)
	if err != nil {
		return fmt.Errorf("folder for form entries: %w", err)
	}
	values, err := json.Marshal(s.Values)
	if err != nil {
		return fmt.Errorf("form entry: %w", err)
	}
	_, err = f.host.CreateObject(ctx, access, bundle.NewObject{
		ParentID: &parent, ClassKey: EntryClassKey, Key: time.Now().UTC().Format("20060102-150405-") + strings.ToLower(rand.Text()[:8]),
		Data: map[string]any{"form": info.Title, "summary": summary(d, s), "values": string(values)},
	})
	if err != nil {
		return fmt.Errorf("save form entry: %w", err)
	}
	slog.InfoContext(ctx, "form entry saved", "form", info.ID)
	return nil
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
