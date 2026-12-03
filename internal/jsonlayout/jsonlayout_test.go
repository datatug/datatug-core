package jsonlayout

import (
	"encoding/json"
	"testing"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestScan(t *testing.T) {
	for _, body := range []string{`null`, ``, `  [1]`} {
		if _, ok := Scan([]byte(body)); ok {
			t.Fatalf("%q scanned as an object", body)
		}
	}
	body := []byte("{\n  \"a\": \"x\\\"}\",\n  \"b\" :{\"c\":[1,{\"d\":null}]} ,\"e\":-1.5e3,\n  \"f\": true\n}")
	object, ok := Scan(body)
	if !ok || len(object.Members) != 4 {
		t.Fatalf("%+v %v", object, ok)
	}
	var names, values []string
	for _, m := range object.Members {
		names = append(names, m.Name)
		values = append(values, string(body[m.ValueStart:m.ValueEnd]))
	}
	if want := []string{"a", "b", "e", "f"}; !equalStrings(names, want) {
		t.Fatalf("names %q", names)
	}
	if want := []string{`"x\"}"`, `{"c":[1,{"d":null}]}`, `-1.5e3`, `true`}; !equalStrings(values, want) {
		t.Fatalf("values %q", values)
	}
	if object.Layout != (Layout{Indent: "  ", Unit: "  ", Colon: ": ", Newline: "\n"}) {
		t.Fatalf("layout %+v", object.Layout)
	}
	if object, _ = Scan([]byte(`{"a":1}`)); object.Layout != (Layout{Colon: ":", Newline: "\n"}) {
		t.Fatalf("compact layout %+v", object.Layout)
	}
	if object, _ = Scan([]byte(`{ }`)); object.Layout != (Layout{Indent: DefaultIndent, Unit: DefaultIndent, Colon: ": ", Newline: "\n"}) || object.Close != 2 {
		t.Fatalf("empty layout %+v", object)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEditMembers(t *testing.T) {
	indented := []byte("{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3\n}\n")
	object, _ := Scan(indented)
	for i, want := range []string{"{\n  \"b\": 2,\n  \"c\": 3\n}\n", "{\n  \"a\": 1,\n  \"c\": 3\n}\n", "{\n  \"a\": 1,\n  \"b\": 2\n}\n"} {
		if got := object.Remove(indented, i); string(got) != want {
			t.Fatalf("remove %d: %q", i, got)
		}
	}
	single := []byte(`{"a":1}`)
	object, _ = Scan(single)
	if got := object.Remove(single, 0); string(got) != `{}` {
		t.Fatalf("remove only: %q", got)
	}
	if got := object.Append(single, "b", raw(`{"x": [1, 2]}`)); string(got) != `{"a":1,"b":{"x":[1,2]}}` {
		t.Fatalf("append compact: %q", got)
	}
	object, _ = Scan(indented)
	if got := object.Append(indented, "d", raw(`{"x":[1]}`)); string(got) != "{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n  \"d\": {\n    \"x\": [\n      1\n    ]\n  }\n}\n" {
		t.Fatalf("append indented: %q", got)
	}
	empty := []byte("{}\n")
	object, _ = Scan(empty)
	if got := object.Append(empty, "a", raw(`[1]`)); string(got) != "{\n\t\"a\": [\n\t\t1\n\t]\n}\n" {
		t.Fatalf("append to empty: %q", got)
	}
}

// A file that ends its lines with CRLF keeps doing so: an appended or
// changed member does not mix line endings into it.
func TestEditKeepsCRLF(t *testing.T) {
	crlf := []byte("{\r\n  \"a\": 1\r\n}\r\n")
	object, _ := Scan(crlf)
	if got := object.Append(crlf, "b", raw(`[1]`)); string(got) != "{\r\n  \"a\": 1,\r\n  \"b\": [\r\n    1\r\n  ]\r\n}\r\n" {
		t.Fatalf("append: %q", got)
	}
	empty := []byte("{}\r\n")
	object, _ = Scan(empty)
	if got := object.Append(empty, "a", raw(`1`)); string(got) != "{\r\n\t\"a\": 1\r\n}\r\n" {
		t.Fatalf("append to empty: %q", got)
	}
}

func TestMerge(t *testing.T) {
	existing := []byte("{\n  \"id\": \"p\",\n  \"n\": 1.50,\n  \"title\": \"\\u00b7\",\n  \"gone\": 1,\n  \"list\": [1, 2],\n  \"id\": \"dup\"\n}\n")
	want := map[string]json.RawMessage{
		"id":    raw(`"p"`),
		"n":     raw(`1.5`),
		"title": raw(`"·"`),
		"list":  raw(`[1,3]`),
		"new":   raw(`{"a":true}`),
	}
	got, ok := Merge(existing, want, []string{"skipped", "id", "new"})
	if !ok || string(got) != "{\n  \"id\": \"p\",\n  \"n\": 1.50,\n  \"title\": \"\\u00b7\",\n  \"list\": [\n    1,\n    3\n  ],\n  \"new\": {\n    \"a\": true\n  }\n}\n" {
		t.Fatalf("merge: %v %q", ok, got)
	}
	if again, _ := Merge(got, want, []string{"new"}); string(again) != string(got) {
		t.Fatalf("a second merge changed the file: %q", again)
	}
	if _, ok = Merge([]byte(`null`), want, nil); ok {
		t.Fatal("null merged")
	}
}

func TestEqual(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{`{"a":1,"b":[true,null,"\u00b7"]}`, "{\"b\": [true, null, \"·\"], \"a\": 1.0}", true},
		{`9007199254740993`, `9007199254740992`, false},
		{`1`, `"1"`, false},
		{`{"a":1}`, `{"a":1,"b":2}`, false},
		{`{"a":1}`, `{"b":1}`, false},
		{`{"a":1}`, `[1]`, false},
		{`[1,2]`, `[1]`, false},
		{`[1,2]`, `[1,3]`, false},
		{`[1]`, `{}`, false},
		{`"a"`, `"b"`, false},
		{`{`, `{`, false},
	} {
		if got := Equal([]byte(c.a), []byte(c.b)); got != c.want {
			t.Fatalf("Equal(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestIndentOf(t *testing.T) {
	for body, want := range map[string]string{`{"a":1}`: "", "{\n  \"a\": 1\n}": "  ", "[\n\t1\n]": "\t", "{\n}": ""} {
		if got := IndentOf([]byte(body)); got != want {
			t.Fatalf("IndentOf(%q) = %q", body, got)
		}
	}
}
