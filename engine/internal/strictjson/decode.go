// Package strictjson provides bounded, unambiguous decoding for offline audit files.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

const maxDepth = 64

// Decode checks a single object before decoding it into a typed schema. JSON
// field names in the audit schemas are ASCII; case-insensitive duplicates are
// forbidden because encoding/json otherwise silently overwrites earlier fields.
// This is an offline verifier: the bounded input is buffered for two passes.
func Decode(in io.Reader, limit int64, dst any) error {
	if limit <= 0 || limit > 128<<20 {
		return errors.New("invalid input limit")
	}
	raw, err := io.ReadAll(io.LimitReader(in, limit+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > limit {
		return errors.New("input exceeds limit")
	}
	if !utf8.Valid(raw) {
		return errors.New("invalid UTF-8 input")
	}
	if err := validStringEscapes(raw); err != nil {
		return err
	}
	scan := json.NewDecoder(bytes.NewReader(raw))
	scan.UseNumber()
	tok, err := scan.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return errors.New("expected JSON object")
	}
	if err := walk(scan, tok, 1); err != nil {
		return err
	}
	if _, err := scan.Token(); err != io.EOF {
		return errors.New("unexpected trailing input")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	// Decode into a fresh value so neither omitted fields nor a failed decode
	// can accidentally retain observations from a previous record.
	v := reflect.ValueOf(dst)
	if !v.IsValid() || v.Kind() != reflect.Ptr || v.IsNil() {
		return errors.New("destination must be a non-nil pointer")
	}
	fresh := reflect.New(v.Elem().Type())
	if err := dec.Decode(fresh.Interface()); err != nil {
		return err
	}
	v.Elem().Set(fresh.Elem())
	return nil
}

func walk(dec *json.Decoder, tok json.Token, depth int) error {
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if depth > maxDepth {
		return errors.New("JSON nesting exceeds limit")
	}
	switch d {
	case '{':
		seen := map[string]struct{}{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := k.(string)
			if !ok {
				return errors.New("invalid object key")
			}
			for _, r := range key {
				if r > 127 {
					return errors.New("non-ASCII object key")
				}
			}
			folded := strings.ToLower(key)
			if _, exists := seen[folded]; exists {
				return fmt.Errorf("duplicate JSON field %q", key)
			}
			seen[folded] = struct{}{}
			v, err := dec.Token()
			if err != nil {
				return err
			}
			if err := walk(dec, v, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			v, err := dec.Token()
			if err != nil {
				return err
			}
			if err := walk(dec, v, depth+1); err != nil {
				return err
			}
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	end, err := dec.Token()
	if err != nil {
		return err
	}
	if (d == '{' && end != json.Delim('}')) || (d == '[' && end != json.Delim(']')) {
		return errors.New("mismatched JSON delimiter")
	}
	return nil
}

// encoding/json substitutes U+FFFD for unpaired UTF-16 surrogate escapes.
// Evidence strings must not silently change meaning during decoding. The JSON
// token scanner still validates the grammar; this pass only checks escapes.
func validStringEscapes(raw []byte) error {
	inString := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			inString = !inString
			continue
		}
		if !inString || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return errors.New("truncated string escape")
		}
		if raw[i] != 'u' {
			continue
		}
		u, ok := hexUnit(raw, i+1)
		if !ok {
			return errors.New("invalid Unicode escape")
		}
		i += 4
		if u >= 0xDC00 && u <= 0xDFFF {
			return errors.New("unpaired low surrogate")
		}
		if u >= 0xD800 && u <= 0xDBFF {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return errors.New("unpaired high surrogate")
			}
			low, ok := hexUnit(raw, i+3)
			if !ok || low < 0xDC00 || low > 0xDFFF {
				return errors.New("invalid surrogate pair")
			}
			i += 6
		}
	}
	return nil
}

func hexUnit(raw []byte, start int) (uint16, bool) {
	if start+4 > len(raw) {
		return 0, false
	}
	var n uint16
	for _, c := range raw[start : start+4] {
		n <<= 4
		switch {
		case c >= '0' && c <= '9':
			n |= uint16(c - '0')
		case c >= 'a' && c <= 'f':
			n |= uint16(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			n |= uint16(c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return n, true
}
