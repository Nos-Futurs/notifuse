package notifuse_mjml

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestTextAlternatives(t *testing.T) {
	body := `<mjml><mj-body><mj-section><mj-column><mj-text>Hello {{ person }}. <a href="https://example.org/">Open</a></mj-text></mj-column></mj-section></mj-body></mjml>`
	req := CompileTemplateRequest{MessageID: "test", WorkspaceID: "test", MjmlSource: &body, TemplateData: MapOfAny{"person": "<strong>A & B</strong>"}}
	render := func() *CompileTemplateResponse {
		r, e := CompileTemplate(req)
		require.NoError(t, e)
		require.True(t, r.Success, "%v", r.Error)
		return r
	}
	auto := render()
	require.Equal(t, "auto", auto.TextSource)
	require.Contains(t, auto.Text, "Open (https://example.org/)")
	require.NotContains(t, *auto.HTML, "<strong>A & B</strong>")
	require.Contains(t, auto.Text, "<strong>A & B</strong>")
	custom := "Welcome {{ person }}\nhttps://example.org/"
	req.Text = &custom
	r := render()
	require.Equal(t, "custom", r.TextSource)
	require.Equal(t, "Welcome <strong>A & B</strong>\nhttps://example.org/", r.Text)
	custom = "{{ 2 | divided_by: 0 }}"
	r = render()
	require.Equal(t, auto.Text, r.Text)
	require.NotEmpty(t, r.TextError)
	custom = "{% if broken %}"
	require.Error(t, ValidateText(&custom))
	custom = strings.Repeat("é", 32768)
	require.NoError(t, ValidateText(&custom))
	custom += "!"
	require.Error(t, ValidateText(&custom))
	require.Error(t, req.Validate())
}
func TestLiquidOutputContexts(t *testing.T) {
	data := map[string]any{"value": "<b>Oak & pine</b>", "items": []string{"a", "b"}}
	for input, want := range map[string]string{
		"{{ value }}":          "&lt;b&gt;Oak &amp; pine&lt;/b&gt;",
		"{{ value | raw }}":    "<b>Oak & pine</b>",
		"{{ value | escape }}": "&lt;b&gt;Oak &amp; pine&lt;/b&gt;",
		"{{ items[-1] }}":      "b",
		"{{ missing }}":        "",
		"{% if items contains 'a' %}yes{% endif %}": "yes",
		"{{ 9007199254740993 | plus: 1 }}":          "9007199254740994",
	} {
		got, err := processLiquidContent(input, data, "test")
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	got, err := ProcessLiquidTemplate("{{ value }}", data, "subject")
	require.NoError(t, err)
	require.Equal(t, data["value"], got)
	for _, input := range []string{"{{ value | replace }}", "{{ 12 | divided_by: 0 }}", "{% if value >= 10 %}bad{% endif %}"} {
		_, err := processLiquidContent(input, data, "test")
		require.Error(t, err)
	}
	engine := NewSecureLiquidEngineWithOptions(time.Nanosecond, 4096)
	_, err = engine.Render("{{ value }}", data)
	require.Error(t, err)
}
