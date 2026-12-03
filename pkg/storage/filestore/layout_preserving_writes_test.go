package filestore

import (
	"os"
	"path/filepath"
	"testing"
)

type layoutDoc struct {
	A int    `json:"a"`
	B string `json:"b,omitempty"`
}

func (layoutDoc) Validate() error { return nil }

type unmarshalableDoc struct{ C chan int }

func (unmarshalableDoc) Validate() error { return nil }

func readLayoutFile(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// datatug-cli#662: a project in a Git repository must change only where its
// content changes.
func TestSaveJSONFileWritesOnlyChangesInTheFileLayout(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "doc.json")
	save := func(v interface{ Validate() error }) error { return saveJSONFile(root, root, "doc.json", v) }

	// A new file is indented with tabs, as before.
	if err := save(layoutDoc{A: 1}); err != nil {
		t.Fatal(err)
	}
	if got := readLayoutFile(t, name); got != "{\n\t\"a\": 1\n}\n" {
		t.Fatalf("new file %q", got)
	}
	// The same value in another layout and member order is not rewritten.
	same := "{\n  \"b\": \"\\u00b7\",\n  \"a\": 1.0\n}\n"
	if err := os.WriteFile(name, []byte(same), 0600); err != nil {
		t.Fatal(err)
	}
	if err := save(layoutDoc{A: 1, B: "·"}); err != nil {
		t.Fatal(err)
	}
	if got := readLayoutFile(t, name); got != same {
		t.Fatalf("unchanged value rewritten: %q", got)
	}
	// A changed value keeps the file's indentation.
	if err := save(layoutDoc{A: 2, B: "·"}); err != nil {
		t.Fatal(err)
	}
	if got := readLayoutFile(t, name); got != "{\n  \"a\": 2,\n  \"b\": \"·\"\n}\n" {
		t.Fatalf("changed file %q", got)
	}
	// A one-line or unreadable file is rewritten as a new one.
	for _, existing := range []string{`{"a":5}`, `{not json`} {
		if err := os.WriteFile(name, []byte(existing), 0600); err != nil {
			t.Fatal(err)
		}
		if err := save(layoutDoc{A: 3}); err != nil {
			t.Fatal(err)
		}
		if got := readLayoutFile(t, name); got != "{\n\t\"a\": 3\n}\n" {
			t.Fatalf("over %q: %q", existing, got)
		}
	}
	// A folder in the file's place is not read; the write refuses it.
	if err := os.Mkdir(filepath.Join(root, "dir.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := saveJSONFile(root, root, "dir.json", layoutDoc{A: 1}); err == nil {
		t.Fatal("a folder was written over")
	}
	if err := save(unmarshalableDoc{}); err == nil {
		t.Fatal("a value that does not marshal was saved")
	}
}

func TestPutProjectFileEditsTheExistingFileInPlace(t *testing.T) {
	existing := "{\n  \"id\": \"p1\",\n  \"title\": \"Project 1\",\n  \"version\": \"0.1.0\",\n  \"created\": {\n    \"at\": \"2026-01-02T03:04:05Z\"\n  },\n  \"access\": \"public\"\n}\n"
	for name, c := range map[string]struct{ existing, want string }{
		"opaque members": {existing,
			"{\n  \"id\": \"p1\",\n  \"title\": \"Project 2\",\n  \"version\": \"0.1.0\",\n  \"created\": {\n    \"at\": \"2026-01-02T03:04:05Z\"\n  },\n  \"access\": \"public\"\n}\n"},
		"no opaque members": {"{\n  \"id\": \"p1\",\n  \"title\": \"Project 1\",\n  \"created\": {\"at\": \"2026-01-02T03:04:05Z\"},\n  \"access\": \"public\"\n}\n",
			"{\n  \"id\": \"p1\",\n  \"title\": \"Project 2\",\n  \"created\": {\"at\": \"2026-01-02T03:04:05Z\"},\n  \"access\": \"public\"\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := summaryProject(t, c.existing)
			file := filepath.Join(root, "datatug-project.json")
			store := newFsProjectStore("p1", root)
			// The same project is not written at all.
			if err := store.saveProjectFile(plainWriteProject()); err != nil {
				t.Fatal(err)
			}
			if got := readLayoutFile(t, file); got != c.existing {
				t.Fatalf("unchanged project rewritten:\n%s", got)
			}
			// A changed title changes only its own line.
			project := plainWriteProject()
			project.Title = "Project 2"
			if err := store.saveProjectFile(project); err != nil {
				t.Fatal(err)
			}
			if got := readLayoutFile(t, file); got != c.want {
				t.Fatalf("changed project:\n%s", got)
			}
		})
	}
	t.Run("a null project file is written whole", func(t *testing.T) {
		root := summaryProject(t, "null")
		if err := newFsProjectStore("p1", root).saveProjectFile(plainWriteProject()); err != nil {
			t.Fatal(err)
		}
		if got := readLayoutFile(t, filepath.Join(root, "datatug-project.json")); got != "{\n\t\"created\": {\n\t\t\"at\": \"2026-01-02T03:04:05Z\"\n\t},\n\t\"id\": \"p1\",\n\t\"title\": \"Project 1\",\n\t\"access\": \"public\"\n}\n" {
			t.Fatalf("null project file: %q", got)
		}
	})
}
