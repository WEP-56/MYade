package intelligentui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The protocol carries only data. Every component is compiled into MYade;
// there are no executable expressions, network references or native commands.
const Instructions = "MYade can show native interactive answers. Use render_ui directly for comparisons, charts, diagrams of information, and small interactive forms when helpful; ordinary chat stays text. Compose only the registered components. Common controls are described in the tool schema. Use get_ui_catalog only for advanced syntax. Never repeat the UI specification in your reply."

const MaxSpec = 48 << 10
const MaxNodes = 96
const MaxDepth = 9
const MaxFields = 24

type Series struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}
type Condition struct {
	Bind   string `json:"bind"`
	Equals any    `json:"equals"`
}
type Node struct {
	Type     string      `json:"type"`
	ID       string      `json:"id,omitempty"`
	Title    string      `json:"title,omitempty"`
	Text     string      `json:"text,omitempty"`
	Label    string      `json:"label,omitempty"`
	Tone     string      `json:"tone,omitempty"`
	Calc     *Expression `json:"calc,omitempty"`
	Bind     string      `json:"bind,omitempty"`
	Value    any         `json:"value,omitempty"`
	Min      float64     `json:"min,omitempty"`
	Max      float64     `json:"max,omitempty"`
	Options  []string    `json:"options,omitempty"`
	Children []Node      `json:"children,omitempty"`
	Headers  []string    `json:"headers,omitempty"`
	Rows     [][]string  `json:"rows,omitempty"`
	Labels   []string    `json:"labels,omitempty"`
	Series   []Series    `json:"series,omitempty"`
	Action   string      `json:"action,omitempty"`
	When     *Condition  `json:"when,omitempty"`
}
type Spec struct {
	Title string `json:"title,omitempty"`
	Root  Node   `json:"root"`
}
type Request struct {
	UpdateID string `json:"update_id,omitempty"`
	Spec     Spec   `json:"spec"`
}
type Surface struct {
	ID       string         `json:"id"`
	Revision int            `json:"revision"`
	Spec     Spec           `json:"spec"`
	State    map[string]any `json:"state,omitempty"`
}

var fieldID = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,39}$")

func Decode(raw []byte) (Request, error) {
	var q Request
	if len(raw) == 0 || len(raw) > MaxSpec || !utf8.Valid(raw) {
		return q, errors.New("UI spec too large or invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
		return q, errors.New("invalid UI JSON or unknown property")
	}
	if q.UpdateID != "" && (len(q.UpdateID) > 64 || !fieldID.MatchString(q.UpdateID)) {
		return q, errors.New("invalid update_id")
	}
	_, err := Validate(q.Spec)
	return q, err
}

// Validate is also used on persisted surfaces before mounting them.
func Validate(spec Spec) (map[string]Node, error) {
	if !validText(spec.Title, 100) {
		return nil, errors.New("invalid UI title")
	}
	fields := map[string]Node{}
	count, marks := 0, 0
	var check func(Node, int) error
	check = func(n Node, depth int) error {
		count++
		if count > MaxNodes || depth > MaxDepth {
			return errors.New("UI tree exceeds node/depth limit")
		}
		if !validText(n.Title, 120) || !validText(n.Text, 2000) || !validText(n.Label, 120) {
			return errors.New("invalid or overlong node text")
		}
		if n.Tone != "" && n.Tone != "neutral" && n.Tone != "accent" && n.Tone != "success" && n.Tone != "warning" && n.Tone != "danger" {
			return errors.New("unknown tone")
		}
		switch n.Type {
		case "column", "row", "card":
			if len(n.Children) == 0 || len(n.Children) > 16 || (n.Type == "row" && len(n.Children) > 3) {
				return errors.New("layout must have 1-16 children (row 1-3)")
			}
		case "text", "heading", "metric", "badge", "divider":
		case "table":
			marks += len(n.Headers) * (1 + len(n.Rows))
			if marks > 768 {
				return errors.New("UI data budget exceeded")
			}
			if len(n.Headers) < 1 || len(n.Headers) > 6 || len(n.Rows) > 30 || !stringsOK(n.Headers, 80) {
				return errors.New("invalid table dimensions")
			}
			for _, r := range n.Rows {
				if len(r) != len(n.Headers) || !stringsOK(r, 200) {
					return errors.New("invalid table row")
				}
			}
		case "bar", "line":
			marks += len(n.Labels) * len(n.Series)
			if marks > 768 {
				return errors.New("UI data budget exceeded")
			}
			if len(n.Labels) < 1 || len(n.Labels) > 24 || !stringsOK(n.Labels, 40) || len(n.Series) < 1 || len(n.Series) > 4 {
				return errors.New("invalid chart dimensions")
			}
			if n.Type == "line" && len(n.Labels) < 2 {
				return errors.New("line needs 2+ points")
			}
			for _, series := range n.Series {
				if !validText(series.Name, 60) || len(series.Values) != len(n.Labels) {
					return errors.New("invalid chart series")
				}
				for _, v := range series.Values {
					if !finite(v) || math.Abs(v) > 1e12 {
						return errors.New("chart values out of range")
					}
				}
			}
		case "input", "checkbox", "slider", "select":
			if !fieldID.MatchString(n.ID) || n.Label == "" || len(fields) >= MaxFields {
				return errors.New("input needs unique short id and label")
			}
			if _, duplicate := fields[n.ID]; duplicate {
				return errors.New("duplicate input id")
			}
			if n.Type == "slider" && (!finite(n.Min) || !finite(n.Max) || n.Min >= n.Max || math.Abs(n.Min) > 1e9 || math.Abs(n.Max) > 1e9) {
				return errors.New("invalid slider min/max")
			}
			if n.Type == "select" {
				if len(n.Options) < 1 || len(n.Options) > 16 || !stringsOK(n.Options, 100) {
					return errors.New("invalid select options")
				}
				set := map[string]bool{}
				for _, o := range n.Options {
					if o == "" || set[o] {
						return errors.New("duplicate or empty option")
					}
					set[o] = true
				}
			}
			if n.Value != nil && !Accepts(n, n.Value) {
				return errors.New("invalid default value for " + n.ID)
			}
			fields[n.ID] = n
		case "button":
			if n.Label == "" || (n.Action != "submit" && n.Action != "reset") {
				return errors.New("button action must be submit or reset")
			}
		default:
			return errors.New("unsupported component: choose from catalog")
		}
		if n.Type != "column" && n.Type != "row" && n.Type != "card" && len(n.Children) > 0 {
			return errors.New("leaf cannot contain children")
		}
		for _, child := range n.Children {
			if err := check(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check(spec.Root, 1); err != nil {
		return nil, err
	}
	exprBudget := 0
	var refs func(Node) error
	refs = func(n Node) error {
		if n.Calc != nil {
			if (n.Type != "metric" && n.Type != "text") || n.Bind != "" {
				return errors.New("calc is only for text/metric without bind")
			}
			if err := checkExpr(*n.Calc, fields, 1, &exprBudget); err != nil {
				return err
			}
		}
		if n.Bind != "" {
			if n.Type != "text" && n.Type != "metric" {
				return errors.New("only text/metric can bind to fields")
			}
			if _, ok := fields[n.Bind]; !ok {
				return errors.New("unknown binding")
			}
		}
		if n.When != nil {
			field, ok := fields[n.When.Bind]
			if !ok || !Accepts(field, n.When.Equals) {
				return errors.New("invalid when binding")
			}
		}
		for _, child := range n.Children {
			if err := refs(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := refs(spec.Root); err != nil {
		return nil, err
	}
	return fields, nil
}
func validText(v string, limit int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= limit && !strings.ContainsRune(v, 0)
}
func stringsOK(ss []string, limit int) bool {
	for _, v := range ss {
		if !validText(v, limit) {
			return false
		}
	}
	return true
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func Accepts(n Node, v any) bool {
	switch n.Type {
	case "input":
		s, ok := v.(string)
		return ok && validText(s, 512)
	case "checkbox":
		_, ok := v.(bool)
		return ok
	case "slider":
		x, ok := v.(float64)
		return ok && finite(x) && x >= n.Min && x <= n.Max
	case "select":
		s, ok := v.(string)
		if ok {
			for _, o := range n.Options {
				if o == s {
					return true
				}
			}
		}
	}
	return false
}
func Initial(fields map[string]Node, prior map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for id, n := range fields {
		v := n.Value
		if old, ok := prior[id]; ok && Accepts(n, old) {
			v = old
		}
		if v == nil {
			switch n.Type {
			case "input":
				v = ""
			case "checkbox":
				v = false
			case "slider":
				v = n.Min
			case "select":
				v = n.Options[0]
			}
		}
		out[id] = v
	}
	return out
}
func Display(v any) string {
	switch v := v.(type) {
	case float64:
		return fmt.Sprintf("%.6g", v)
	case bool:
		if v {
			return "✓"
		}
		return "○"
	case string:
		return v
	default:
		return ""
	}
}

// Catalog is deliberately compact and separated from the default prompt.
const Basic = "Compose a root node using type: column/card/row (children array; row max 3), heading/text (text), metric (label,text or bind), badge (text,tone), divider, table (headers,rows), bar/line (labels,series:[{name,values}]), input/checkbox/slider/select (id,label,value; slider min,max; select options), button (label,action: submit/reset). Example {\"spec\":{\"title\":\"Results\",\"root\":{\"type\":\"metric\",\"label\":\"Passed\",\"text\":\"12\"}}}. For updates pass update_id from the current turn. No code, URLs or commands."
const Advanced = "Catalog v1: " + Basic + "; For conditional display use when:{bind:'fieldId',equals:true} on a node. text/metric bind:'fieldId' displays the live local field; text is a prefix. Controls stay local until the user chooses a submit button, which stages visible field values in their composer for review. reset restores defaults. tone neutral/accent/success/warning/danger. Fields 24, nodes 96, depth 9, payload 48 KiB, charts <=24 points/series and <=4 series, tables <=6 columns/30 rows. Use calc on text/metric for bounded numeric arithmetic, e.g. calc:{op:'mul',args:[{ref:'hours'},{number:30}]}; ops add/sub/mul/div/min/max/pow/percent/round(number,decimals)/abs. Refs read slider values only. No executable code, Markdown interpretation, or arbitrary expressions. Updates replace an existing same-turn surface and preserve valid local inputs."
