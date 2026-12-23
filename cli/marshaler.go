package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/itchyny/go-yaml"
)

type marshaler interface {
	marshal(any, io.Writer) error
}

type rawMarshaler struct {
	m        marshaler
	checkNul bool
}

func (m *rawMarshaler) marshal(v any, w io.Writer) error {
	if s, ok := v.(string); ok {
		if m.checkNul && strings.ContainsRune(s, '\x00') {
			return fmt.Errorf("cannot output a string containing NUL character: %q", s)
		}
		_, err := w.Write([]byte(s))
		return err
	}
	return m.m.marshal(v, w)
}

func yamlFormatter(indent *int) *yamlMarshaler {
	return &yamlMarshaler{indent}
}

type yamlMarshaler struct {
	indent *int
}

func (m *yamlMarshaler) marshal(v any, w io.Writer) error {
	enc := yaml.NewEncoder(w)
	if i := m.indent; i != nil {
		enc.SetIndent(*i)
	} else {
		enc.SetIndent(2)
	}
	if err := enc.Encode(normalizeYAMLNumbers(v)); err != nil {
		return err
	}
	return enc.Close()
}

// normalizeYAMLNumbers converts *big.Int values to json.Number, because the
// YAML encoder marshals *big.Int as text and quotes it as a string. Arrays and
// objects are copied only when they contain large integers.
func normalizeYAMLNumbers(v any) any {
	v, _ = normalizeYAMLNumbersInternal(v)
	return v
}

func normalizeYAMLNumbersInternal(v any) (any, bool) {
	switch v := v.(type) {
	case *big.Int:
		return json.Number(v.String()), true
	case []any:
		var w []any
		for i, x := range v {
			if x, ok := normalizeYAMLNumbersInternal(x); ok {
				if w == nil {
					w = slices.Clone(v)
				}
				w[i] = x
			}
		}
		if w != nil {
			return w, true
		}
	case map[string]any:
		var w map[string]any
		for k, x := range v {
			if x, ok := normalizeYAMLNumbersInternal(x); ok {
				if w == nil {
					w = maps.Clone(v)
				}
				w[k] = x
			}
		}
		if w != nil {
			return w, true
		}
	}
	return v, false
}
