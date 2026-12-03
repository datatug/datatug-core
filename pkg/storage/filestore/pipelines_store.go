package filestore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/datatug/datatug-core/internal/plainfs"
	"github.com/datatug/datatug-core/pkg/datatug"
	"github.com/datatug/datatug-core/pkg/storage"
)

var _ datatug.PipelinesStore = (*fsPipelinesStore)(nil)
var _ datatug.PipelinesStore = (*fsProjectStore)(nil)

func newFsPipelinesStore(projectPath string) fsPipelinesStore {
	return fsPipelinesStore{projectDir: projectPath}
}

// fsPipelinesStore keeps the OpenFlange files of a project as they are:
// `pipelines/<id>/pipeline.yaml` with the optional `OPENFLANGE.md` and
// `pipeline.layout.yaml` beside it, and `pipes/<id>/OPENFLANGE.md` with the
// pipe's implementation files.
//
// A project folder may have been cloned from someone else. Reads go through
// an os.Root of the project, so a link cannot lead a read out of it; writes go
// through plainfs, which refuses a link, and replace a file by a rename, so a
// reader never sees half of one.
type fsPipelinesStore struct {
	projectDir string
}

// pipelinesRename is os.Rename; a variable so that a test can observe that a
// failed write leaves the stored file as it was.
var pipelinesRename = os.Rename

var pipelinesTempSeq atomic.Uint64

// pathless is the cause of a file-system error without the absolute path the
// operating system put in front of it: an error of this store names a path
// inside the project only.
func pathless(err error) error {
	if cause := errors.Unwrap(err); cause != nil {
		return cause
	}
	return err
}

// writeFile replaces the file at rel (a `/` path inside the project) with data.
// The stage is a hidden sibling, which listings skip.
func (s fsPipelinesStore) writeFile(rel string, data []byte) error {
	full := filepath.Join(s.projectDir, filepath.FromSlash(rel))
	stage := filepath.Join(filepath.Dir(full), fmt.Sprintf(".%s.tmp-%d-%s-%d", filepath.Base(full), os.Getpid(),
		strconv.FormatInt(time.Now().UnixNano(), 36), pipelinesTempSeq.Add(1)))
	if err := plainfs.WriteFile(s.projectDir, stage, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return err
	}
	if err := pipelinesRename(stage, full); err != nil {
		_ = os.Remove(stage)
		return fmt.Errorf("failed to write %s: %w", rel, pathless(err))
	}
	return nil
}

// writeOptional writes a file that may be absent: nil leaves it, empty removes it.
func (s fsPipelinesStore) writeOptional(rel string, data []byte) error {
	if data == nil {
		return nil
	}
	if len(data) == 0 {
		return plainfs.Remove(s.projectDir, filepath.Join(s.projectDir, filepath.FromSlash(rel)))
	}
	return s.writeFile(rel, data)
}

// openRoot opens the project folder for reads. A project folder that is not
// there holds nothing.
func (s fsPipelinesStore) openRoot() (*os.Root, error) {
	root, err := os.OpenRoot(s.projectDir)
	if err != nil {
		return nil, fmt.Errorf("failed to open the project folder: %w", pathless(err))
	}
	return root, nil
}

// readFile reads the plain file at rel, at most limit bytes of it. Its errors
// name the path inside the project only.
func readRootFile(root *os.Root, rel string, limit int) ([]byte, error) {
	f, err := root.Open(rel)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", rel, pathless(err))
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", rel, pathless(err))
	}
	if len(data) > limit {
		return nil, fmt.Errorf("failed to read %s: larger than %d bytes", rel, limit)
	}
	return data, nil
}

// readOptional is readRootFile for a file that may be absent (nil).
func readOptional(root *os.Root, rel string) ([]byte, error) {
	data, err := readRootFile(root, rel, datatug.MaxPipelineFileSize)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func isPlainFile(root *os.Root, rel string) bool {
	info, err := root.Lstat(rel)
	return err == nil && info.Mode().IsRegular()
}

// itemIDs lists the folders of dir that are named like an id and hold the
// plain file marker, sorted.
func (s fsPipelinesStore) itemIDs(root *os.Root, dir, marker string) ([]string, error) {
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list %s: %w", dir, pathless(err))
	}
	var ids []string
	for _, entry := range entries { // fs.ReadDir sorts by name
		if entry.IsDir() && datatug.PipelineIDPattern.MatchString(entry.Name()) && isPlainFile(root, path.Join(dir, entry.Name(), marker)) {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}

func pipelineFile(id, name string) string { return path.Join(storage.PipelinesFolder, id, name) }

func (s fsPipelinesStore) LoadPipelineBriefs(_ context.Context) ([]datatug.PipelineBrief, error) {
	root, err := s.openRoot()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = root.Close() }()
	ids, err := s.itemIDs(root, storage.PipelinesFolder, datatug.PipelineFileName)
	if err != nil {
		return nil, err
	}
	briefs := make([]datatug.PipelineBrief, 0, len(ids))
	for _, id := range ids {
		briefs = append(briefs, datatug.PipelineBrief{
			ID:          id,
			HasManifest: isPlainFile(root, pipelineFile(id, datatug.PipeManifestFileName)),
			HasLayout:   isPlainFile(root, pipelineFile(id, datatug.PipelineLayoutFileName)),
		})
	}
	return briefs, nil
}

func (s fsPipelinesStore) LoadPipeline(_ context.Context, id string) (*datatug.PipelineDocument, error) {
	if err := datatug.ValidatePipelineID("pipeline", id); err != nil {
		return nil, err
	}
	root, err := s.openRoot()
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	doc := &datatug.PipelineDocument{ID: id}
	if doc.Pipeline, err = readRootFile(root, pipelineFile(id, datatug.PipelineFileName), datatug.MaxPipelineFileSize); err != nil {
		return nil, fmt.Errorf("failed to load pipeline[%s]: %w", id, err)
	}
	if doc.Manifest, err = readOptional(root, pipelineFile(id, datatug.PipeManifestFileName)); err != nil {
		return nil, fmt.Errorf("failed to load pipeline[%s]: %w", id, err)
	}
	if doc.Layout, err = readOptional(root, pipelineFile(id, datatug.PipelineLayoutFileName)); err != nil {
		return nil, fmt.Errorf("failed to load pipeline[%s]: %w", id, err)
	}
	return doc, nil
}

func (s fsPipelinesStore) SavePipeline(_ context.Context, pipeline *datatug.PipelineDocument) error {
	if pipeline == nil {
		return errors.New("pipeline is nil")
	}
	if err := pipeline.Validate(); err != nil {
		return err
	}
	if err := s.writeFile(pipelineFile(pipeline.ID, datatug.PipelineFileName), pipeline.Pipeline); err != nil {
		return fmt.Errorf("failed to save pipeline[%s]: %w", pipeline.ID, err)
	}
	if err := s.writeOptional(pipelineFile(pipeline.ID, datatug.PipeManifestFileName), pipeline.Manifest); err != nil {
		return fmt.Errorf("failed to save pipeline[%s]: %w", pipeline.ID, err)
	}
	if err := s.writeOptional(pipelineFile(pipeline.ID, datatug.PipelineLayoutFileName), pipeline.Layout); err != nil {
		return fmt.Errorf("failed to save pipeline[%s]: %w", pipeline.ID, err)
	}
	return nil
}

func (s fsPipelinesStore) SavePipelineLayout(ctx context.Context, id string, layout []byte) error {
	if len(layout) > datatug.MaxPipelineFileSize {
		return fmt.Errorf("pipeline %q: %s is larger than %d bytes", id, datatug.PipelineLayoutFileName, datatug.MaxPipelineFileSize)
	}
	if _, err := s.LoadPipeline(ctx, id); err != nil {
		return err
	}
	if layout == nil {
		layout = []byte{}
	}
	if err := s.writeOptional(pipelineFile(id, datatug.PipelineLayoutFileName), layout); err != nil {
		return fmt.Errorf("failed to save the layout of pipeline[%s]: %w", id, err)
	}
	return nil
}

func (s fsPipelinesStore) DeletePipeline(_ context.Context, id string) error {
	if err := datatug.ValidatePipelineID("pipeline", id); err != nil {
		return err
	}
	return plainfs.RemoveAll(s.projectDir, filepath.Join(s.projectDir, storage.PipelinesFolder, id))
}

// pipeFilePaths lists the files of a pipe that have a path a document can
// hold, sorted. Hidden entries, links and anything that is not a plain file
// are not part of the pipe.
func pipeFilePaths(root *os.Root, id string) ([]string, error) {
	dir := path.Join(storage.PipesFolder, id)
	var paths []string
	err := fs.WalkDir(root.FS(), dir, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := p[min(len(dir)+1, len(p)):]
		if rel == "" {
			return nil
		}
		if datatug.ValidatePipeFilePath(rel) != nil {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list %s: %w", dir, pathless(err))
	}
	sort.Strings(paths)
	return paths, nil
}

func (s fsPipelinesStore) LoadPipeBriefs(_ context.Context) ([]datatug.PipeBrief, error) {
	root, err := s.openRoot()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = root.Close() }()
	ids, err := s.itemIDs(root, storage.PipesFolder, datatug.PipeManifestFileName)
	if err != nil {
		return nil, err
	}
	briefs := make([]datatug.PipeBrief, 0, len(ids))
	for _, id := range ids {
		files, err := pipeFilePaths(root, id)
		if err != nil {
			return nil, err
		}
		briefs = append(briefs, datatug.PipeBrief{ID: id, Files: files})
	}
	return briefs, nil
}

func (s fsPipelinesStore) LoadPipe(_ context.Context, id string) (*datatug.PipeDocument, error) {
	if err := datatug.ValidatePipelineID("pipe", id); err != nil {
		return nil, err
	}
	root, err := s.openRoot()
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if !isPlainFile(root, path.Join(storage.PipesFolder, id, datatug.PipeManifestFileName)) {
		return nil, fmt.Errorf("failed to load pipe[%s]: %w", id, fs.ErrNotExist)
	}
	paths, err := pipeFilePaths(root, id)
	if err != nil {
		return nil, err
	}
	if len(paths) > datatug.MaxPipeFiles {
		return nil, fmt.Errorf("failed to load pipe[%s]: more than %d files", id, datatug.MaxPipeFiles)
	}
	doc := &datatug.PipeDocument{ID: id, Files: make([]datatug.PipeFile, 0, len(paths))}
	total := 0
	for _, p := range paths {
		content, err := readRootFile(root, path.Join(storage.PipesFolder, id, p), datatug.MaxPipelineFileSize)
		if err != nil {
			return nil, fmt.Errorf("failed to load pipe[%s]: %w", id, err)
		}
		if total += len(content); total > datatug.MaxPipeSize {
			return nil, fmt.Errorf("failed to load pipe[%s]: its files are larger than %d bytes together", id, datatug.MaxPipeSize)
		}
		doc.Files = append(doc.Files, datatug.PipeFile{Path: p, Content: content})
	}
	return doc, nil
}

func (s fsPipelinesStore) SavePipe(_ context.Context, pipe *datatug.PipeDocument) error {
	if pipe == nil {
		return errors.New("pipe is nil")
	}
	if err := pipe.Validate(); err != nil {
		return err
	}
	dir := path.Join(storage.PipesFolder, pipe.ID)
	for _, f := range pipe.Files {
		if err := s.writeFile(path.Join(dir, f.Path), f.Content); err != nil {
			return fmt.Errorf("failed to save pipe[%s]: %w", pipe.ID, err)
		}
	}
	root, err := s.openRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	stored, err := pipeFilePaths(root, pipe.ID)
	if err != nil {
		return err
	}
	for _, p := range stored {
		if _, kept := pipe.File(p); kept {
			continue
		}
		if err := plainfs.Remove(s.projectDir, filepath.Join(s.projectDir, filepath.FromSlash(path.Join(dir, p)))); err != nil {
			return fmt.Errorf("failed to save pipe[%s]: %w", pipe.ID, err)
		}
	}
	return nil
}

func (s fsPipelinesStore) DeletePipe(_ context.Context, id string) error {
	if err := datatug.ValidatePipelineID("pipe", id); err != nil {
		return err
	}
	return plainfs.RemoveAll(s.projectDir, filepath.Join(s.projectDir, storage.PipesFolder, id))
}
