// Package forms lets editors build native TonkaGo forms in Studio. Forms are
// saved as objects. The project decides in Go what happens with a submission.
package forms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

const (
	// ClassKey is the object class of saved forms.
	ClassKey = "form_definition"
	// Folder is where the builder creates them.
	Folder = "/forms"
)

// ErrUnavailable tells that a form does not exist or is not published.
var ErrUnavailable = errors.New("form is not available")

var errMailLost = errors.New("the e-mail document has to be chosen again in the form builder")

// Info identifies a saved form.
type Info struct {
	ID    int64
	Key   string
	Title string
}

// Target is what happens with a submission: mail, object, hook. Editors only
// choose one by its label, they cannot change recipients.
type Target struct {
	// Name is stored with the form, keep it stable.
	Name  string
	Label string
	// Configure adds delivery and protection to the form. It runs for each
	// request and when an editor saves. An error means that the fields do
	// not fit, for example when an e-mail field is missing.
	Configure func(definition *form.Definition, info Info) error
}

// Check is a validation rule in project code that editors can select.
type Check struct {
	// Name is stored with the field, keep it stable.
	Name  string
	Label string
	// Run gets the typed value and returns "" or a message for the visitor.
	Run func(value any) string
}

// Forms is the bundle with the field types, checks and targets of a project.
type Forms struct {
	host    bundle.Host
	types   map[string]form.FieldType
	checks  map[string]Check
	targets map[string]Target
	// The lists keep the order of registration for the builder.
	typeList   []choice
	checkList  []choice
	targetList []choice
}

type choice struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Choices bool   `json:"choices,omitempty"`
}

// Option adds something to the bundle.
type Option func(*Forms) error

// New prepares the bundle for tonkago.WithBundle.
func New(options ...Option) (*Forms, error) {
	f := &Forms{types: map[string]form.FieldType{}, checks: map[string]Check{}, targets: map[string]Target{}}
	for _, option := range options {
		if err := option(f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// Bundle is the builder without own types, checks and targets.
func Bundle() tonkago.Bundle {
	f, _ := New() // fails only with options
	return f
}

// WithFieldTypes offers own field types in the builder.
func WithFieldTypes(types ...form.FieldType) Option {
	return func(f *Forms) error {
		for _, t := range types {
			if err := t.Check(); err != nil {
				return err
			}
			if err := register(f.types, &f.typeList, choice{Name: t.Name, Label: t.Label, Choices: t.Choices}, t); err != nil {
				return err
			}
		}
		return nil
	}
}

// WithChecks offers validation rules from project code.
func WithChecks(checks ...Check) Option {
	return func(f *Forms) error {
		for _, c := range checks {
			if c.Run == nil {
				return fmt.Errorf("forms: check %q needs Run", c.Name)
			}
			if err := register(f.checks, &f.checkList, choice{Name: c.Name, Label: c.Label}, c); err != nil {
				return err
			}
		}
		return nil
	}
}

// WithTargets offers destinations. A form is published only with one.
func WithTargets(targets ...Target) Option {
	return func(f *Forms) error {
		for _, t := range targets {
			if t.Configure == nil {
				return fmt.Errorf("forms: target %q needs Configure", t.Name)
			}
			if err := register(f.targets, &f.targetList, choice{Name: t.Name, Label: t.Label}, t); err != nil {
				return err
			}
		}
		return nil
	}
}

func register[T any](entries map[string]T, list *[]choice, entry choice, value T) error {
	if _, taken := entries[entry.Name]; taken || !formName.MatchString(entry.Name) {
		return fmt.Errorf("forms: name %q is invalid or registered twice", entry.Name)
	}
	if entry.Label == "" {
		entry.Label = entry.Name
	}
	entries[entry.Name] = value
	*list = append(*list, entry)
	return nil
}

// BindHost receives the core host at startup.
func (f *Forms) BindHost(host bundle.Host) { f.host = host }

// content is what an object of the class stores.
type content struct {
	Title       string `json:"title"`
	SubmitLabel string `json:"submit_label"`
	Fields      string `json:"fields"`
	// Translations has the texts and the e-mail document by language.
	Translations map[string]formTexts `json:"translations,omitempty"`
	// SingleLanguage shows the form in every language without its
	// translations. They stay stored.
	SingleLanguage bool `json:"single_language,omitempty"`
	// mailAllow is the set of e-mail document ids the core checked the
	// view right for (the mail_document relation). It is derived from the
	// stored object, never persisted on its own; build honours a chosen
	// e-mail only when it is in this set.
	mailAllow map[int64]bool
	// confirmAllow is the same for the e-mails to the visitor.
	confirmAllow map[int64]bool
	// mailLost tells that the form should send an e-mail but its document
	// must not be used. A submission then fails instead of looking sent.
	mailLost bool
	delivery
}

func readContent(data map[string]any) content {
	text := func(name string) string { value, _ := data[name].(string); return value }
	out := content{Title: text("title"), SubmitLabel: text("submit_label"), Fields: text("fields"), delivery: readDelivery(data)}
	out.SingleLanguage, _ = data["single_language"].(bool)
	out.mailAllow, out.mailLost = mailReferences(data[mailField]), needsMail(data)
	out.confirmAllow = mailReferences(data[confirmField])
	if saved := text("translations"); saved != "" && json.Unmarshal([]byte(saved), &out.Translations) != nil {
		out.Translations = nil // changed by hand, the form still works
	}
	return out
}

func (c content) data() map[string]any {
	data := c.delivery.data()
	data["title"], data["submit_label"], data["fields"] = c.Title, c.SubmitLabel, c.Fields
	// The e-mail documents (default and per-language) are stored as one
	// checked relation, so the core verifies the view right on every save.
	mails, confirms := c.mails()
	data[mailField], data[confirmField] = mailDocuments(mails), mailDocuments(confirms)
	data["translations"], data["single_language"] = "", c.SingleLanguage
	if len(c.Translations) > 0 {
		saved, _ := json.Marshal(c.Translations) // only texts and numbers
		data["translations"] = string(saved)
	}
	return data
}

// Load returns the published form with its target, in the language of the page
// when ctx is the context of a controller. Use it for GET and POST:
//
//	d, err := builder.Load(c, id)
//	if err != nil { return err }
//	return c.Form(d) // or forms.Handle(c, d)
func (f *Forms) Load(ctx context.Context, id int64) (*form.Definition, error) {
	if f.host == nil {
		return nil, errors.New("forms: the bundle is not registered")
	}
	// Visitors have no rights on objects. Only a published form of this
	// class leaves here.
	object, err := f.host.GetObject(ctx, f.host.SystemAccess("show form"), id)
	if errors.Is(err, bundle.ErrNotFound) {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, fmt.Errorf("load form %d: %w", id, err)
	}
	if object == nil || object.ClassKey != ClassKey || !object.Published {
		return nil, ErrUnavailable
	}
	saved := readContent(object.Data)
	if saved.mailLost {
		slog.WarnContext(ctx, "form sends no e-mail: choose the e-mail document again in the form builder and publish", "form", id)
	}
	var languages []string
	if saved.translated() {
		languages = f.languages(ctx, pageLanguage(ctx))
	}
	return f.build(ctx, saved, Info{ID: object.ID, Key: object.Key, Title: saved.Title}, languages)
}

// build creates the form and applies its target.
func (f *Forms) build(ctx context.Context, saved content, info Info, languages []string) (d *form.Definition, err error) {
	saved = saved.in(languages)
	// Honour a chosen e-mail document only when the core checked the view
	// right for it (it is in the mail_document relation). This closes the
	// object-editor and import paths, where a plain number in the
	// translations JSON could otherwise name a document the user may not see.
	if saved.Mail > 0 && !saved.mailAllow[saved.Mail] {
		slog.WarnContext(ctx, "form e-mail document is not a checked reference, skipped", "form", info.ID, "mail", saved.Mail)
		saved.Mail, saved.mailLost = 0, true
	}
	if saved.Confirm > 0 && !saved.confirmAllow[saved.Confirm] {
		slog.WarnContext(ctx, "form confirmation is not a checked reference, not sent", "form", info.ID, "mail", saved.Confirm)
		saved.Confirm, saved.ConfirmField = 0, ""
	}
	if id, ok := pageID(saved.Redirect); ok {
		saved.Redirect = f.pageAddress(ctx, id)
	}
	d, err = f.definition(fmt.Sprintf("form-%d", info.ID), saved.Fields, languages)
	if err != nil {
		return nil, err
	}
	target, ok := f.targets[saved.Target]
	if !ok && (saved.Target != "" || !saved.delivers()) {
		return nil, &Problem{Text: "Choose what happens with a submission."}
	}
	// A definition panics when a target adds a field that the editor
	// already has. That must not take the page down.
	defer func() {
		if cause := recover(); cause != nil {
			d, err = nil, fmt.Errorf("forms: target %s: %v", target.Name, cause)
		}
	}()
	if ok {
		if err := target.Configure(d, info); err != nil {
			return nil, fmt.Errorf("forms: target %s: %w", target.Name, err)
		}
	}
	if saved.SubmitLabel != "" {
		d.SubmitLabel(saved.SubmitLabel)
	}
	if err := f.deliver(d, saved, info); err != nil {
		return nil, err
	}
	if saved.mailLost {
		// Runs after the entry is saved, like an e-mail that fails.
		d.Before(func(context.Context, *form.Submission) error { return errMailLost })
	}
	if err := d.Check(); err != nil {
		return nil, fmt.Errorf("forms: target %s: %w", target.Name, err)
	}
	return d, nil
}

// Brick is the controller of a brick that shows a saved form. setting is the
// element setting in which the editor chooses it. A form that cannot be shown
// leaves the page intact: visitors see nothing, the log names the cause and
// the template gets .Action.Unavailable for a hint in the editor.
func (f *Forms) Brick(setting string) site.BrickController {
	load := func(ctx context.Context, brick site.BrickInstance) (*form.Definition, error) {
		selected := site.BrickFormContext{Brick: brick}
		kind, id, ok := selected.SettingElement(setting)
		if !ok || kind != "object" {
			return nil, nil
		}
		d, err := f.Load(ctx, id)
		if err != nil {
			slog.WarnContext(ctx, "form not shown", "form", id, "error", err)
			return nil, nil
		}
		return d, nil
	}
	return site.BrickController{
		Action: func(c *site.BrickContext) (site.Vars, error) {
			d, err := load(c, site.BrickInstance{Type: c.Type, Data: c.Data})
			if err != nil || d == nil {
				return site.Vars{"Unavailable": true}, err
			}
			return site.Vars{"Unavailable": false}, c.Form(d)
		},
		Submit: func(c *site.BrickFormContext) error {
			d, err := load(c, c.Brick)
			if err != nil {
				return err
			}
			if d == nil {
				c.Fail(form.FormError, "The form is no longer available.")
				return nil
			}
			return Handle(c.FormContext, d)
		},
	}
}

// Handle processes a submission like c.Handle. When a step fails, for example
// the e-mail, the visitor gets the form back with the input and a message
// instead of an error page. The log has the error.
func Handle(c *site.FormContext, d *form.Definition, options ...site.FormOption) error {
	if err := c.Handle(d, options...); err != nil {
		if d == nil {
			return err
		}
		slog.ErrorContext(c, "form submission failed", "form", d.Name(), "document", c.DocumentID, "error", err)
		c.Fail(form.FormError, d.Translate("failed", c.Locale()))
	}
	return nil
}
