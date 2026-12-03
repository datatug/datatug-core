package filestore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/datatug/datatug-core/pkg/datatug"
	"github.com/datatug/datatug-core/pkg/dto"
)

const summaryProjectFile = `{"id":"p1","title":"Project 1","access":"public","created":{"at":"2026-01-02T03:04:05Z"}}`

func summaryProject(t *testing.T, projectFile string, envs ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if projectFile != "" {
		if err := os.WriteFile(filepath.Join(root, "datatug-project.json"), []byte(projectFile), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range envs {
		writeSummaryEnv(t, root, id, `{"id":"`+id+`","title":"`+id+` title"}`)
	}
	return root
}

func writeSummaryEnv(t *testing.T, root, id, body string) {
	t.Helper()
	dir := filepath.Join(root, "environments", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".env.json"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func summaryOf(t *testing.T, root string) string {
	t.Helper()
	var file struct {
		Environments json.RawMessage `json:"environments"`
	}
	body, err := os.ReadFile(filepath.Join(root, "datatug-project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(body, &file); err != nil {
		t.Fatal(err)
	}
	if file.Environments == nil {
		return ""
	}
	compact, _ := json.Marshal(file.Environments)
	return string(compact)
}

// TestEnvironmentStoreWritesKeepProjectSummary reproduces datatug-cli#659: an
// environment written through the store must appear in the project file's
// environments summary, which a project summary reads without listing the
// environments folder.
func TestEnvironmentStoreWritesKeepProjectSummary(t *testing.T) {
	ctx := context.Background()
	root := summaryProject(t, summaryProjectFile, "prod")
	store := newFsEnvironmentsStore(root)
	dev := plainWriteItem(new(datatug.Environment), "dev")
	dev.Title = "Development"
	if err := store.SaveEnvironment(ctx, dev); err != nil {
		t.Fatal(err)
	}
	if got, want := summaryOf(t, root), `[{"id":"dev","title":"Development"},{"id":"prod","title":"prod title"}]`; got != want {
		t.Fatalf("after add: %s, want %s", got, want)
	}
	dev.Title = "Dev"
	qa := plainWriteItem(new(datatug.Environment), "qa")
	if err := store.SaveEnvironments(ctx, datatug.Environments{dev, qa}); err != nil {
		t.Fatal(err)
	}
	if got, want := summaryOf(t, root), `[{"id":"dev","title":"Dev"},{"id":"qa"},{"id":"prod","title":"prod title"}]`; got != want {
		t.Fatalf("after retitle: %s, want %s", got, want)
	}
	for _, id := range []string{"qa", "dev", "prod"} {
		if err := store.DeleteEnvironment(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := summaryOf(t, root); got != "" {
		t.Fatalf("after deleting every environment: %s", got)
	}
	if err := CheckProjectEnvironmentsSummary(ctx, root); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentStoreWithoutProjectFile(t *testing.T) {
	root := summaryProject(t, "")
	if err := newFsEnvironmentsStore(root).SaveEnvironment(context.Background(), plainWriteItem(new(datatug.Environment), "dev")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "datatug-project.json")); !os.IsNotExist(err) {
		t.Fatalf("a project file was made: %v", err)
	}
}

func TestEnvironmentStoreSummaryFailures(t *testing.T) {
	ctx := context.Background()
	t.Run("invalid project file", func(t *testing.T) {
		root := summaryProject(t, `{"environmentOrder":"x"}`)
		err := newFsEnvironmentsStore(root).SaveEnvironment(ctx, plainWriteItem(new(datatug.Environment), "dev"))
		if err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("project file is not regular", func(t *testing.T) {
		root := summaryProject(t, "")
		if err := os.Mkdir(filepath.Join(root, "datatug-project.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := syncProjectFileEnvironments(root); !errors.Is(err, ErrEnvironmentRecoveryRequired) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("project dir is a file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := syncProjectFileEnvironments(file); err == nil || os.IsNotExist(err) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("unreadable project file", func(t *testing.T) {
		root := summaryProject(t, summaryProjectFile)
		name := filepath.Join(root, "datatug-project.json")
		if err := os.Chmod(name, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(name, 0600) })
		if _, err := os.ReadFile(name); err == nil {
			t.Skip("file permissions are not enforced for this user")
		}
		if _, err := syncProjectFileEnvironments(root); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("environments folder unreadable", func(t *testing.T) {
		root := summaryProject(t, summaryProjectFile)
		failReadDir(t)
		if _, err := syncProjectFileEnvironments(root); !errors.Is(err, errSummaryReadDir) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("project file cannot be written", func(t *testing.T) {
		root := summaryProject(t, summaryProjectFile, "dev")
		before, _ := os.ReadFile(filepath.Join(root, "datatug-project.json"))
		original := environmentOS
		t.Cleanup(func() { environmentOS = original })
		environmentOS.CreateTemp = func(string, string) (environmentFile, error) { return nil, errors.New("disk full") }
		if _, err := syncProjectFileEnvironments(root); err == nil {
			t.Fatal("expected an error")
		}
		// The write is atomic: a failed one leaves the old file whole.
		if after, _ := os.ReadFile(filepath.Join(root, "datatug-project.json")); string(after) != string(before) {
			t.Fatalf("project file changed by a failed write: %s", after)
		}
	})
	t.Run("only a plain project file is replaced", func(t *testing.T) {
		root := t.TempDir()
		if err := replaceProjectFile(filepath.Join(root, "missing.json"), nil); !os.IsNotExist(err) {
			t.Fatalf("missing file: %v", err)
		}
		if err := replaceProjectFile(root, nil); !errors.Is(err, ErrEnvironmentRecoveryRequired) {
			t.Fatalf("folder: %v", err)
		}
	})
}

var errSummaryReadDir = errors.New("read dir failed")

func failReadDir(t *testing.T) {
	original := environmentReadDir
	t.Cleanup(func() { environmentReadDir = original })
	environmentReadDir = func(string) ([]os.DirEntry, error) { return nil, errSummaryReadDir }
}

func TestCheckProjectEnvironmentsSummary(t *testing.T) {
	ctx := context.Background()
	root := summaryProject(t, summaryProjectFile, "dev")
	if err := CheckProjectEnvironmentsSummary(ctx, root); !errors.Is(err, datatug.ErrEnvironmentsSummaryDrift) {
		t.Fatalf("drift not reported: %v", err)
	}
	if _, err := syncProjectFileEnvironments(root); err != nil {
		t.Fatal(err)
	}
	if err := CheckProjectEnvironmentsSummary(ctx, root); err != nil {
		t.Fatal(err)
	}
	failReadDir(t)
	if err := CheckProjectEnvironmentsSummary(ctx, root); !errors.Is(err, errSummaryReadDir) {
		t.Fatalf("got %v", err)
	}
	if err := CheckProjectEnvironmentsSummary(ctx, summaryProject(t, "")); !errors.Is(err, datatug.ErrProjectDoesNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestSaveProjectSummarizesEnvironmentsFolder(t *testing.T) {
	ctx := context.Background()
	// A stale summary and an unknown member: the raw merge path keeps the
	// unknown member and replaces the summary from the folder, which also
	// holds an environment the saved project does not carry.
	root := summaryProject(t, `{"id":"p1","future":1,"environments":[{"id":"gone"}]}`, "qa")
	project := plainWriteProject()
	project.Environments = datatug.Environments{plainWriteEnvironment()}
	if err := newFsProjectStore("p1", root).SaveProject(ctx, project); err != nil {
		t.Fatal(err)
	}
	if got, want := summaryOf(t, root), `[{"id":"local","title":"Local"},{"id":"qa","title":"qa title"}]`; got != want {
		t.Fatalf("summary %s, want %s", got, want)
	}
	// With no environments left, the stale summary is removed, not kept.
	root = summaryProject(t, `{"id":"p1","future":1,"environments":[{"id":"gone"}]}`)
	if err := newFsProjectStore("p1", root).SaveProject(ctx, plainWriteProject()); err != nil {
		t.Fatal(err)
	}
	if got := summaryOf(t, root); got != "" {
		t.Fatalf("stale summary kept: %s", got)
	}
	failReadDir(t)
	if err := newFsProjectStore("p1", root).SaveProject(ctx, plainWriteProject()); !errors.Is(err, errSummaryReadDir) {
		t.Fatalf("got %v", err)
	}
}

// invalidEnvironmentIDInFolder makes the environments folder list one
// environment whose directory name is not Unicode. POSIX filesystems can
// expose such names but macOS and Windows refuse them, so the directory and
// read boundaries are adapted (as TestEnvironmentListRejectsNonUnicodeDirectoryID does).
func invalidEnvironmentIDInFolder(t *testing.T) {
	originalReadDir, originalRead := environmentReadDir, environmentReadJSONFile
	t.Cleanup(func() { environmentReadDir = originalReadDir; environmentReadJSONFile = originalRead })
	environmentReadDir = func(string) ([]os.DirEntry, error) { return []os.DirEntry{environmentInvalidDirEntry{}}, nil }
	environmentReadJSONFile = func(p string, required bool, value interface{}) error {
		if strings.HasSuffix(p, ".env.json") {
			return json.Unmarshal([]byte(`{}`), value)
		}
		return originalRead(p, required, value)
	}
}

func TestSaveProjectFileRefusesInvalidEnvironmentIDs(t *testing.T) {
	root := summaryProject(t, summaryProjectFile)
	invalidEnvironmentIDInFolder(t)
	err := newFsProjectStore("p1", root).saveProjectFile(plainWriteProject())
	if err == nil {
		t.Fatal("expected an error")
	}
}

// The project file is written after the summary is built: an invalid one
// still fails.
func TestSaveProjectFileRefusesAnInvalidProjectFile(t *testing.T) {
	project := plainWriteProject()
	project.Created = nil
	if err := newFsProjectStore("p1", summaryProject(t, "")).saveProjectFile(project); err == nil {
		t.Fatal("expected an error")
	}
}

func commitInProject(t *testing.T, root string, changes map[string][]byte, expected map[string]string) error {
	t.Helper()
	return WithEnvironmentFiles(context.Background(), root, t.TempDir(), func(f *EnvironmentFiles) error {
		return f.CommitChecked(changes, expected, "binding", dto.EnvironmentOperationResult{OperationID: "op"})
	})
}

func TestEnvironmentCommitCarriesProjectSummary(t *testing.T) {
	t.Run("a created environment", func(t *testing.T) {
		root := summaryProject(t, summaryProjectFile, "prod")
		err := commitInProject(t, root,
			map[string][]byte{"environments/dev/dev.env.json": []byte(`{"id":"dev","title":"Development","dbServers":[]}`)},
			map[string]string{"environments/dev/dev.env.json": "absent"})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := summaryOf(t, root), `[{"id":"dev","title":"Development"},{"id":"prod","title":"prod title"}]`; got != want {
			t.Fatalf("summary %s, want %s", got, want)
		}
	})
	t.Run("a stored project file reorders the summary", func(t *testing.T) {
		root := summaryProject(t, summaryProjectFile, "prod", "dev")
		order := []byte(`{"id":"p1","environmentOrder":["prod","dev"]}`)
		if err := commitInProject(t, root, map[string][]byte{"datatug-project.json": order}, nil); err != nil {
			t.Fatal(err)
		}
		if got, want := summaryOf(t, root), `[{"id":"prod","title":"prod title"},{"id":"dev","title":"dev title"}]`; got != want {
			t.Fatalf("summary %s, want %s", got, want)
		}
	})
	t.Run("a stored project file the caller fences", func(t *testing.T) {
		root := summaryProject(t, "", "dev")
		err := commitInProject(t, root, map[string][]byte{"datatug-project.json": []byte(`{"id":"p1"}`)}, map[string]string{"datatug-project.json": "absent"})
		if err != nil {
			t.Fatal(err)
		}
		if got := summaryOf(t, root); got != `[{"id":"dev","title":"dev title"}]` {
			t.Fatalf("summary %s", got)
		}
	})
	t.Run("a change that leaves the summary alone", func(t *testing.T) {
		root := summaryProject(t, `{"id":"p1"}`, "dev")
		body := []byte(`{"id":"dev","title":"dev title","editionConnections":["c"]}`)
		if err := commitInProject(t, root, map[string][]byte{"environments/dev/dev.env.json": body}, nil); err != nil {
			t.Fatal(err)
		}
		// The existing drift is reported by validation, not repaired here.
		if raw, _ := os.ReadFile(filepath.Join(root, "datatug-project.json")); string(raw) != `{"id":"p1"}` {
			t.Fatalf("project file touched: %s", raw)
		}
	})
	t.Run("no project file", func(t *testing.T) {
		root := summaryProject(t, "")
		if err := commitInProject(t, root, map[string][]byte{"environments/dev/dev.env.json": []byte(`{}`)}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(root, "datatug-project.json")); !os.IsNotExist(err) {
			t.Fatalf("a project file was made: %v", err)
		}
	})
	t.Run("unrelated change", func(t *testing.T) {
		root := summaryProject(t, `{"id":"p1"}`, "dev")
		files := &EnvironmentFiles{Root: root}
		changes := map[string][]byte{"connections/c.json": []byte(`{}`)}
		got, _, err := files.withEnvironmentsSummary(changes, nil)
		if err != nil || len(got) != 1 {
			t.Fatalf("%v, %v", got, err)
		}
	})
}

func TestEnvironmentCommitSummaryFailures(t *testing.T) {
	envChange := map[string][]byte{"environments/dev/dev.env.json": []byte(`{"id":"dev","title":"Dev"}`)}
	cases := map[string]struct {
		projectFile string
		setup       func(t *testing.T, root string)
		changes     map[string][]byte
	}{
		"project file is not regular": {setup: func(t *testing.T, root string) {
			if err := os.Mkdir(filepath.Join(root, "datatug-project.json"), 0700); err != nil {
				t.Fatal(err)
			}
		}, changes: envChange},
		"project file read fails": {projectFile: summaryProjectFile, setup: func(t *testing.T, _ string) {
			original := environmentOS.ReadFile
			t.Cleanup(func() { environmentOS.ReadFile = original })
			environmentOS.ReadFile = func(string) ([]byte, error) { return nil, errSummaryReadDir }
		}, changes: envChange},
		"environments folder unreadable": {projectFile: summaryProjectFile, setup: func(t *testing.T, _ string) { failReadDir(t) }, changes: envChange},
		"environment body is not JSON":   {projectFile: summaryProjectFile, changes: map[string][]byte{"environments/dev/dev.env.json": []byte(`{`)}},
		"project file is not JSON":       {projectFile: `{`, changes: envChange},
		"invalid environment ID in folder": {projectFile: summaryProjectFile, setup: func(t *testing.T, _ string) {
			invalidEnvironmentIDInFolder(t)
		}, changes: envChange},
		"stored project file is not JSON": {projectFile: summaryProjectFile, changes: map[string][]byte{"datatug-project.json": []byte(`{`)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := summaryProject(t, tc.projectFile)
			if tc.setup != nil {
				tc.setup(t, root)
			}
			files := &EnvironmentFiles{Root: root}
			if _, _, err := files.withEnvironmentsSummary(tc.changes, nil); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestEnvironmentCommitRefusesSummaryFailure(t *testing.T) {
	root := summaryProject(t, `{`)
	err := commitInProject(t, root, map[string][]byte{"environments/dev/dev.env.json": []byte(`{}`)}, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, statErr := os.Lstat(filepath.Join(root, "environments", "dev")); !os.IsNotExist(statErr) {
		t.Fatalf("environment written despite the failure: %v", statErr)
	}
}

// An environment write made while the caller already holds the environment
// lock (as SaveProject does) joins it rather than waiting for itself.
func TestEnvironmentStoreWriteJoinsAHeldLock(t *testing.T) {
	root := summaryProject(t, summaryProjectFile)
	store := newFsEnvironmentsStore(root)
	err := withEnvironmentStoreLock(context.Background(), root, func(ctx context.Context) error {
		return store.SaveEnvironment(ctx, plainWriteItem(new(datatug.Environment), "dev"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaryOf(t, root); got != `[{"id":"dev"}]` {
		t.Fatalf("summary %s", got)
	}
}

// datatug-cli#662: the repair of a drifted summary changes only the bytes of
// the summary, in the file's own layout, and writes nothing when in sync.
func TestRepairProjectEnvironmentsSummary(t *testing.T) {
	ctx := context.Background()
	drifted := "{\n  \"id\": \"p1\",\n  \"environments\": [\n    {\n      \"id\": \"prod\"\n    },\n    {\n      \"id\": \"dev\"\n    }\n  ],\n  \"access\": \"public\",\n  \"created\": {\"at\": \"2026-01-02T03:04:05Z\"}\n}\n"
	root := summaryProject(t, drifted, "prod", "dev")
	changed, err := RepairProjectEnvironmentsSummary(ctx, root)
	if err != nil || !changed {
		t.Fatalf("repair: %v %v", changed, err)
	}
	want := "{\n  \"id\": \"p1\",\n  \"environments\": [\n    {\n      \"id\": \"dev\",\n      \"title\": \"dev title\"\n    },\n    {\n      \"id\": \"prod\",\n      \"title\": \"prod title\"\n    }\n  ],\n  \"access\": \"public\",\n  \"created\": {\"at\": \"2026-01-02T03:04:05Z\"}\n}\n"
	if got := readLayoutFile(t, filepath.Join(root, "datatug-project.json")); got != want {
		t.Fatalf("repaired:\n%s", got)
	}
	if err = CheckProjectEnvironmentsSummary(ctx, root); err != nil {
		t.Fatal(err)
	}
	if changed, err = RepairProjectEnvironmentsSummary(ctx, root); err != nil || changed {
		t.Fatalf("second repair: %v %v", changed, err)
	}
	// The repair leaves no environment markers in the project folder.
	for _, marker := range []string{".datatug-environments.lock", ".datatug-environments-owner.json"} {
		if _, err = os.Lstat(filepath.Join(root, marker)); !os.IsNotExist(err) {
			t.Fatalf("%s left in the project folder: %v", marker, err)
		}
	}
	if _, err = RepairProjectEnvironmentsSummary(ctx, ""); err == nil {
		t.Fatal("no project folder accepted")
	}
}
