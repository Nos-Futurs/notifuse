package notifuse_mjml

import (
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestLiquidContract(t *testing.T) {
	data := map[string]any{"name": "émile", "text": "abcdef", "unsafe": "<b>hi</b>", "list": []any{"vip_gold", "two"}, "order": map[string]any{"total": float64(100), "items": []any{map[string]any{"sku": "A"}}}, "post": map[string]any{"published_at": nil}, "when": time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)}
	for source, want := range map[string]string{
		`{{ '50%' | url_decode }}`:                               "50%",
		`{{ '"' | escape }}`:                                     "&quot;",
		`{{ list[-1] }}|{{ list['1'] }}|{{ order.items.0.sku }}`: "two||A",
		`a{% comment -%} hidden {% endcomment %} b`:              "a b",
		`{{ name | Capitalize }}|{{ list | join: missing }}|{{ text | truncate: 5, missing }}`: "émile|vip_goldtwo|abcde",
		`{{ post.published_at | date: "%b %d, %Y" }}|{{ when }}`:                               "|2026-11-15 10:00:00 UTC",
		`{% if order.total == 100 %}{{ name | capitalize }} {{ 0.1 | plus: 0.2 }}{% endif %}`:  "Émile 0.3",
		`{{ when | date: "%-d" }}`:                                "15",
		`{% if list contains 'vip' %}no{% else %}yes{% endif %}`:  "yes",
		`Before {{ name | upcase: 1,2 }} after`:                   "Before  after",
		`{{ order.size }}|{{ order["size"] }}`:                    "2|",
		`{{ unsafe }}|{% echo unsafe %}|{% cycle unsafe, name %}`: "&lt;b&gt;hi&lt;/b&gt;|&lt;b&gt;hi&lt;/b&gt;|&lt;b&gt;hi&lt;/b&gt;",
		`{{ unsafe | escape | strip }}|{{ unsafe | raw }}`:        "&lt;b&gt;hi&lt;/b&gt;|<b>hi</b>",
	} {
		t.Run(source, func(t *testing.T) {
			got, err := processLiquidContent(source, data, "contract")
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
	for _, source := range []string{"{{ name | replace }}", "{% snippet %}", "{% render name %}"} {
		_, err := processLiquidContent(source, data, "contract")
		require.Error(t, err, source)
	}
}
