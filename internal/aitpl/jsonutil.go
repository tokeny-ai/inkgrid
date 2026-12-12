package aitpl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"github.com/tokeny-ai/inkgrid/pkg/schema"
)

// decodeJSON decodes with json.Number so integers in sample data and parameters survive round trips.
func decodeJSON(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(v)
}

// decodeStrict decodes model input into v rejecting unknown fields at any depth. Errors name the
// object's valid fields (and a hint for common confusions) so a model can fix the call in one go.
func decodeStrict(b []byte, v any) error {
	var generic any
	if err := decodeJSON(b, &generic); err != nil {
		return err
	}
	if err := checkKeys(generic, reflect.TypeOf(v).Elem(), ""); err != nil {
		return err
	}
	return decodeTyped(b, v)
}

// decodeTyped decodes into v, explaining values of the wrong type.
func decodeTyped(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var ute *json.UnmarshalTypeError
		if errors.As(err, &ute) {
			return typeError(reflect.TypeOf(v).Elem(), ute)
		}
		return err
	}
	return nil
}

func cloneTemplate(t *schema.Template) *schema.Template {
	b, err := json.Marshal(t)
	if err != nil {
		panic(fmt.Sprintf("aitpl: template is not JSON-serializable: %v", err))
	}
	var out schema.Template
	if err := decodeJSON(b, &out); err != nil {
		panic(fmt.Sprintf("aitpl: template round trip failed: %v", err))
	}
	return &out
}

// toMap converts a value to its generic JSON object form.
func toMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("aitpl: marshal %T: %v", v, err))
	}
	m := map[string]any{}
	if err := decodeJSON(b, &m); err != nil {
		panic(fmt.Sprintf("aitpl: decode %T: %v", v, err))
	}
	return m
}

// mergePatch applies an RFC 7396 JSON merge patch: objects merge recursively, null deletes, any
// other value replaces.
func mergePatch(target any, patch any) any {
	pm, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	tm, ok := target.(map[string]any)
	if !ok {
		tm = map[string]any{}
	}
	for k, v := range pm {
		if v == nil {
			delete(tm, k)
			continue
		}
		tm[k] = mergePatch(tm[k], v)
	}
	return tm
}

// mergeInto returns cur with the merge patch applied, decoded strictly into T. Only the patch is
// checked for unknown keys: cur may hold fields an op sets itself (a cell's row/col).
func mergeInto[T any](cur T, patch map[string]any) (T, error) {
	var zero T
	if err := checkKeys(patch, reflect.TypeFor[T](), ""); err != nil {
		return zero, err
	}
	b, err := json.Marshal(mergePatch(toMap(cur), patch))
	if err != nil {
		return zero, err
	}
	var out T
	if err := decodeTyped(b, &out); err != nil {
		return zero, err
	}
	return out, nil
}

// orderedObject is a JSON object that keeps insertion order (map keys would be sorted, which
// puts column "AA" before "B").
type orderedObject struct {
	keys []string
	vals map[string]any
}

func newObject() *orderedObject { return &orderedObject{vals: map[string]any{}} }

func (o *orderedObject) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// MarshalJSON writes the members in insertion order. HTML characters are not escaped here, so a
// caller encoding with SetEscapeHTML(false) gets "C3 > 60" instead of "C3 \u003e 60".
func (o *orderedObject) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	buf.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := enc.Encode(k); err != nil {
			return nil, err
		}
		buf.Truncate(buf.Len() - 1) // Encode appends a newline
		buf.WriteByte(':')
		if err := enc.Encode(o.vals[k]); err != nil {
			return nil, err
		}
		buf.Truncate(buf.Len() - 1)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// objectFrom builds an ordered object from m: keys in first, then the remaining keys sorted.
func objectFrom(m map[string]any, first ...string) *orderedObject {
	o := newObject()
	for _, k := range first {
		if v, ok := m[k]; ok {
			o.set(k, v)
		}
	}
	rest := make([]string, 0, len(m))
	for k := range m {
		if _, done := o.vals[k]; !done {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		o.set(k, m[k])
	}
	return o
}
