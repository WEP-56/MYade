package intelligentui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIntelligentUISpec(t *testing.T) {
	raw := []byte(`{"spec":{"title":"Compare","root":{"type":"column","children":[{"type":"slider","id":"x","label":"X","value":3,"min":0,"max":10},{"type":"metric","label":"Live","bind":"x"},{"type":"bar","labels":["A","B"],"series":[{"name":"ms","values":[-4,6]}]},{"type":"button","label":"Apply","action":"submit"}]}}}`)
	q, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := Validate(q.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if Initial(fields, nil)["x"] != float64(3) || Initial(fields, map[string]any{"x": float64(5)})["x"] != float64(5) || Initial(fields, map[string]any{"x": "bad"})["x"] != float64(3) {
		t.Fatal("state migration failed")
	}
	for _, raw := range []string{
		`{"spec":{"root":{"type":"html","text":"<script>alert(1)</script>"}}}`,
		`{"spec":{"root":{"type":"button","label":"run","action":"exec"}}}`,
		`{"spec":{"root":{"type":"text","text":"a","url":"https://invalid"}}}`,
		`{"spec":{"root":{"type":"text","bind":"missing"}}}`,
		`{"spec":{"root":{"type":"slider","label":"X","id":"a","min":3,"max":1}}}`,
		`{"spec":{"root":{"type":"table","headers":["x"],"rows":[["x","y"]]}}}`,
		`{"spec":{"root":{"type":"column","children":[{"type":"checkbox","id":"x","label":"1"},{"type":"checkbox","id":"x","label":"2"}]}}}`,
		`{"spec":{"root":{"type":"line","labels":["x"],"series":[{"name":"a","values":[2]}]}}}`,
		`{"spec":{"root":{"type":"text","text":"a","when":{"bind":"missing","equals":true}}}}`,
		`{"spec":{"root":{"type":"text","text":"` + strings.Repeat("a", MaxSpec) + `"}}}`,
	} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid: %.100s", raw)
		}
	}
	surface := Surface{ID: "ui-test", Revision: 1, Spec: q.Spec, State: Initial(fields, nil)}
	b, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	var restored Surface
	if json.Unmarshal(b, &restored) != nil || restored.State["x"] != float64(3) {
		t.Fatal("persistence")
	}
}

func TestIntelligentUICalculation(t *testing.T) {
	raw := []byte(`{"spec":{"root":{"type":"column","children":[{"type":"slider","id":"hours","label":"Hours","min":0,"max":100,"value":5},{"type":"metric","label":"Cost","calc":{"op":"mul","args":[{"ref":"hours"},{"number":30}]}}]}}}`)
	q, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	e := q.Spec.Root.Children[1].Calc
	for _, h := range []float64{5, 11.5} {
		v, ok := Calculate(*e, func(string) any { return h })
		if !ok || v != h*30 {
			t.Fatal(v)
		}
	}
	if _, err := Decode([]byte(strings.Replace(string(raw), `"ref":"hours"`, `"ref":"unknown"`, 1))); err == nil {
		t.Fatal("unknown calc reference")
	}
	zero := 0.0
	one := 1.0
	if _, ok := Calculate(Expression{Op: "div", Args: []Expression{{Number: &one}, {Number: &zero}}}, func(string) any { return nil }); ok {
		t.Fatal("division by zero")
	}
}
