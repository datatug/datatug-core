package filestore

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/datatug/datatug-core/pkg/datatug"
)

func gitRepoForMarkers(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "--quiet", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	return root
}

// datatug-cli#662: an environment write leaves its markers in the project
// folder, and Git does not offer them for a commit.
func TestEnvironmentWriteKeepsMarkersOutOfGit(t *testing.T) {
	repo := gitRepoForMarkers(t)
	project := filepath.Join(repo, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "datatug-project.json"), []byte(summaryProjectFile), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 { // a second write adds nothing
		if err := newFsEnvironmentsStore(project).SaveEnvironment(context.Background(), plainWriteItem(new(datatug.Environment), "dev")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, ".datatug-environments.lock")); err != nil {
		t.Fatalf("marker: %v", err)
	}
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), ".datatug-environments") || !strings.Contains(string(out), "project/environments/dev/dev.env.json") {
		t.Fatalf("git status:\n%s", out)
	}
	exclude, _ := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if strings.Count(string(exclude), ".datatug-environments.lock") != 1 {
		t.Fatalf("exclude file:\n%s", exclude)
	}
}

func TestIgnoreEnvironmentMarkers(t *testing.T) {
	if err := ignoreEnvironmentMarkers(t.TempDir()); err != nil {
		t.Fatalf("outside Git: %v", err)
	}
	repo := gitRepoForMarkers(t)
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	// An exclude file without a final newline, holding one of the names.
	if err := os.WriteFile(exclude, []byte("*.tmp\n.datatug-environments.lock"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ignoreEnvironmentMarkers(repo); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exclude); string(got) != "*.tmp\n.datatug-environments.lock\n.datatug-environments-owner.json\n" {
		t.Fatalf("exclude file %q", got)
	}
	// No exclude file (and no info folder) yet.
	if err := os.RemoveAll(filepath.Dir(exclude)); err != nil {
		t.Fatal(err)
	}
	if err := ignoreEnvironmentMarkers(repo); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exclude); string(got) != ".datatug-environments.lock\n.datatug-environments-owner.json\n" {
		t.Fatalf("new exclude file %q", got)
	}
	if err := os.Remove(exclude); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	original := environmentOS
	t.Cleanup(func() { environmentOS = original })
	environmentOS.ReadFile = func(string) ([]byte, error) { return nil, boom }
	if err := ignoreEnvironmentMarkers(repo); !errors.Is(err, boom) {
		t.Fatalf("read: %v", err)
	}
	environmentOS = original
	environmentOS.MkdirAll = func(string, os.FileMode) error { return boom }
	if err := ignoreEnvironmentMarkers(repo); !errors.Is(err, boom) {
		t.Fatalf("mkdir: %v", err)
	}
	environmentOS = original
	environmentOS.OpenFile = func(string, int, os.FileMode) (environmentFile, error) { return nil, boom }
	if err := ignoreEnvironmentMarkers(repo); !errors.Is(err, boom) {
		t.Fatalf("open: %v", err)
	}
}
