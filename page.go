package forms

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

// Configure is trusted project code. It can enable CAPTCHA, bind data, set
// a destination and select a mail transport according to site and document.
type Configure func(siteKey string, document site.DocumentInfo, definition *form.Definition) error

// Page reads the same document property on GET and POST. A deployment
// registers this for one explicit site and template, never a global fallback.
func Page(siteKey, template, name, property string, configure Configure) (site.Registration, error) {
	if siteKey == "" || template == "" || property == "" || configure == nil {
		return site.Registration{}, errors.New("site, template, property and project configuration are required")
	}
	build := func(key string, info site.DocumentInfo) (*form.Definition, error) {
		if key != siteKey {
			return nil, errors.New("form site mismatch")
		}
		d, err := Definition(name, info.Property(property))
		if err != nil {
			return nil, err
		}
		if err := configure(key, info, d); err != nil {
			return nil, err
		}
		return d, nil
	}
	return site.Registration{SiteKey: siteKey, Template: template,
		Controller: func(ctx context.Context, r site.DocumentRequest) (map[string]any, error) {
			d, err := build(r.SiteKey, r.Document)
			if err != nil {
				return nil, err
			}
			c := site.NewContext(ctx, r)
			return c.Vars(), c.Form(d)
		},
		Form: func(ctx context.Context, r site.DocumentFormRequest) (site.FormResult, error) {
			d, err := build(r.SiteKey, r.Document)
			if err != nil {
				return site.FormResult{}, err
			}
			c := site.NewFormContext(ctx, r)
			err = c.Handle(d)
			return c.Result(), err
		}}, nil
}
