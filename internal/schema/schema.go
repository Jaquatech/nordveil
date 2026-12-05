// Package schema describes the fields of an API and validates incoming records.
package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Field is one declared field of an API.
type Field struct {
	Name       string `json:"name"`
	Type       string `json:"type"` // string, number, integer, boolean, datetime, decimal
	Required   bool   `json:"required"`
	Reportable bool   `json:"reportable"`
	Decimals   *int   `json:"decimals,omitempty"` // decimal only: 0 to 6, default 2
}

// defaultDecimals is the number of decimals of a decimal field that does not set one.
const defaultDecimals = 2

// maxDecimals is the largest number of decimals a decimal field may declare.
const maxDecimals = 6

var fieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// Check reports whether a field list is usable as an API schema. It also sets the default decimals of
// decimal fields in fields itself, so the caller stores the list it checked.
func Check(fields []Field) error {
	if len(fields) == 0 {
		return errors.New("at least one field is required")
	}
	seen := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		if !fieldName.MatchString(f.Name) {
			return fmt.Errorf("invalid field name %q", f.Name)
		}
		if seen[f.Name] {
			return fmt.Errorf("duplicate field %q", f.Name)
		}
		seen[f.Name] = true
		switch f.Type {
		case "decimal":
			if f.Decimals == nil {
				def := defaultDecimals
				f.Decimals = &def
			}
			if *f.Decimals < 0 || *f.Decimals > maxDecimals {
				return fmt.Errorf("field %q: decimals must be 0 to %d", f.Name, maxDecimals)
			}
		case "string", "number", "integer", "boolean", "datetime":
			if f.Decimals != nil {
				return fmt.Errorf("field %q: decimals only apply to type decimal", f.Name)
			}
		default:
			return fmt.Errorf("field %q: unknown type %q", f.Name, f.Type)
		}
	}
	return nil
}

// Validate checks the required fields of one record, decoded with json.Decoder.UseNumber.
// Other fields are not checked. An anonymization placeholder is accepted for any type.
// Error texts name fields, never values.
func Validate(fields []Field, record map[string]any, isPlaceholder func(string) bool) []string {
	var problems []string
	for _, f := range fields {
		if !f.Required {
			continue
		}
		v, ok := record[f.Name]
		if !ok || v == nil {
			problems = append(problems, fmt.Sprintf("%s: required", f.Name))
			continue
		}
		if s, isString := v.(string); isString && isPlaceholder(s) {
			continue
		}
		if !hasType(v, f.Type) {
			problems = append(problems, fmt.Sprintf("%s: expected %s", f.Name, f.Type))
		}
	}
	return problems
}

func hasType(v any, typ string) bool {
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "number", "decimal":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Float64()
		return err == nil
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	case "datetime":
		s, ok := v.(string)
		if !ok {
			return false
		}
		_, err := time.Parse(time.RFC3339, s)
		return err == nil
	}
	return false
}
