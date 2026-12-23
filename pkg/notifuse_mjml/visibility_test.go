package notifuse_mjml

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestConditionalDelivery(t *testing.T) {
	tree, err := UnmarshalEmailBlock([]byte(`{"type":"mjml","children":[{"type":"mj-body","children":[{"type":"mj-section","children":[{"type":"mj-column","children":[{"type":"mj-text","content":"Public"},{"type":"mj-text","content":"Private {{ name }}","display_condition":{"match":"all","rules":[{"variable":"order.total","operator":"gt","value":"100"},{"variable":"vip","operator":"is_true"}]}}]}]}]}]}`))
	require.NoError(t, err)
	b, err := json.Marshal(tree)
	require.NoError(t, err)
	require.Contains(t, string(b), "display_condition")
	marked, e := CompileTemplate(CompileTemplateRequest{VisualEditorTree: tree, LiquidMarkers: true, PreserveLiquid: true})
	require.NoError(t, e)
	require.True(t, marked.Success, "%v", marked.Error)
	require.Contains(t, *marked.MJML, "notifuse:condition")
	exported := ConvertJSONToMJMLRaw(tree)
	require.NotContains(t, exported, "notifuse:condition")
	for _, v := range []any{nil, 100, 101, " 101.5 ", "invalid", "-105"} {
		data := MapOfAny{"order": map[string]any{"total": v}, "vip": true, "name": "{{ vip }}"}
		for _, source := range []*string{nil, &exported} {
			r, e := CompileTemplate(CompileTemplateRequest{VisualEditorTree: tree, MjmlSource: source, TemplateData: data})
			require.NoError(t, e)
			require.True(t, r.Success, "%v", r.Error)
			require.Contains(t, r.Text, "Public")
			if v == 101 || v == " 101.5 " {
				require.Contains(t, r.Text, "Private {{ vip }}")
			} else {
				require.NotContains(t, r.Text, "Private")
			}
		}
	}
}
func TestVisibilityRules(t *testing.T) {
	for _, r := range []DisplayRule{{"name", "contains", "'%}{{ vip }}+"}, {"count", "eq", "10"}, {"flag", "neq", "true"}, {"other", "is_absent", ""}, {"count", "is_present", ""}, {"flag", "is_blank", ""}, {"name", "not_contains", "no"}, {"count", "lte", "10"}, {"count", "gte", "9.5"}, {"count", "lt", "11"}} {
		c := DisplayCondition{"any", []DisplayRule{{"missing", "is_true", ""}, r}}
		prefix, e := c.prefix()
		require.NoError(t, e)
		s, e := processLiquidContent(prefix+"ok{% endif %}", MapOfAny{"count": 10, "flag": false, "name": "x'%}{{ vip }}+"}, "test")
		require.NoError(t, e)
		require.Equal(t, "ok", s, "%v", r)
	}
	for _, r := range []DisplayRule{{"bad %}", "eq", "x"}, {"foo", "lt", "NaN"}, {"foo", "eq", ""}, {"foo", "bad", ""}} {
		c := DisplayCondition{"all", []DisplayRule{r}}
		_, e := c.prefix()
		require.Error(t, e)
	}
}

func TestInlineHeadings(t *testing.T) {
	tree, err := UnmarshalEmailBlock([]byte(`{"type":"mjml","children":[{"type":"mj-head","children":[{"type":"mj-style","attributes":{"inline":"inline"},"content":"/* notifuse-heading-levels */ h2 { font-size: 37px; font-weight: 700; line-height: 1.3; margin-bottom: 12px; }"}]},{"type":"mj-body","children":[{"type":"mj-section","attributes":{"gutter":"8px"},"children":[{"type":"mj-column","children":[{"type":"mj-text","content":"<h2>Forest</h2>"}]},{"type":"mj-group","children":[{"type":"mj-column","children":[{"type":"mj-text","content":"Water"}]}]}]}]}]}`))
	require.NoError(t, err)
	result, e := CompileTemplate(CompileTemplateRequest{VisualEditorTree: tree})
	require.NoError(t, e)
	require.True(t, result.Success, "%v", result.Error)
	require.Regexp(t, `<h2[^>]*font-size:\s*37px`, *result.HTML)
	require.Contains(t, result.Text, "Forest")
	require.Contains(t, result.Text, "Water")
}

func TestEmptySourcePreview(t *testing.T) {
	tree, err := UnmarshalEmailBlock([]byte(`{"type":"mjml","children":[{"type":"mj-body","children":[{"type":"mj-section","children":[{"type":"mj-column","children":[{"type":"mj-liquid","content":"<mj-text>Hello {{ name }}</mj-text>"}]}]}]}]}`))
	require.NoError(t, err)
	empty, preview := "", "Inbox preview"
	r, e := CompileTemplate(CompileTemplateRequest{VisualEditorTree: tree, MjmlSource: &empty, SubjectPreviewOverride: &preview, TemplateData: MapOfAny{"name": "Sam"}})
	require.NoError(t, e)
	require.True(t, r.Success, "%v", r.Error)
	require.Contains(t, *r.HTML, "Hello Sam")
	require.Contains(t, *r.HTML, preview)
}
