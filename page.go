package forms

import (
	"context"
	"errors"
	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

// Configure is trusted project code. It can enable CAPTCHA, bind data, set
// a destination and select a mail transport according to site and document.
type Configure func(siteKey string, document site.DocumentInfo, definition *form.Definition) error

// Page is Forms.Page with the built-in field types only.
func Page(siteKey, template, name, property string, configure Configure) (site.Registration, error) {
	return new(Forms).Page(siteKey, template, name, property, configure)
}

// Page reads the same document property on GET and POST. A deployment
// registers this for one explicit site and template, never a global fallback.
// An invalid field list leaves the page without the form and is logged.
func (f *Forms) Page(siteKey, template, name, property string, configure Configure) (site.Registration, error) {
	if siteKey == "" || template == "" || property == "" || configure == nil || !formName.MatchString(name) {
		return site.Registration{}, errors.New("site, template, form name, property and project configuration are required")
	}
	// build returns nil without an error when the editor has to act.
	build := func(ctx context.Context, key string, info site.DocumentInfo) (*form.Definition, error) {
		if key != siteKey {
			return nil, errors.New("form site mismatch")
		}
		d, err := f.definition(name, info.Property(property), f.languages(ctx, info.Language))
		var problem *Problem
		if errors.As(err, &problem) {
			slog.WarnContext(ctx, "form not shown", "form", name, "document", info.Path, "error", err)
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return d, configure(key, info, d)
	}
	return site.Registration{SiteKey: siteKey, Template: template,
		Controller: func(ctx context.Context, r site.DocumentRequest) (map[string]any, error) {
			d, err := build(ctx, r.SiteKey, r.Document)
			if err != nil {
				return nil, err
			}
			c := site.NewContext(ctx, r)
			if d == nil {
				return c.Vars(), nil
			}
			return c.Vars(), c.Form(d)
		},
		Form: func(ctx context.Context, r site.DocumentFormRequest) (site.FormResult, error) {
			d, err := build(ctx, r.SiteKey, r.Document)
			if err != nil {
				return site.FormResult{}, err
			}
			c := site.NewFormContext(ctx, r)
			if d == nil {
				c.Fail(form.FormError, "The form is no longer available.")
				return c.Result(), nil
			}
			err = c.Handle(d)
			return c.Result(), err
		}}, nil
}
