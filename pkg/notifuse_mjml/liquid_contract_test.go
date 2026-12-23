package notifuse_mjml

import "testing"

func TestEmailLiquidContract(t *testing.T) {
	engine := NewSecureLiquidEngine()
	values := map[string]any{"first name": "April", "balance": "12", "denominator": 0}
	for _, example := range []string{"{% if balance >= 10 %}ok{% endif %}", "{{ 1 | divided_by: denominator }}", "{{ balance | replace }}", "{% for line in (1..4) limit: 'bogus' %}x{% endfor %}"} {
		if out, err := engine.Render(example, values); err == nil {
			t.Errorf("%q must fail before delivery, got %q", example, out)
		}
	}
	for example, want := range map[string]string{
		"{{ self['first name'] }}": "April", "{{ missing }}": "", "{{ 'one   two' | squish }}": "one two", "{{ 'April' | first }}{{ 'April' | last }}": "Al",
	} {
		if out, err := engine.Render(example, values); err != nil || out != want {
			t.Errorf("%q got %q, %v", example, out, err)
		}
	}
}
