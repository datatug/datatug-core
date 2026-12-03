package datatug

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func summaryEnv(id, title string) *Environment {
	env := new(Environment)
	env.ID = id
	env.Title = title
	return env
}

func TestEnvironmentsSummaryEntriesAndOrder(t *testing.T) {
	if got, err := EnvironmentsSummary(nil, nil); got != nil || err != nil {
		t.Fatalf("no environments: %v, %v", got, err)
	}
	envs := Environments{summaryEnv("prod", "Production"), summaryEnv("qa", ""), summaryEnv("dev", "Development"), summaryEnv("local", "")}
	got, err := EnvironmentsSummary(envs, []string{"qa", "gone"})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(got)
	// Saved order first, then the remaining environments by stage.
	if want := `[{"id":"qa"},{"id":"local"},{"id":"dev","title":"Development"},{"id":"prod","title":"Production"}]`; string(body) != want {
		t.Fatalf("summary %s, want %s", body, want)
	}
	if _, err = EnvironmentsSummary(Environments{summaryEnv("a", ""), summaryEnv("a", "")}, nil); err == nil {
		t.Fatal("duplicate environment IDs accepted")
	}
}

func TestProjectFileSyncAndCheckEnvironmentsSummary(t *testing.T) {
	envs := Environments{summaryEnv("dev", "Development"), summaryEnv("prod", "")}
	var file ProjectFile
	if err := file.CheckEnvironmentsSummary(nil); err != nil {
		t.Fatalf("empty project, no environments: %v", err)
	}
	err := file.CheckEnvironmentsSummary(envs)
	if !errors.Is(err, ErrEnvironmentsSummaryDrift) {
		t.Fatalf("missing summary not reported: %v", err)
	}
	if msg := err.Error(); !strings.Contains(msg, `summary lists [], environments folder holds [dev ("Development"), prod]`) || !strings.Contains(msg, EnvironmentsSummaryRepairHint) {
		t.Fatalf("drift message %q", msg)
	}
	changed, err := file.SyncEnvironmentsSummary(envs)
	if err != nil || !changed {
		t.Fatalf("first sync: %v, %v", changed, err)
	}
	if err = file.CheckEnvironmentsSummary(envs); err != nil {
		t.Fatalf("synced summary reported: %v", err)
	}
	if changed, err = file.SyncEnvironmentsSummary(envs); err != nil || changed {
		t.Fatalf("second sync: %v, %v", changed, err)
	}
	// A retitled environment, a reorder and a null entry are all drift.
	file.Environments[0].Title = "Dev"
	if err = file.CheckEnvironmentsSummary(envs); !errors.Is(err, ErrEnvironmentsSummaryDrift) {
		t.Fatalf("retitle not reported: %v", err)
	}
	file.Environments = []*ProjEnvBrief{nil, {ID: "dev", Title: "Development"}}
	if err = file.CheckEnvironmentsSummary(envs); err == nil || !strings.Contains(err.Error(), "summary lists [<null>, dev") {
		t.Fatalf("null entry not reported: %v", err)
	}
	file.Environments = []*ProjEnvBrief{{ID: "prod"}, {ID: "dev", Title: "Development"}}
	if err = file.CheckEnvironmentsSummary(envs); !errors.Is(err, ErrEnvironmentsSummaryDrift) {
		t.Fatalf("reorder not reported: %v", err)
	}
	duplicate := Environments{summaryEnv("a", ""), summaryEnv("a", "")}
	if _, err = file.SyncEnvironmentsSummary(duplicate); err == nil || errors.Is(err, ErrEnvironmentsSummaryDrift) {
		t.Fatalf("sync of duplicate IDs: %v", err)
	}
	if err = file.CheckEnvironmentsSummary(duplicate); err == nil || errors.Is(err, ErrEnvironmentsSummaryDrift) {
		t.Fatalf("check of duplicate IDs: %v", err)
	}
	if !sameEnvironmentsSummary([]*ProjEnvBrief{nil}, []*ProjEnvBrief{nil}) || sameEnvironmentsSummary([]*ProjEnvBrief{{ID: "a"}}, []*ProjEnvBrief{nil}) {
		t.Fatal("null entries compared wrongly")
	}
}

func TestSyncProjectFileJSONEnvironments(t *testing.T) {
	envs := Environments{summaryEnv("prod", ""), summaryEnv("dev", "Development")}
	sync := func(t *testing.T, body string, envs Environments, want string) {
		t.Helper()
		got, changed, err := SyncProjectFileJSONEnvironments([]byte(body), envs)
		if err != nil || !changed || string(got) != want {
			t.Fatalf("changed %v, err %v, got\n%s\nwant\n%s", changed, err, got, want)
		}
		again, changed, err := SyncProjectFileJSONEnvironments(got, envs)
		if err != nil || changed || string(again) != string(got) {
			t.Fatalf("resync changed the file: %v, %v", changed, err)
		}
	}
	t.Run("a compact file stays compact; the summary is appended", func(t *testing.T) {
		sync(t, `{"title":"T","id":"p","future":{"large":9007199254740993,"s":"} ] , \" {"},"ok":true,"n":1,"environmentOrder":["prod"]}`, envs,
			`{"title":"T","id":"p","future":{"large":9007199254740993,"s":"} ] , \" {"},"ok":true,"n":1,"environmentOrder":["prod"],"environments":[{"id":"prod"},{"id":"dev","title":"Development"}]}`)
	})
	t.Run("an indented file keeps its indentation and every other byte", func(t *testing.T) {
		body := "{\n  \"id\": \"p\",\n  \"environments\": [\n    {\n      \"id\": \"dev\"\n    }\n  ],\n  \"boards\": [\n    {\n      \"id\": \"b\",\n      \"title\": \"\\u00b7\"\n    }\n  ],\n  \"n\": 1.50\n}\n"
		want := "{\n  \"id\": \"p\",\n  \"environments\": [\n    {\n      \"id\": \"dev\",\n      \"title\": \"Development\"\n    },\n    {\n      \"id\": \"prod\"\n    }\n  ],\n  \"boards\": [\n    {\n      \"id\": \"b\",\n      \"title\": \"\\u00b7\"\n    }\n  ],\n  \"n\": 1.50\n}\n"
		sync(t, body, Environments{summaryEnv("dev", "Development"), summaryEnv("prod", "")}, want)
	})
	t.Run("an indented file gets the summary as its last member", func(t *testing.T) {
		sync(t, "{\n\t\"id\": \"p\"\n}", Environments{summaryEnv("dev", "")},
			"{\n\t\"id\": \"p\",\n\t\"environments\": [\n\t\t{\n\t\t\t\"id\": \"dev\"\n\t\t}\n\t]\n}")
	})
	t.Run("an empty object", func(t *testing.T) {
		sync(t, "{ }\n", Environments{summaryEnv("dev", "")}, "{\n\t\"environments\": [\n\t\t{\n\t\t\t\"id\": \"dev\"\n\t\t}\n\t]\n}\n")
	})
	t.Run("replaces a stale summary where it stands and drops duplicates", func(t *testing.T) {
		sync(t, `{"Environments":[{"id":"gone","folder":"x"}],"id":"p","environments":[]}`, Environments{summaryEnv("dev", "")},
			`{"Environments":[{"id":"dev"}],"id":"p"}`)
	})
	t.Run("removes the summary of a project with no environments", func(t *testing.T) {
		sync(t, `{"environments":[{"id":"gone"}]}`, nil, `{}`)
		sync(t, "{\n  \"environments\": [{\"id\": \"x\"}],\n  \"id\": \"p\"\n}\n", nil, "{\n  \"id\": \"p\"\n}\n")
		sync(t, "{\"id\": \"p\", \"environments\": [{\"id\": \"x\"}], \"title\": \"T\"}", nil, "{\"id\": \"p\", \"title\": \"T\"}")
	})
	t.Run("a null project file", func(t *testing.T) {
		got, changed, err := SyncProjectFileJSONEnvironments([]byte(`null`), Environments{summaryEnv("dev", "")})
		if err != nil || !changed || string(got) != "{\n\t\"environments\": [\n\t\t{\n\t\t\t\"id\": \"dev\"\n\t\t}\n\t]\n}\n" {
			t.Fatalf("%q, %v, %v", got, changed, err)
		}
	})
	t.Run("errors", func(t *testing.T) {
		if _, _, err := SyncProjectFileJSONEnvironments([]byte(`{`), envs); err == nil {
			t.Fatal("invalid JSON accepted")
		}
		if _, _, err := SyncProjectFileJSONEnvironments([]byte(`{}`), Environments{summaryEnv("a", ""), summaryEnv("a", "")}); err == nil {
			t.Fatal("duplicate environment IDs accepted")
		}
	})
}

func TestProjectFileEnvironmentsSummaryJSON(t *testing.T) {
	var file ProjectFile
	if err := json.Unmarshal([]byte(`{"id":"p","environments":[{"id":"dev","title":"Dev","folder":"f"}]}`), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Environments) != 1 || *file.Environments[0] != (ProjEnvBrief{ID: "dev", Title: "Dev"}) {
		t.Fatalf("typed summary %+v", file.Environments)
	}
	body, _ := json.Marshal(file)
	if string(body) != `{"id":"p","environments":[{"id":"dev","title":"Dev"}]}` {
		t.Fatalf("encoded %s", body)
	}
	// A legacy summary of another shape is derived data: it is dropped, not fatal.
	file = ProjectFile{}
	if err := json.Unmarshal([]byte(`{"id":"p","environments":{"dev":true},"future":1}`), &file); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(file)
	if file.Environments != nil || string(body) != `{"future":1,"id":"p"}` {
		t.Fatalf("malformed summary kept: %+v %s", file.Environments, body)
	}
}
