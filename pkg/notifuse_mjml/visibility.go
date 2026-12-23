package notifuse_mjml

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type DisplayCondition struct {
	Match string        `json:"match"`
	Rules []DisplayRule `json:"rules"`
}
type DisplayRule struct {
	Variable string `json:"variable"`
	Operator string `json:"operator"`
	Value    string `json:"value,omitempty"`
}

var pathSyntax = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*(\.[a-zA-Z_][a-zA-Z0-9_-]*|\[[0-9]+\])*$`)
var decimalSyntax = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

func (b *BaseBlock) visibility() *DisplayCondition {
	if b == nil {
		return nil
	}
	return b.DisplayCondition
}
func conditionOf(block EmailBlock) *DisplayCondition {
	if v, ok := block.(interface{ visibility() *DisplayCondition }); ok {
		return v.visibility()
	}
	return nil
}
func ValidateVisibility(b EmailBlock) error {
	if b == nil {
		return nil
	}
	if c := conditionOf(b); c != nil {
		switch b.GetType() {
		case "mj-section", "mj-wrapper", "mj-text", "mj-image", "mj-button", "mj-spacer", "mj-divider", "mj-social", "mj-social-element", "mj-table", "mj-navbar", "mj-navbar-link", "mj-hero", "mj-raw", "mj-accordion", "mj-accordion-element", "mj-carousel", "mj-carousel-image", "mj-liquid":
		default:
			return fmt.Errorf("display_condition is unavailable on %s", b.GetType())
		}
		if _, err := c.prefix(); err != nil {
			return fmt.Errorf("block %s display_condition: %w", b.GetID(), err)
		}
	}
	for _, child := range b.GetChildren() {
		if err := ValidateVisibility(child); err != nil {
			return err
		}
	}
	return nil
}

// Accumulate one character per match. The final if is evaluated before any
// children render, so nested conditions can reuse the same scratch variables.
func (c *DisplayCondition) prefix() (string, error) {
	if (c.Match != "any" && c.Match != "all") || len(c.Rules) == 0 || len(c.Rules) > 20 {
		return "", fmt.Errorf("expected all or any with one to twenty rules")
	}
	var out strings.Builder
	out.WriteString("{% capture __nf_hits %}")
	for i, r := range c.Rules {
		if len(r.Variable) > 200 || !pathSyntax.MatchString(r.Variable) || strings.HasPrefix(r.Variable, "__nf_") || utf8.RuneCountInString(r.Value) > 200 {
			return "", fmt.Errorf("invalid variable or value in rule %d", i+1)
		}
		expr, err := r.emit(&out)
		if err != nil {
			return "", fmt.Errorf("rule %d: %w", i+1, err)
		}
		out.WriteString(expr)
	}
	out.WriteString("{% endcapture %}{% if __nf_hits.size ")
	if c.Match == "any" {
		out.WriteString("> 0")
	} else {
		fmt.Fprintf(&out, "== %d", len(c.Rules))
	}
	out.WriteString(" %}")
	return out.String(), nil
}

func number(s string) string {
	if !decimalSyntax.MatchString(s) {
		return ""
	}
	if n, e := strconv.ParseInt(s, 10, 64); e == nil {
		return strconv.FormatInt(n, 10)
	}
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return ""
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func (r DisplayRule) emit(out *strings.Builder) (string, error) {
	v := r.Variable
	hit := func(test string) string { return "{% if " + test + " %}x{% endif %}" }
	switch r.Operator {
	case "is_true":
		return hit(v + " == true or " + v + " == 'true'"), nil
	case "is_blank":
		return hit(v + " == false or " + v + " == empty or " + v + " == blank"), nil
	case "is_present":
		return hit(v + " != blank and " + v + " != empty"), nil
	case "is_absent":
		return hit(v + " == blank or " + v + " == empty"), nil
	}
	if strings.TrimSpace(r.Value) == "" {
		return "", fmt.Errorf("comparison requires a value")
	}
	n := number(strings.TrimSpace(r.Value))
	switch r.Operator {
	case "eq", "neq", "contains", "not_contains":
		// Encoding keeps user-supplied quotes, tag delimiters and markup inert.
		out.WriteString("{% assign __nf_want = '" + url.QueryEscape(r.Value) + "' | url_decode %}")
		test := v + " contains __nf_want"
		if r.Operator == "eq" || r.Operator == "neq" {
			test = v + " == __nf_want"
			if n != "" {
				test += " or " + v + " == " + n
			}
			if r.Value == "true" || r.Value == "false" {
				test += " or " + v + " == " + r.Value
			}
		}
		if r.Operator == "neq" || r.Operator == "not_contains" {
			return "{% unless " + test + " %}x{% endunless %}", nil
		}
		return hit(test), nil
	case "gt", "gte", "lt", "lte":
		if n == "" {
			return "", fmt.Errorf("expected a finite number")
		}
		// Liquid coerces non-numbers to zero. Reject them before comparing.
		out.WriteString("{% assign __nf_s = " + v + " | append: '' | strip %}{% assign __nf_sign = __nf_s | slice: 0 %}{% if __nf_sign == '-' or __nf_sign == '+' %}{% assign __nf_s = __nf_s | slice: 1, 200 %}{% endif %}{% assign __nf_other = __nf_s")
		for i := 0; i <= 9; i++ {
			fmt.Fprintf(out, " | remove: '%d'", i)
		}
		out.WriteString(" %}{% if __nf_other == '' or __nf_other == '.' %}{% if __nf_s != '' and __nf_s != '.' %}{% assign __nf_num = __nf_s | plus: 0 %}{% if __nf_sign == '-' %}{% assign __nf_num = __nf_num | times: -1 %}{% endif %}")
		left, right := "__nf_num", n
		if strings.HasPrefix(r.Operator, "l") {
			left, right = right, left
		}
		op := " > "
		if strings.HasSuffix(r.Operator, "e") {
			op = " >= "
		}
		return hit(left+op+right) + "{% endif %}{% endif %}", nil
	}
	return "", fmt.Errorf("unknown comparison")
}
