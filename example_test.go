package forms_test

import (
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/site/form"
	forms "github.com/TonkaGo/TonkaGoForms"
	"github.com/TonkaGo/TonkaGoForms/examples/stars"
)

func Example() {
	builder, err := forms.New(
		forms.WithFieldTypes(stars.Field),
		forms.WithChecks(forms.Check{Name: "voucher", Label: "Voucher number", Run: func(value any) string {
			if text, _ := value.(string); !strings.HasPrefix(text, "TG-") {
				return "A voucher number starts with TG-."
			}
			return ""
		}}),
		forms.WithTargets(forms.Target{Name: "contact", Label: "Contact", Configure: func(d *form.Definition, info forms.Info) error {
			d.Mail(form.Mail{Document: "/emails/contact", To: []string{"office@example.com"}, ReplyToField: "email"}).
				Flash("Thank you for your message.")
			return nil
		}}),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	options := []tonkago.RunOption{
		tonkago.WithBundle(builder),
		tonkago.WithBrickController("form", builder.Brick("form")),
	}
	fmt.Println(len(options), "options for tonkago.Run")
	// Output: 2 options for tonkago.Run
}
