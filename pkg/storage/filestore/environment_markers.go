package filestore

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// environmentMarkerNames are the files environment transactions keep in a
// project folder: the marker that binds the folder to its recovery
// namespace, and outside Git the locator of that namespace. They are
// machine-local state, never project content.
var environmentMarkerNames = []string{".datatug-environments.lock", ".datatug-environments-owner.json"}

// ignoreEnvironmentMarkers adds the marker names to the local exclude file
// of the Git repository holding root (git rev-parse --git-path
// info/exclude), so they are never offered for a commit (datatug-cli#662).
// The markers cannot be removed after a write: recovery checks them. Only
// that local file changes, never a tracked one, and only when a name is
// missing from it.
func ignoreEnvironmentMarkers(root string) error {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return nil // not in a Git repository: nothing offers the markers for a commit
	}
	name := strings.TrimSpace(string(out))
	if !filepath.IsAbs(name) {
		name = filepath.Join(root, name)
	}
	existing, err := environmentOS.ReadFile(name)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		lines[strings.TrimSpace(line)] = true
	}
	var add bytes.Buffer
	for _, marker := range environmentMarkerNames {
		if !lines[marker] {
			add.WriteString(marker + "\n")
		}
	}
	if add.Len() == 0 {
		return nil
	}
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		add = *bytes.NewBuffer(append([]byte("\n"), add.Bytes()...))
	}
	if err = environmentOS.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := environmentOS.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(add.Bytes())
	return errors.Join(err, f.Close())
}
