package filestore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"

	"github.com/datatug/datatug-core/internal/plainfs"
	"github.com/datatug/datatug-core/pkg/datatug"
	"github.com/datatug/datatug-core/pkg/storage"
)

// environmentReadDir is the directory boundary for portable filename validation tests.
var environmentReadDir = os.ReadDir
var environmentReadJSONFile = readJSONFile

var _ datatug.EnvironmentsStore = (*fsEnvironmentsStore)(nil)

func newFsEnvironmentsStore(projectPath string) fsEnvironmentsStore {
	return fsEnvironmentsStore{
		fsProjectItemsStore: newDirProjectItemsStore[datatug.Environments, *datatug.Environment, datatug.Environment](
			projectPath, path.Join(projectPath, storage.EnvironmentsFolder), storage.EnvironmentSummaryFileName,
		),
	}
}

// fsEnvironmentsStore loads and saves environments from two on-disk
// filenames within the same per-environment directory: the legacy
// "environment-summary.json" and the demo's own "<id>.env.json" (e.g.
// datatug-demo-projects/demo-project-1/environments/local/local.env.json).
// The demo's filename wins when both exist and agree; disagreement is a
// clear load error. A save keeps the filename an environment was loaded
// from; a brand-new environment defaults to the demo's filename.
type fsEnvironmentsStore struct {
	fsProjectItemsStore[datatug.Environments, *datatug.Environment, datatug.Environment]
}

func (s fsEnvironmentsStore) legacyEnvFilePath(id string) string {
	return path.Join(s.dirPath, id, storage.EnvironmentSummaryFileName)
}

func (s fsEnvironmentsStore) demoEnvFilePath(id string) string {
	return path.Join(s.dirPath, id, storage.JsonFileName(id, storage.EnvFileSuffix))
}

func readEnvironmentFile(filePath string) (*datatug.Environment, error) {
	env := new(datatug.Environment)
	for _, p := range []string{filepath.Dir(filePath), filePath} {
		if st, e := os.Lstat(p); e == nil && st.Mode()&os.ModeSymlink != 0 {
			return nil, ErrEnvironmentRecoveryRequired
		}
	}
	if err := environmentReadJSONFile(filePath, true, env); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return env, nil
}

// loadOneEnvironment reads id from both filenames and reconciles them: the
// demo's filename wins when both exist and their content matches; a content
// mismatch is a clear error. Returns (nil, nil) when the environment exists
// in neither.
func (s fsEnvironmentsStore) loadOneEnvironment(id string) (*datatug.Environment, error) {
	demoPath, legacyPath := s.demoEnvFilePath(id), s.legacyEnvFilePath(id)
	demo, err := readEnvironmentFile(demoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load environment[%s] from %s: %w", id, demoPath, err)
	}
	legacy, err := readEnvironmentFile(legacyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load environment[%s] from %s: %w", id, legacyPath, err)
	}
	switch {
	case demo != nil && legacy != nil:
		if !reflect.DeepEqual(demo, legacy) {
			return nil, fmt.Errorf(
				"environment[%s] is stored in both %s and %s with different content; remove one",
				id, demoPath, legacyPath)
		}
		demo.SetID(id)
		return demo, nil
	case demo != nil:
		demo.SetID(id)
		return demo, nil
	case legacy != nil:
		legacy.SetID(id)
		return legacy, nil
	default:
		return nil, nil
	}
}

func (s fsEnvironmentsStore) loadEnvironment(_ context.Context, id string, o ...datatug.StoreOption) (*datatug.Environment, error) {
	_ = datatug.GetStoreOptions(o...)
	env, err := s.loadOneEnvironment(id)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, fmt.Errorf("failed to load environment[%s] from project: %w", id, os.ErrNotExist)
	}
	return env, nil
}

func (s fsEnvironmentsStore) loadEnvironments(_ context.Context, o ...datatug.StoreOption) (datatug.Environments, error) {
	_ = datatug.GetStoreOptions(o...)
	envs, err := s.listEnvironmentsFolder()
	if err != nil {
		return nil, err
	}
	project, err := loadProjectFileUnlocked(s.projectDir)
	if err != nil && !errors.Is(err, datatug.ErrProjectDoesNotExist) {
		return nil, err
	}
	order, _, err := datatug.ResolveEnvironmentOrder(envs.IDs(), project.EnvironmentOrder)
	if err != nil {
		return nil, err
	}
	sorted := make(datatug.Environments, 0, len(envs))
	for _, id := range order {
		sorted = append(sorted, envs.GetByID(id))
	}
	envs = sorted
	return filterVisibleProjectItems(s.projectDir, "environment", "", envs, o...)
}

// listEnvironmentsFolder reads every environment of the environments folder,
// archived ones included, in directory order.
func (s fsEnvironmentsStore) listEnvironmentsFolder() (datatug.Environments, error) {
	dirEntries, err := environmentReadDir(s.dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var envs datatug.Environments
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		env, err := s.loadOneEnvironment(de.Name())
		if err != nil {
			return nil, err
		}
		if env == nil {
			continue // a directory with neither environment file
		}
		envs = append(envs, env)
	}
	return envs, nil
}

func (s fsEnvironmentsStore) loadEnvironmentSummary(_ context.Context, id string) (*datatug.EnvironmentSummary, error) {
	env, err := s.loadOneEnvironment(id)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, fmt.Errorf("failed to load environment[%s] from project: %w", id, os.ErrNotExist)
	}
	summary, err := env.Summary()
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

// saveTarget mirrors the entities/boards/dbmodels stores' saveTarget: the
// demo's filename if it already exists (demo wins, same as
// loadOneEnvironment), else the legacy filename if that already exists
// (preserve the filename an environment was loaded from), else the demo's
// filename as the default for a brand-new environment.
func (s fsEnvironmentsStore) saveTarget(id string) (dirPath, fileName string) {
	dirPath = path.Join(s.dirPath, id)
	if _, err := os.Stat(s.demoEnvFilePath(id)); err == nil {
		return dirPath, storage.JsonFileName(id, storage.EnvFileSuffix)
	}
	if _, err := os.Stat(s.legacyEnvFilePath(id)); err == nil {
		return dirPath, storage.EnvironmentSummaryFileName
	}
	return dirPath, storage.JsonFileName(id, storage.EnvFileSuffix)
}

func (s fsEnvironmentsStore) saveEnvironment(_ context.Context, env *datatug.Environment) error {
	dirPath, fileName := s.saveTarget(env.ID)
	if err := saveJSONFile(s.projectDir, dirPath, fileName, env); err != nil {
		return fmt.Errorf("failed to save environment file: %w", err)
	}
	return nil
}

func (s fsEnvironmentsStore) saveEnvironments(ctx context.Context, envs datatug.Environments) error {
	return saveItems(s.dirPath, len(envs), func(i int) func() error {
		return func() error {
			return s.saveEnvironment(ctx, envs[i])
		}
	})
}

// DeleteEnvironment removes the whole per-environment directory: an
// environment is always directory-based (both filenames live inside
// environments/<id>/), so deleting one means removing that directory,
// whichever filename(s) it holds.
func (s fsEnvironmentsStore) deleteEnvironment(_ context.Context, id string) error {
	return plainfs.RemoveAll(s.projectDir, path.Join(s.dirPath, id))
}

func (s fsEnvironmentsStore) LoadEnvironment(ctx context.Context, id string, o ...datatug.StoreOption) (v *datatug.Environment, err error) {
	err = withEnvironmentStoreReadLock(ctx, s.projectDir, func(ctx context.Context) error { v, err = s.loadEnvironment(ctx, id, o...); return err })
	return
}
func (s fsEnvironmentsStore) LoadEnvironments(ctx context.Context, o ...datatug.StoreOption) (v datatug.Environments, err error) {
	err = withEnvironmentStoreReadLock(ctx, s.projectDir, func(ctx context.Context) error { v, err = s.loadEnvironments(ctx, o...); return err })
	return
}
func (s fsEnvironmentsStore) LoadEnvironmentSummary(ctx context.Context, id string) (v *datatug.EnvironmentSummary, err error) {
	err = withEnvironmentStoreReadLock(ctx, s.projectDir, func(ctx context.Context) error { v, err = s.loadEnvironmentSummary(ctx, id); return err })
	return
}

// SaveEnvironment, SaveEnvironments and DeleteEnvironment rebuild the project
// file's environments summary in the same locked write, so an added, removed
// or retitled environment is never missing from a project summary.
func (s fsEnvironmentsStore) SaveEnvironment(ctx context.Context, v *datatug.Environment) error {
	return withEnvironmentStoreLock(ctx, s.projectDir, func(ctx context.Context) error {
		return s.thenSyncProjectFile(s.saveEnvironment(ctx, v))
	})
}
func (s fsEnvironmentsStore) SaveEnvironments(ctx context.Context, v datatug.Environments) error {
	return withEnvironmentStoreLock(ctx, s.projectDir, func(ctx context.Context) error {
		return s.thenSyncProjectFile(s.saveEnvironments(ctx, v))
	})
}
func (s fsEnvironmentsStore) DeleteEnvironment(ctx context.Context, id string) error {
	return withEnvironmentStoreLock(ctx, s.projectDir, func(ctx context.Context) error {
		return s.thenSyncProjectFile(s.deleteEnvironment(ctx, id))
	})
}
func (s fsEnvironmentsStore) thenSyncProjectFile(err error) error {
	if err != nil {
		return err
	}
	if _, err = syncProjectFileEnvironments(s.projectDir); err != nil {
		return fmt.Errorf("failed to update the project file's environments summary: %w", err)
	}
	return nil
}
