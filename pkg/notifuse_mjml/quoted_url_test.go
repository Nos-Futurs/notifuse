package notifuse_mjml

import (
	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
	"regexp"
	"strings"
	"testing"
)

func TestEditorTypography(t *testing.T) {
	text, err := processLiquidContent(`“Don’t” {% if count &gt; 3 and name ≠ “test” %}ready{% endif %}`, map[string]any{"count": 4, "name": "prospect"}, "test")
	if err != nil || text != "“Don’t” ready" {
		t.Fatalf("%v %s", err, text)
	}
}
func TestQuotedDestination(t *testing.T) {
	src := `<mjml><mj-body><mj-section><mj-column><mj-button href="https://example.org/what&#X27;s-new?name=&quot;O'Brien&quot;&#038;id=2">Read</mj-button></mj-column></mj-section></mj-body></mjml>`
	resp, err := CompileTemplate(CompileTemplateRequest{MjmlSource: &src})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.True(t, resp.Success, "%v", resp.Error)
	if !strings.Contains(*resp.HTML, "what%27s-new?name=%22O%27Brien%22&id=2") {
		t.Fatalf("destination not preserved: %s", *resp.HTML)
	}
}

func TestVisualAttributeCharacters(t *testing.T) {
	tree, err := UnmarshalEmailBlock([]byte(`{"type":"mjml","children":[{"type":"mj-body","children":[{"type":"mj-section","children":[{"type":"mj-column","children":[{"type":"mj-image","attributes":{"src":"https://example.org/i.jpg","alt":"Test \"A\" < B","title":"A < B"}}]}]}]}]}`))
	require.NoError(t, err)
	result, err := CompileTemplate(CompileTemplateRequest{VisualEditorTree: tree})
	require.NoError(t, err)
	require.True(t, result.Success, "%v", result.Error)
	require.Contains(t, *result.HTML, "Test ")
	require.NotContains(t, *result.HTML, `alt="Test "A"`)
}

func TestTrackedPersonalizedDestination(t *testing.T) {
	src := `<mjml><mj-body><mj-section><mj-column><mj-button href="https://example.org/path?name={{ name }}&#038;id=2">Read</mj-button></mj-column></mj-section></mj-body></mjml>`
	resp, err := CompileTemplate(CompileTemplateRequest{MjmlSource: &src, TemplateData: MapOfAny{"name": "O'Brien"}, TrackingSettings: TrackingSettings{WorkspaceID: "sample", MessageID: "m1", Endpoint: "https://track.example.org", EnableTracking: true}})
	require.NoError(t, err)
	require.True(t, resp.Success, "%v", resp.Error)
	parts := regexp.MustCompile(`https://track\.example\.org/r/([^"]+)`).FindStringSubmatch(*resp.HTML)
	require.Len(t, parts, 2)
	target, err := crypto.DecryptTrackingToken(parts[1])
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(target, "https://example.org/path?name=O%27Brien&id=2"), target)
}

func TestSourceEntities(t *testing.T) {
	src := `<mjml><mj-body><mj-section><mj-column><mj-image src="https://example.org/i.jpg" alt="27&quot; monitor &lt; 30&quot;" /><mj-text><a title="Read &quot;it&quot;" href="https://example.org">Read</a></mj-text><mj-raw><span title="Raw &quot;title&quot;">Text</span></mj-raw></mj-column></mj-section></mj-body></mjml>`
	result, e := CompileTemplate(CompileTemplateRequest{MjmlSource: &src})
	require.NoError(t, e)
	require.True(t, result.Success, "%v", result.Error)
	doc, e := html.Parse(strings.NewReader(*result.HTML))
	require.NoError(t, e)
	values := map[string]string{}
	for node := range doc.Descendants() {
		for _, attr := range node.Attr {
			if attr.Key == "alt" || attr.Key == "title" {
				values[node.Data] = attr.Val
			}
		}
	}
	require.Equal(t, `27" monitor < 30"`, values["img"])
	require.Equal(t, `Read "it"`, values["a"])
	require.Equal(t, `Raw "title"`, values["span"])
}

func TestCustomFontWins(t *testing.T) {
	for _, name := range []string{"Lato", "Open Sans", "Roboto", "Ubuntu", "Montserrat"} {
		t.Run(name, func(t *testing.T) {
			src := `<mjml><mj-head><mj-font name="` + name + `" href="https://assets.example.org/brand.css" /></mj-head><mj-body><mj-section><mj-column><mj-text font-family="` + name + `">Brand</mj-text></mj-column></mj-section></mj-body></mjml>`
			result, e := CompileTemplate(CompileTemplateRequest{MjmlSource: &src})
			require.NoError(t, e)
			require.True(t, result.Success, "%v", result.Error)
			require.Contains(t, *result.HTML, "https://assets.example.org/brand.css")
			require.NotContains(t, *result.HTML, "fonts.googleapis.com/css?family="+strings.ReplaceAll(name, " ", "+"))
		})
	}
}
