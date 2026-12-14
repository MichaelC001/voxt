package llm

// More schema builders, as Object and String: only the tests use them.

func Array(items *Schema) *Schema   { return &Schema{Type: "array", Items: items} }
func Number() *Schema               { return &Schema{Type: "number"} }
func Integer() *Schema              { return &Schema{Type: "integer"} }
func Boolean() *Schema              { return &Schema{Type: "boolean"} }
func Enum(values ...string) *Schema { return &Schema{Type: "string", Enum: values} }

// Range sets minimum and maximum and returns s.
func (s *Schema) Range(lo, hi float64) *Schema { s.Minimum, s.Maximum = &lo, &hi; return s }

// Count sets min/maxItems (max < 0: unbounded) and returns s.
func (s *Schema) Count(lo, hi int) *Schema {
	s.MinItems = &lo
	if hi >= 0 {
		s.MaxItems = &hi
	}
	return s
}
