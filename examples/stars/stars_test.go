package stars

import (
	"net/url"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

func TestField(t *testing.T) {
	d := form.New("review").Custom("score", Field, form.Label("Rating"), form.Required())
	html := string(d.RenderField("score", form.RenderState{Prefill: map[string]any{"score": 4.0}}))
	if strings.Count(html, `type="radio"`) != 5 || strings.Count(html, " checked") != 1 || !strings.Contains(html, `value="4" name="score"`) {
		t.Fatal(html)
	}
	for value, valid := range map[string]bool{"1": true, "5": true, "0": false, "6": false, "x": false, "": false} {
		result := d.Validate(form.Input{Values: url.Values{"score": {value}}})
		if result.Valid() != valid {
			t.Errorf("%q: %v", value, result.Errors)
		}
	}
	if got := Field.Display(4.0, nil, form.Locale{}); got != "4/5" {
		t.Error(got)
	}
}
