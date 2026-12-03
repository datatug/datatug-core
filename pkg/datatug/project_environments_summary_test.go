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
	t.Run("appends after the other members, kept in place", func(t *testing.T) {
		body := []byte(`{"title":"T","id":"p","future":{"large":9007199254740993},"environmentOrder":["prod"]}`)
		got, changed, err := SyncProjectFileJSONEnvironments(body, envs)
		if err != nil || !changed {
			t.Fatalf("%v, %v", changed, err)
		}
		want := "{\n\t\"title\": \"T\",\n\t\"id\": \"p\",\n\t\"future\": {\n\t\t\"large\": 9007199254740993\n\t},\n\t\"environmentOrder\": [\n\t\t\"prod\"\n\t],\n\t\"environments\": [\n\t\t{\n\t\t\t\"id\": \"prod\"\n\t\t},\n\t\t{\n\t\t\t\"id\": \"dev\",\n\t\t\t\"title\": \"Development\"\n\t\t}\n\t]\n}\n"
		if string(got) != want {
			t.Fatalf("got\n%s\nwant\n%s", got, want)
		}
		again, changed, err := SyncProjectFileJSONEnvironments(got, envs)
		if err != nil || changed || string(again) != string(got) {
			t.Fatalf("resync changed the file: %v, %v", changed, err)
		}
	})
	t.Run("replaces a stale summary where it stands and drops duplicates", func(t *testing.T) {
		body := []byte(`{"Environments":[{"id":"gone","folder":"x"}],"id":"p","environments":[]}`)
		got, changed, err := SyncProjectFileJSONEnvironments(body, Environments{summaryEnv("dev", "")})
		if err != nil || !changed {
			t.Fatalf("%v, %v", changed, err)
		}
		if want := "{\n\t\"Environments\": [\n\t\t{\n\t\t\t\"id\": \"dev\"\n\t\t}\n\t],\n\t\"id\": \"p\"\n}\n"; string(got) != want {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("removes the summary of a project with no environments", func(t *testing.T) {
		got, changed, err := SyncProjectFileJSONEnvironments([]byte(`{"environments":[{"id":"gone"}]}`), nil)
		if err != nil || !changed || string(got) != "{}\n" {
			t.Fatalf("%q, %v, %v", got, changed, err)
		}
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
