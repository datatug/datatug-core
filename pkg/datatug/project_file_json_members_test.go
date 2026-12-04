package datatug

import (
	"bytes"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/datatug/datatug-core/internal/jsonlayout"
)

func TestSyncProjectFileJSONEnvironmentsSummary(t *testing.T) {
	envs := Environments{summaryEnv("prod", ""), summaryEnv("dev", "R&D <dev>")}
	sync := func(t *testing.T, body string, envs Environments, want string) {
		t.Helper()
		got, changed, err := SyncProjectFileJSONEnvironmentsSummary([]byte(body), envs)
		if err != nil || !changed || string(got) != want {
			t.Fatalf("changed %v, err %v, got\n%q\nwant\n%q", changed, err, got, want)
		}
		again, changed, err := SyncProjectFileJSONEnvironmentsSummary(got, envs)
		if err != nil || changed || !bytes.Equal(again, got) {
			t.Fatalf("resync changed the file: %v, %v", changed, err)
		}
	}
	t.Run("members core cannot decode are carried as they are", func(t *testing.T) {
		sync(t, `{"title":7,"dataModels":{"version":99,"references":[{"address":"future-model://x"}]},"environmentOrder":["prod"]}`, envs,
			`{"title":7,"dataModels":{"version":99,"references":[{"address":"future-model://x"}]},"environmentOrder":["prod"],"environments":[{"id":"prod"},{"id":"dev","title":"R\u0026D \u003cdev\u003e"}]}`)
	})
	t.Run("a null project file becomes an object", func(t *testing.T) {
		sync(t, `null`, Environments{summaryEnv("dev", "")}, "{\n\t\"environments\": [\n\t\t{\n\t\t\t\"id\": \"dev\"\n\t\t}\n\t]\n}\n")
	})
	t.Run("duplicate summaries converge on one", func(t *testing.T) {
		sync(t, `{"environments":[{"id":"stale"}],"x":1,"ENVIRONMENTS":[{"id":"stale2"}],"environments":[{"id":"prod"}]}`, Environments{summaryEnv("dev", "")},
			`{"environments":[{"id":"dev"}],"x":1}`)
	})
	t.Run("a stale copy goes even when the one a decoder reads is in sync", func(t *testing.T) {
		// Case-sensitive readers (JavaScript, Python) read "environments".
		sync(t, `{"environments":[{"id":"stale"}],"Environments":[{"id":"a"},{"id":"b"}]}`, Environments{summaryEnv("a", ""), summaryEnv("b", "")},
			`{"environments":[{"id":"a"},{"id":"b"}]}`)
	})
	t.Run("the summary follows the order a decoder reads from the original bytes", func(t *testing.T) {
		// encoding/json reads the last of the duplicate orders, [b, a].
		sync(t, `{"environmentOrder":["a","b"],"EnvironmentOrder":["b","a"],"environments":5}`, Environments{summaryEnv("a", ""), summaryEnv("b", "")},
			`{"environmentOrder":["a","b"],"EnvironmentOrder":["b","a"],"environments":[{"id":"b"},{"id":"a"}]}`)
	})
	t.Run("CRLF line endings are kept", func(t *testing.T) {
		sync(t, "{\r\n  \"id\": \"p\"\r\n}\r\n", Environments{summaryEnv("dev", "")},
			"{\r\n  \"id\": \"p\",\r\n  \"environments\": [\r\n    {\r\n      \"id\": \"dev\"\r\n    }\r\n  ]\r\n}\r\n")
	})
	t.Run("a malformed summary is replaced", func(t *testing.T) {
		sync(t, `{"environments":{"dev":true}}`, Environments{summaryEnv("dev", "")}, `{"environments":[{"id":"dev"}]}`)
	})
	t.Run("no environments, no member", func(t *testing.T) {
		sync(t, `{"environments":[{"id":"gone"}],"id":"p"}`, nil, `{"id":"p"}`)
		sync(t, `{"environments":[],"id":"p"}`, nil, `{"id":"p"}`)
		sync(t, `{"id":"p","environments":true}`, nil, `{"id":"p"}`)
		for _, body := range []string{`{"id":"p"}`, `null`} {
			got, changed, err := SyncProjectFileJSONEnvironmentsSummary([]byte(body), nil)
			if err != nil || changed || string(got) != body {
				t.Fatalf("%s: %s %v %v", body, got, changed, err)
			}
		}
	})
	t.Run("errors", func(t *testing.T) {
		for _, body := range []string{`{`, `[]`, `"x"`, `1`, `{"environmentOrder":"prod"}`, "{\"environmentOrder\":[\"\xff\"]}"} {
			if _, _, err := SyncProjectFileJSONEnvironmentsSummary([]byte(body), envs); err == nil {
				t.Errorf("%q accepted", body)
			}
		}
		if _, _, err := SyncProjectFileJSONEnvironmentsSummary([]byte(`{}`), Environments{summaryEnv("a", ""), summaryEnv("a", "")}); err == nil {
			t.Error("duplicate environment IDs accepted")
		}
		// json.Marshal would write U+FFFD, so every sync would report a change.
		for _, env := range []*Environment{summaryEnv("a", "t\xff"), summaryEnv("a\xff", "")} {
			if _, _, err := SyncProjectFileJSONEnvironmentsSummary([]byte(`{}`), Environments{env}); err == nil {
				t.Errorf("invalid Unicode in %+v accepted", env)
			}
		}
	})
}

func TestSetProjectFileJSONEnvironmentOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		order []string
		want  string
	}{
		"replaced where it stands": {"{\n  \"id\": \"p\",\n  \"environmentOrder\": [\n    \"dev\"\n  ],\n  \"n\": 1.50\n}\n", []string{"prod", "dev"}, "{\n  \"id\": \"p\",\n  \"environmentOrder\": [\n    \"prod\",\n    \"dev\"\n  ],\n  \"n\": 1.50\n}\n"},
		"appended, compact":        {`{"id":"p","title":7}`, []string{"dev"}, `{"id":"p","title":7,"environmentOrder":["dev"]}`},
		"duplicates removed":       {`{"environmentOrder":["a"],"x":1,"EnvironmentOrder":["b"]}`, []string{"dev"}, `{"environmentOrder":["dev"],"x":1}`},
		"equal duplicates removed": {`{"environmentOrder":["dev"],"EnvironmentOrder":["dev"]}`, []string{"dev"}, `{"environmentOrder":["dev"]}`},
		"CRLF kept":                {"{\r\n\t\"id\": \"p\"\r\n}", []string{"dev"}, "{\r\n\t\"id\": \"p\",\r\n\t\"environmentOrder\": [\r\n\t\t\"dev\"\r\n\t]\r\n}"},
		"empty order kept":         {`{"id":"p"}`, []string{}, `{"id":"p","environmentOrder":[]}`},
		"null order replaced":      {`{"environmentOrder":null}`, []string{}, `{"environmentOrder":[]}`},
		"nil order removes":        {`{"environmentOrder":["dev"],"id":"p","EnvironmentOrder":[]}`, nil, `{"id":"p"}`},
		"null file":                {`null`, []string{"dev"}, "{\n\t\"environmentOrder\": [\n\t\t\"dev\"\n\t]\n}\n"},
	} {
		got, changed, err := SetProjectFileJSONEnvironmentOrder([]byte(tc.body), tc.order)
		if err != nil || !changed || string(got) != tc.want {
			t.Errorf("%s: %v, %v\n got %q\nwant %q", name, changed, err, got, tc.want)
		}
	}
	// An equal order changes nothing: no re-escaping, no reflow.
	for _, tc := range []struct {
		body  string
		order []string
	}{
		{"{\n  \"environmentOrder\": [\"a&b\", \"c\"]\n}\n", []string{"a&b", "c"}},
		{`{"environmentOrder":[]}`, []string{}},
		{`{"id":"p"}`, nil},
		{`null`, nil},
	} {
		got, changed, err := SetProjectFileJSONEnvironmentOrder([]byte(tc.body), tc.order)
		if err != nil || changed || string(got) != tc.body {
			t.Errorf("%q: %v, %v, %q", tc.body, changed, err, got)
		}
	}
	for _, body := range []string{`[]`, `{`, `1`, "{\"environmentOrder\":[\"\xff\"]}"} {
		if _, _, err := SetProjectFileJSONEnvironmentOrder([]byte(body), []string{"dev"}); err == nil {
			t.Errorf("%q accepted", body)
		}
	}
	if _, _, err := SetProjectFileJSONEnvironmentOrder([]byte(`{}`), []string{"dev", "\xff"}); err == nil {
		t.Error("an invalid Unicode environment ID was accepted")
	}
}

// Review of #476, blocker 1: a file of many duplicate members costs one pass,
// not one pass per duplicate.
func TestProjectFileJSONMembersCostIsLinearInDuplicates(t *testing.T) {
	const copies = 4000
	var b strings.Builder
	b.WriteString(`{"environments":[{"id":"x"}]`)
	for range copies {
		b.WriteString(`,"Environments":[{"id":"x"}],"environmentOrder":["x"]`)
	}
	b.WriteString(`}`)
	body := []byte(b.String())
	envs := Environments{summaryEnv("a", "")}
	for name, call := range map[string]func() ([]byte, error){
		"sync": func() ([]byte, error) {
			out, _, err := SyncProjectFileJSONEnvironmentsSummary(body, envs)
			return out, err
		},
		"order": func() ([]byte, error) {
			out, _, err := SetProjectFileJSONEnvironmentOrder(body, []string{"a"})
			return out, err
		},
		"legacy sync": func() ([]byte, error) { out, _, err := SyncProjectFileJSONEnvironments(body, envs); return out, err },
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		out, err := call()
		runtime.ReadMemStats(&after)
		if err != nil || !json.Valid(out) {
			t.Fatalf("%s: %v", name, err)
		}
		// One pass allocates a small multiple of the body; one pass per
		// duplicate allocates thousands of times it.
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 200*uint64(len(body)) {
			t.Errorf("%s allocated %d bytes for a %d-byte file", name, allocated, len(body))
		}
	}
}

func TestProjectFileJSONMembersSizeBound(t *testing.T) {
	body := []byte(`{"x":"` + strings.Repeat("a", MaxProjectFileJSONSize) + `"}`)
	if _, _, err := SyncProjectFileJSONEnvironmentsSummary(body, nil); !errors.Is(err, ErrProjectFileJSONTooLarge) {
		t.Errorf("sync: %v", err)
	}
	if _, _, err := SetProjectFileJSONEnvironmentOrder(body, nil); !errors.Is(err, ErrProjectFileJSONTooLarge) {
		t.Errorf("order: %v", err)
	}
	body = []byte(`{"x":"` + strings.Repeat("a", MaxProjectFileJSONSize-8) + `"}`)
	if _, _, err := SyncProjectFileJSONEnvironmentsSummary(body, nil); err != nil || len(body) != MaxProjectFileJSONSize {
		t.Errorf("a file of exactly the bound: %d bytes, %v", len(body), err)
	}
}

// Review of #476, blocker 2 for the existing caller: dropping a malformed
// summary keeps the other members in their order, so the order a decoder
// reads, the last duplicate, is the one the summary follows.
func TestSyncProjectFileJSONEnvironmentsMalformedSummaryWithDuplicateOrders(t *testing.T) {
	body := []byte(`{"environmentOrder":["a","b"],"EnvironmentOrder":["b","a"],"environments":5}`)
	envs := Environments{summaryEnv("a", ""), summaryEnv("b", "")}
	got, changed, err := SyncProjectFileJSONEnvironments(body, envs)
	if want := `{"environmentOrder":["a","b"],"EnvironmentOrder":["b","a"],"environments":[{"id":"b"},{"id":"a"}]}`; err != nil || !changed || string(got) != want {
		t.Fatalf("%v, %v\n got %s\nwant %s", changed, err, got, want)
	}
	if _, changed, err = SyncProjectFileJSONEnvironments(got, envs); err != nil || changed {
		t.Fatalf("second sync changed the file: %v", err)
	}
}

// referenceSetMember is setProjectFileJSONMember as it was: one scan and one
// splice per duplicate removed. The one-pass version must agree with it.
func referenceSetMember(body []byte, name string, value []byte) []byte {
	object, ok := jsonlayout.Scan(body)
	if !ok {
		return setProjectFileJSONMember(body, name, value)
	}
	for replaced := false; ; object, _ = jsonlayout.Scan(body) {
		var found []int
		for i, m := range object.Members {
			if strings.EqualFold(m.Name, name) {
				found = append(found, i)
			}
		}
		switch {
		case value == nil && len(found) > 0:
			body = object.Remove(body, found[0])
		case value == nil:
			return body
		case len(found) == 0:
			return object.Append(body, name, value)
		case !replaced:
			m := object.Members[found[0]]
			body = jsonlayout.Splice(body, m.ValueStart, m.ValueEnd, object.Layout.Encode(value))
			replaced = true
		case len(found) > 1:
			body = object.Remove(body, found[1])
		default:
			return body
		}
	}
}

// uniqueMembers decodes the top-level members of an object whose names are
// unique in any letter case, leaving out the ones in skip; it is false when
// names repeat.
func uniqueMembers(body []byte, skip ...string) (map[string]string, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	out := map[string]string{}
	seen := map[string]bool{}
	for dec.More() {
		key, _ := dec.Token()
		name := key.(string)
		var raw json.RawMessage
		if dec.Decode(&raw) != nil || seen[strings.ToLower(name)] {
			return nil, false
		}
		seen[strings.ToLower(name)] = true
		if !slices.ContainsFunc(skip, func(s string) bool { return strings.EqualFold(s, name) }) {
			out[name] = string(raw)
		}
	}
	return out, true
}

func FuzzSyncProjectFileJSONEnvironmentsSummary(f *testing.F) {
	for _, seed := range []string{
		`null`, `{}`, `[]`, `"x"`, `{"id":"p"}`,
		"{\r\n  \"id\": \"p\",\r\n  \"environments\": [\r\n    {\"id\": \"x\"}\r\n  ]\r\n}\r\n",
		`{"environments":[{"id":"a"}],"x":{"environments":1},"Environments":[{"id":"b"}]}`,
		`{"environmentOrder":["prod"],"environmentOrder":["dev"],"title":"R&D"}`,
		`{"environmentOrder":["dev","prod"],"EnvironmentOrder":["prod","dev"],"environments":5}`,
		`{"environments":[{"id":"stale"}],"Environments":[{"id":"dev"},{"id":"prod"}]}`,
		"{\n\t\"dataModels\": {\"version\": 99},\n\t\"environments\": {\"bad\": true}\n}",
	} {
		f.Add([]byte(seed), "dev,prod", true)
		f.Add([]byte(seed), "prod,dev", false)
	}
	f.Fuzz(func(t *testing.T, body []byte, ids string, setOrder bool) {
		var envs Environments
		for _, id := range strings.Split(ids, ",") {
			if id != "" && !slices.Contains(envs.IDs(), id) {
				envs = append(envs, summaryEnv(id, strings.ToUpper(id)))
			}
		}
		original := bytes.Clone(body)
		for _, name := range []string{"environments", "environmentOrder"} {
			for _, value := range [][]byte{nil, []byte(`["x"]`)} {
				if !json.Valid(body) { // Scan takes valid JSON only
					break
				}
				if _, ok := jsonlayout.Scan(body); ok && !bytes.Equal(setProjectFileJSONMember(body, name, value), referenceSetMember(body, name, value)) {
					t.Fatalf("one pass disagrees with the reference for %s=%s on %q", name, value, body)
				}
			}
		}
		if setOrder {
			ordered, _, err := SetProjectFileJSONEnvironmentOrder(body, envs.IDs())
			if err != nil {
				return
			}
			var check struct {
				EnvironmentOrder []string `json:"environmentOrder"`
			}
			if json.Unmarshal(ordered, &check) != nil || !slices.Equal(check.EnvironmentOrder, envs.IDs()) {
				t.Fatalf("order not set:\n%q\n->\n%q", body, ordered)
			}
			again, changed, err := SetProjectFileJSONEnvironmentOrder(ordered, envs.IDs())
			if err != nil || changed || !bytes.Equal(again, ordered) {
				t.Fatalf("setting the order is not idempotent (%v, %v):\n%q\n->\n%q", changed, err, ordered, again)
			}
			body = ordered
		}
		synced, _, err := SyncProjectFileJSONEnvironmentsSummary(body, envs)
		if err != nil {
			return
		}
		if !json.Valid(synced) {
			t.Fatalf("invalid JSON:\n%q\n->\n%q", body, synced)
		}
		// Idempotence after one call: f(f(x)) == f(x).
		again, changed, err := SyncProjectFileJSONEnvironmentsSummary(synced, envs)
		if err != nil || changed || !bytes.Equal(again, synced) {
			t.Fatalf("did not converge (%v, %v):\n%q\n->\n%q", changed, err, synced, again)
		}
		// The summary written is the one a decoder of the result expects.
		var decoded struct {
			EnvironmentOrder []string        `json:"environmentOrder"`
			Environments     []*ProjEnvBrief `json:"environments"`
		}
		if err := json.Unmarshal(synced, &decoded); err != nil {
			t.Fatalf("result does not decode: %v\n%q", err, synced)
		}
		if want, _ := EnvironmentsSummary(envs, decoded.EnvironmentOrder); !sameEnvironmentsSummary(decoded.Environments, want) {
			t.Fatalf("decoded summary %s, want %s:\n%q", environmentsSummaryText(decoded.Environments), environmentsSummaryText(want), synced)
		}
		if !setOrder && !bytes.Equal(original, body) {
			t.Fatal("the caller's body was modified")
		}
		if before, ok := uniqueMembers(body, "environments"); ok {
			after, ok := uniqueMembers(synced, "environments")
			if !ok || len(after) != len(before) {
				t.Fatalf("members changed:\n%q\n->\n%q", body, synced)
			}
			for name, value := range before {
				if after[name] != value {
					t.Fatalf("member %q changed:\n%q\n->\n%q", name, body, synced)
				}
			}
		}
	})
}
