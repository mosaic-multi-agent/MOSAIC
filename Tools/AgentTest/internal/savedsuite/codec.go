package savedsuite

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"unicode/utf8"
)

// Saved values are written as JSON, which would silently replace bytes that are
// not valid UTF-8. Raw output of a subject can hold any bytes, so such strings
// are stored base64 encoded behind a marker. Strings that already start with
// the marker are encoded too, which keeps the mapping reversible.
const bytesMarker = "\x00b64:"

func encodeString(s string) string {
	if utf8.ValidString(s) && !strings.HasPrefix(s, bytesMarker) {
		return s
	}
	return bytesMarker + base64.StdEncoding.EncodeToString([]byte(s))
}

func decodeString(s string) string {
	encoded, ok := strings.CutPrefix(s, bytesMarker)
	if !ok {
		return s
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return s
	}
	return string(raw)
}

// marshal returns v as a single line of JSON.
func marshal[T any](v T) ([]byte, error) {
	safe := mapStrings(reflect.ValueOf(&v).Elem(), encodeString).Interface()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(safe); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// unmarshal reads what marshal wrote.
func unmarshal[T any](data []byte) (T, error) {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return v, err
	}
	return mapStrings(reflect.ValueOf(&v).Elem(), decodeString).Interface().(T), nil
}

// mapStrings returns a copy of v with f applied to every string reachable
// through exported fields. v itself is not changed.
func mapStrings(v reflect.Value, f func(string) string) reflect.Value {
	out := reflect.New(v.Type()).Elem()
	out.Set(v)
	switch v.Kind() {
	case reflect.String:
		out.SetString(f(v.String()))
	case reflect.Pointer:
		if !v.IsNil() {
			p := reflect.New(v.Type().Elem())
			p.Elem().Set(mapStrings(v.Elem(), f))
			out.Set(p)
		}
	case reflect.Slice:
		if !v.IsNil() {
			s := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := range v.Len() {
				s.Index(i).Set(mapStrings(v.Index(i), f))
			}
			out.Set(s)
		}
	case reflect.Map:
		if !v.IsNil() {
			m := reflect.MakeMapWithSize(v.Type(), v.Len())
			for it := v.MapRange(); it.Next(); {
				m.SetMapIndex(mapStrings(it.Key(), f), mapStrings(it.Value(), f))
			}
			out.Set(m)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				out.Field(i).Set(mapStrings(v.Field(i), f))
			}
		}
	}
	return out
}
