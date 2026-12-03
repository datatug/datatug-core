package filestore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/datatug/datatug-core/pkg/datatug"
	"github.com/datatug/datatug-core/pkg/storage"
)

// syncProjectFileEnvironments rebuilds the project file's "environments"
// summary from the environments folder, changing only the bytes of that
// member (see datatug.SyncProjectFileJSONEnvironments), and writes the file
// only when the summary changes. A project without a project file is left
// alone: the next store of the project file writes the summary. The caller
// holds the environment store lock.
func syncProjectFileEnvironments(projectDir string) (changed bool, err error) {
	name := path.Join(projectDir, storage.ProjectSummaryFileName)
	st, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("%w: project metadata is not a regular file", ErrEnvironmentRecoveryRequired)
	}
	body, err := os.ReadFile(name)
	if err != nil {
		return false, err
	}
	environments, err := newFsEnvironmentsStore(projectDir).listEnvironmentsFolder()
	if err != nil {
		return false, err
	}
	synced, changed, err := datatug.SyncProjectFileJSONEnvironments(body, environments)
	if err != nil || !changed {
		return false, err
	}
	return true, replaceProjectFile(name, synced)
}

// replaceProjectFile replaces the plain project file at name with body
// atomically: a temporary file in the same folder, synced, renamed over it,
// keeping its permissions. A crash or a full disk leaves the old file, never
// a truncated one. Anything but a plain file in its place (a link) is
// refused, and the rename replaces the name rather than following a link.
func replaceProjectFile(name string, body []byte) error {
	st, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%w: project metadata is not a regular file", ErrEnvironmentRecoveryRequired)
	}
	return durableEnvironmentFile(name, body, st.Mode().Perm())
}

// RepairProjectEnvironmentsSummary rebuilds the "environments" summary of
// the project file at projectDir from its environments folder, the repair of
// a summary CheckProjectEnvironmentsSummary reports as drifted. It changes
// only the bytes of that member, keeping the file's layout, and writes
// nothing when the summary is in sync; changed says whether it wrote. A
// project without a project file is left alone.
//
// The repair is one atomic replace of one file, so it needs no transaction
// journal: it holds the folder's exclusive lock, as every environment write
// does (and recovers a pending transaction first), but creates no
// environment markers in the project folder (datatug-cli#662).
func RepairProjectEnvironmentsSummary(ctx context.Context, projectDir string) (changed bool, err error) {
	if projectDir == "" {
		return false, datatug.ErrProjectDoesNotExist
	}
	err = withEnvironmentStoreReadLock(ctx, projectDir, func(context.Context) error {
		changed, err = syncProjectFileEnvironments(projectDir)
		return err
	})
	return changed, err
}

// CheckProjectEnvironmentsSummary reports, with an error wrapping
// datatug.ErrEnvironmentsSummaryDrift, a project file whose "environments"
// summary differs from the project's environments folder (archived
// environments included). It reads only; storing the project file repairs it.
func CheckProjectEnvironmentsSummary(ctx context.Context, projectDir string) error {
	return withEnvironmentStoreReadLock(ctx, projectDir, func(context.Context) error {
		file, err := loadProjectFileUnlocked(projectDir)
		if err != nil {
			return err
		}
		environments, err := newFsEnvironmentsStore(projectDir).listEnvironmentsFolder()
		if err != nil {
			return err
		}
		return file.CheckEnvironmentsSummary(environments)
	})
}

// withEnvironmentsSummary adds the project file to an environment commit whose
// changes alter the project file's environments summary: a created, replaced
// or retitled environment file, or a stored project file (its environmentOrder
// orders the summary). The project file then commits in the same transaction.
// A commit that leaves the summary as it was does not touch the project file.
// The caller's maps are not modified.
func (f *EnvironmentFiles) withEnvironmentsSummary(changes map[string][]byte, expected map[string]string) (map[string][]byte, map[string]string, error) {
	const projectFile = storage.ProjectSummaryFileName
	stored, storesProjectFile := changes[projectFile]
	overlay := map[string][]byte{}
	for rel, body := range changes {
		if parts := strings.Split(rel, "/"); len(parts) == 3 && parts[0] == storage.EnvironmentsFolder {
			overlay[parts[1]] = body
		}
	}
	if !storesProjectFile && len(overlay) == 0 {
		return changes, expected, nil
	}
	name := filepath.Join(f.Root, projectFile)
	if st, err := environmentOS.Lstat(name); err == nil && !st.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%w: project metadata is not a regular file", ErrEnvironmentRecoveryRequired)
	}
	current, err := environmentOS.ReadFile(name)
	if os.IsNotExist(err) {
		if !storesProjectFile {
			return changes, expected, nil // no project file to summarize into
		}
		current, err = nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	before, err := newFsEnvironmentsStore(f.Root).listEnvironmentsFolder()
	if err != nil {
		return nil, nil, err
	}
	after := append(datatug.Environments{}, before...)
	for id, body := range overlay {
		env := new(datatug.Environment)
		if err = json.Unmarshal(body, env); err != nil {
			return nil, nil, fmt.Errorf("environment[%s]: %w", id, err)
		}
		env.SetID(id)
		if i := environmentIndex(after, id); i >= 0 {
			after[i] = env
		} else {
			after = append(after, env)
		}
	}
	if !storesProjectFile {
		var file datatug.ProjectFile
		if err = json.Unmarshal(current, &file); err != nil {
			return nil, nil, err
		}
		// Rebuild from the folder as it was, then as it will be: an unchanged
		// summary (e.g. a new connection of an environment) leaves the project
		// file out of the commit.
		if _, err = file.SyncEnvironmentsSummary(before); err != nil {
			return nil, nil, err
		}
		if changed, err := file.SyncEnvironmentsSummary(after); err != nil || !changed {
			return changes, expected, err
		}
		stored = current
	}
	synced, changed, err := datatug.SyncProjectFileJSONEnvironments(stored, after)
	if err != nil || !changed {
		return changes, expected, err
	}
	withSummary := make(map[string][]byte, len(changes))
	for rel, body := range changes {
		withSummary[rel] = body
	}
	withSummary[projectFile] = synced
	if expected != nil {
		if _, fenced := expected[projectFile]; !fenced {
			fencedExpected := make(map[string]string, len(expected))
			for rel, hash := range expected {
				fencedExpected[rel] = hash
			}
			// Read under the environment lock this commit holds.
			fencedExpected[projectFile] = environmentHash(current)
			expected = fencedExpected
		}
	}
	return withSummary, expected, nil
}

func environmentIndex(environments datatug.Environments, id string) int {
	for i, env := range environments {
		if env.ID == id {
			return i
		}
	}
	return -1
}
