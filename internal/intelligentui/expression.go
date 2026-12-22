package intelligentui

import (
	"errors"
	"math"
)

// Calculation expressions are a small pure numeric tree, never code or
// an interpreted programming language. A ref can read a slider only.
type Expression struct {
	Number *float64     `json:"number,omitempty"`
	Ref    string       `json:"ref,omitempty"`
	Op     string       `json:"op,omitempty"`
	Args   []Expression `json:"args,omitempty"`
}

func checkExpr(e Expression, fields map[string]Node, depth int, budget *int) error {
	*budget = *budget + 1
	if depth > 7 || *budget > 64 {
		return errors.New("calculation limit exceeded")
	}
	if e.Number != nil {
		if e.Ref != "" || e.Op != "" || len(e.Args) != 0 || !finite(*e.Number) || math.Abs(*e.Number) > 1e12 {
			return errors.New("invalid calculation number")
		}
		return nil
	}
	if e.Ref != "" {
		if e.Op != "" || len(e.Args) != 0 || fields[e.Ref].Type != "slider" {
			return errors.New("calculation ref must be a slider id")
		}
		return nil
	}
	arity := 2
	switch e.Op {
	case "add", "sub", "mul", "div", "min", "max", "pow", "percent", "round":
	case "abs":
		arity = 1
	default:
		return errors.New("unknown calculation op")
	}
	if len(e.Args) != arity {
		return errors.New("invalid calculation arity")
	}
	for _, a := range e.Args {
		if err := checkExpr(a, fields, depth+1, budget); err != nil {
			return err
		}
	}
	return nil
}
func Calculate(e Expression, read func(string) any) (float64, bool) {
	if e.Number != nil {
		return *e.Number, true
	}
	if e.Ref != "" {
		v, ok := read(e.Ref).(float64)
		return v, ok && finite(v)
	}
	if len(e.Args) < 1 || len(e.Args) > 2 {
		return 0, false
	}
	a, ok := Calculate(e.Args[0], read)
	if !ok {
		return 0, false
	}
	if e.Op == "abs" {
		return math.Abs(a), true
	}
	if len(e.Args) != 2 {
		return 0, false
	}
	b, ok := Calculate(e.Args[1], read)
	if !ok {
		return 0, false
	}
	var v float64
	switch e.Op {
	case "add":
		v = a + b
	case "sub":
		v = a - b
	case "mul":
		v = a * b
	case "div", "percent":
		if b == 0 {
			return 0, false
		}
		v = a / b
		if e.Op == "percent" {
			v *= 100
		}
	case "min":
		v = min(a, b)
	case "max":
		v = max(a, b)
	case "pow":
		if math.Abs(b) > 100 {
			return 0, false
		}
		v = math.Pow(a, b)
	case "round":
		if b < 0 || b > 6 || b != math.Trunc(b) {
			return 0, false
		}
		scale := math.Pow10(int(b))
		v = math.Round(a*scale) / scale
	default:
		return 0, false
	}
	return v, finite(v) && math.Abs(v) <= 1e15
}
