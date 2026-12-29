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
	out := delivery{Target: text("target"), Entries: flag("entries"), MailTo: text("mail_to"), Message: text("message"), Redirect: text("redirect"), Captcha: flag("captcha")}
	switch id := data["mail"].(type) {
	case float64:
		out.Mail = int64(id)
	case int64:
		out.Mail = id
	case json.Number:
		out.Mail, _ = id.Int64()
	}
	return out
}

func (d delivery) data() map[string]any {
	// Zero and empty texts overwrite, a missing value would keep the old one.
	return map[string]any{"target": d.Target, "entries": d.Entries, "mail": d.Mail, "mail_to": d.MailTo, "message": d.Message, "redirect": d.Redirect, "captcha": d.Captcha}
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
