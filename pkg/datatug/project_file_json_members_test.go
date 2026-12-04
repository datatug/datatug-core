package datatug

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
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
	t.Run("CRLF line endings are kept", func(t *testing.T) {
		sync(t, "{\r\n  \"id\": \"p\"\r\n}\r\n", Environments{summaryEnv("dev", "")},
			"{\r\n  \"id\": \"p\",\r\n  \"environments\": [\r\n    {\r\n      \"id\": \"dev\"\r\n    }\r\n  ]\r\n}\r\n")
	})
	t.Run("a malformed summary is replaced", func(t *testing.T) {
		sync(t, `{"environments":{"dev":true}}`, Environments{summaryEnv("dev", "")}, `{"environments":[{"id":"dev"}]}`)
	})
	t.Run("no environments, no member", func(t *testing.T) {
		sync(t, `{"environments":[{"id":"gone"}],"id":"p"}`, nil, `{"id":"p"}`)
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
		"CRLF kept":                {"{\r\n\t\"id\": \"p\"\r\n}", []string{"dev"}, "{\r\n\t\"id\": \"p\",\r\n\t\"environmentOrder\": [\r\n\t\t\"dev\"\r\n\t]\r\n}"},
		"empty order kept":         {`{"id":"p"}`, []string{}, `{"id":"p","environmentOrder":[]}`},
		"nil order removes":        {`{"id":"p","environmentOrder":["dev"]}`, nil, `{"id":"p"}`},
		"null file":                {`null`, []string{"dev"}, "{\n\t\"environmentOrder\": [\n\t\t\"dev\"\n\t]\n}\n"},
		"null file, nil order":     {`null`, nil, `null`},
	} {
		got, err := SetProjectFileJSONEnvironmentOrder([]byte(tc.body), tc.order)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %v\n got %q\nwant %q", name, err, got, tc.want)
		}
	}
	for _, body := range []string{`[]`, `{`, "{\"environmentOrder\":[\"\xff\"]}"} {
		if _, err := SetProjectFileJSONEnvironmentOrder([]byte(body), []string{"dev"}); err == nil {
			t.Errorf("%q accepted", body)
		}
	}
	if _, err := SetProjectFileJSONEnvironmentOrder([]byte(`{}`), []string{"dev", "\xff"}); err == nil {
		t.Error("an invalid Unicode environment ID was accepted")
	}
}

// uniqueMembers decodes the top-level members of an object whose names are
// unique in any letter case, leaving out names and the ones in skip; it is
// false when names repeat.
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
		"{\n\t\"dataModels\": {\"version\": 99},\n\t\"environments\": {\"bad\": true}\n}",
	} {
		f.Add([]byte(seed), "dev,prod", true)
	}
	f.Fuzz(func(t *testing.T, body []byte, ids string, setOrder bool) {
		var envs Environments
		for _, id := range strings.Split(ids, ",") {
			if id != "" && !slices.Contains(envs.IDs(), id) {
				envs = append(envs, summaryEnv(id, strings.ToUpper(id)))
			}
		}
		if setOrder {
			ordered, err := SetProjectFileJSONEnvironmentOrder(body, envs.IDs())
			if err != nil {
				return
			}
			var check struct {
				EnvironmentOrder []string `json:"environmentOrder"`
			}
			if json.Unmarshal(ordered, &check) != nil || !slices.Equal(check.EnvironmentOrder, envs.IDs()) {
				t.Fatalf("order not set:\n%q\n->\n%q", body, ordered)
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
		again, changed, err := SyncProjectFileJSONEnvironmentsSummary(synced, envs)
		if err != nil || changed || !bytes.Equal(again, synced) {
			t.Fatalf("did not converge (%v, %v):\n%q\n->\n%q", changed, err, synced, again)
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
