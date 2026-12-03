// Package jsonlayout edits the top-level members of a JSON object in place,
// keeping the bytes and the layout (indentation, one line or many, the text
// between a name and its value) of everything it does not change. DataTug
// project files live in Git repositories: a write that changes one value must
// change only the lines of that value.
package jsonlayout

import (
	"bytes"
	"encoding/json"
	"math/big"
	"reflect"
	"strings"
)

// DefaultIndent is the indentation of an object that has no member to take
// it from, as the project store writes JSON.
const DefaultIndent = "\t"

// Object is the top level of a JSON object as its bytes stand.
type Object struct {
	Open, Close int // offsets of '{' and '}'
	Members     []Member
	Layout      Layout
}

// Member is a top-level member of an Object.
type Member struct {
	Name                 string
	KeyStart, KeyEnd     int // the quoted name
	ValueStart, ValueEnd int
}

// Layout is how an object lays out its members: the whitespace before a
// member name ("" when the object is on one line), the unit of indentation
// of nested values, and the text between a name and its value.
type Layout struct {
	Indent, Unit, Colon string
	// Newline is "\r\n" in a file that ends its lines so, else "\n".
	Newline string
}

// Scan locates the members of body, a valid JSON value. It is false when
// body is not an object.
func Scan(body []byte) (object Object, ok bool) {
	i := skipSpace(body, 0)
	if i == len(body) || body[i] != '{' {
		return object, false
	}
	object.Open = i
	i++
	for {
		i = skipSpace(body, i)
		switch body[i] {
		case '}':
			object.Close = i
			object.Layout = detectLayout(body, object)
			return object, true
		case ',':
			i++
			continue
		}
		var m Member
		m.KeyStart = i
		m.KeyEnd = skipValue(body, i)
		_ = json.Unmarshal(body[m.KeyStart:m.KeyEnd], &m.Name) // a valid JSON string
		i = skipSpace(body, m.KeyEnd) + 1                      // past ':'
		m.ValueStart = skipSpace(body, i)
		m.ValueEnd = skipValue(body, m.ValueStart)
		object.Members = append(object.Members, m)
		i = m.ValueEnd
	}
}

// detectLayout reads the layout from the first member and the unit of
// indentation from the first nested line; an object with no member is laid
// out with DefaultIndent.
func detectLayout(body []byte, object Object) Layout {
	newline := "\n"
	if bytes.Contains(body, []byte("\r\n")) {
		newline = "\r\n"
	}
	if len(object.Members) == 0 {
		return Layout{Indent: DefaultIndent, Unit: DefaultIndent, Colon: ": ", Newline: newline}
	}
	first := object.Members[0]
	layout := Layout{Colon: string(body[first.KeyEnd:first.ValueStart]), Newline: newline}
	gap := string(body[object.Open+1 : first.KeyStart])
	if at := strings.LastIndexByte(gap, '\n'); at >= 0 {
		layout.Indent = gap[at+1:]
		layout.Unit = layout.Indent
	}
	return layout
}

// Encode lays out value, valid JSON, as a member value of an object with
// this layout.
func (l Layout) Encode(value []byte) []byte {
	var out bytes.Buffer
	if l.Indent == "" {
		_ = json.Compact(&out, value) // value is valid JSON
		return out.Bytes()
	}
	_ = json.Indent(&out, value, l.Indent, l.Unit) // value is valid JSON
	if l.Newline == "\r\n" {
		return bytes.ReplaceAll(out.Bytes(), []byte("\n"), []byte("\r\n"))
	}
	return out.Bytes()
}

// Splice replaces body[start:end] with with.
func Splice(body []byte, start, end int, with []byte) []byte {
	// append grows the slice as needed: no size arithmetic here.
	out := append([]byte(nil), body[:start]...)
	out = append(out, with...)
	return append(out, body[end:]...)
}

// Remove takes the member at index i out of body with the separator that
// joins it to its neighbours: the one before it, or for the first member
// the one after it.
func (o Object) Remove(body []byte, i int) []byte {
	m := o.Members[i]
	switch {
	case i > 0:
		return Splice(body, o.Members[i-1].ValueEnd, m.ValueEnd, nil)
	case len(o.Members) > 1:
		return Splice(body, m.KeyStart, o.Members[1].KeyStart, nil)
	default:
		return Splice(body, o.Open+1, o.Close, nil)
	}
}

// Append adds the member name: value, valid JSON, after the last member,
// laid out as the others are.
func (o Object) Append(body []byte, name string, value []byte) []byte {
	key, _ := json.Marshal(name) // a string always marshals
	member := string(key) + o.Layout.Colon + string(o.Layout.Encode(value))
	if len(o.Members) == 0 {
		return Splice(body, o.Open+1, o.Close, []byte(o.Layout.Newline+o.Layout.Indent+member+o.Layout.Newline))
	}
	separator := ","
	if o.Layout.Indent != "" {
		separator += o.Layout.Newline + o.Layout.Indent
	}
	last := o.Members[len(o.Members)-1]
	return Splice(body, last.ValueEnd, last.ValueEnd, []byte(separator+member))
}

// Merge makes the object existing hold exactly the members of want, in
// place. A member whose value is Equal to the one wanted keeps its bytes; a
// changed one has only its value rewritten, in the object's layout; one that
// is not wanted is removed, and so is a second member of the same name. The
// members existing lacks are appended in the order of order (names not in
// want are skipped). It is false when existing is not an object.
func Merge(existing []byte, want map[string]json.RawMessage, order []string) ([]byte, bool) {
	body := existing
	for done := false; !done; {
		object, ok := Scan(body)
		if !ok {
			return nil, false
		}
		done = true
		seen := map[string]bool{}
	members:
		for i, m := range object.Members {
			value, wanted := want[m.Name]
			switch {
			case !wanted || seen[m.Name]:
				body = object.Remove(body, i)
			case !Equal(body[m.ValueStart:m.ValueEnd], value):
				body = Splice(body, m.ValueStart, m.ValueEnd, object.Layout.Encode(value))
			default:
				seen[m.Name] = true
				continue
			}
			done = false
			break members
		}
	}
	for _, name := range order {
		object, _ := Scan(body)
		value, wanted := want[name]
		present := false
		for _, m := range object.Members {
			present = present || m.Name == name
		}
		if wanted && !present {
			body = object.Append(body, name, value)
		}
	}
	return body, true
}

// Equal reports whether a and b, valid JSON, hold the same value: member
// order, whitespace, string escapes and the spelling of a number do not
// matter.
func Equal(a, b []byte) bool {
	va, ea := decode(a)
	vb, eb := decode(b)
	return ea == nil && eb == nil && equalValues(va, vb)
}

func decode(body []byte) (value any, err error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	err = dec.Decode(&value)
	return value, err
}

func equalValues(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		b, ok := b.(json.Number)
		if !ok {
			return false
		}
		fa, _, ea := big.ParseFloat(a.String(), 10, 256, big.ToNearestEven)
		fb, _, eb := big.ParseFloat(b.String(), 10, 256, big.ToNearestEven)
		return ea == nil && eb == nil && fa.Cmp(fb) == 0
	case map[string]any:
		b, ok := b.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for key, value := range a {
			other, ok := b[key]
			if !ok || !equalValues(value, other) {
				return false
			}
		}
		return true
	case []any:
		b, ok := b.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !equalValues(a[i], b[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

// IndentOf is the unit of indentation of body, valid JSON: the leading
// whitespace of its first indented line, or "" when body is on one line.
func IndentOf(body []byte) string {
	at := bytes.IndexByte(body, '\n')
	if at < 0 {
		return ""
	}
	rest := body[at+1:]
	end := 0
	for end < len(rest) && (rest[end] == ' ' || rest[end] == '\t') {
		end++
	}
	return string(rest[:end])
}

func skipSpace(body []byte, i int) int {
	for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r') {
		i++
	}
	return i
}

// skipValue returns the offset just past the valid JSON value at i, which
// is inside an object, so it always ends before the object does.
func skipValue(body []byte, i int) int {
	depth, inString := 0, false
	for ; ; i++ {
		c := body[i]
		switch {
		case inString:
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
				if depth == 0 {
					return i + 1
				}
			}
		case c == '"':
			inString = true
		case depth == 0 && (c == ',' || c == '}' || c == ']' || c == ' ' || c == '\t' || c == '\n' || c == '\r'):
			return i // the end of a number or a literal
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
}
