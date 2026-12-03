package filestore

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/datatug/datatug-core/internal/plainfs"
	"github.com/datatug/datatug-core/pkg/datatug"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPipelineYAML = "spec: openflange.org/pipeline/v0.1\nnodes:\n  lowercase:\n    pipe: ./pipes/lowercase\n"

func newPipelinesTestStore(t *testing.T) (fsPipelinesStore, string) {
	t.Helper()
	dir := t.TempDir()
	return newFsPipelinesStore(dir), dir
}

func writeProjectFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o777))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
}

func TestProjectStoreIsPipelinesStore(t *testing.T) {
	var store datatug.ProjectStore = newFsProjectStore("p", t.TempDir())
	_, ok := store.(datatug.PipelinesStore)
	assert.True(t, ok)
}

func TestFsPipelinesStore_PipelineRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)

	briefs, err := store.LoadPipelineBriefs(ctx)
	require.NoError(t, err)
	assert.Empty(t, briefs)

	require.NoError(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "b-flow", Pipeline: []byte(testPipelineYAML)}))
	require.NoError(t, store.SavePipeline(ctx, &datatug.PipelineDocument{
		ID: "a-flow", Pipeline: []byte(testPipelineYAML), Manifest: []byte("---\nid: a-flow\n---\n"), Layout: []byte("spec: openflange.org/layout/v0.1\n"),
	}))
	// Not pipelines: a file, a folder without pipeline.yaml, a folder that is not named like an id.
	writeProjectFile(t, dir, "pipelines/README.md", "x")
	writeProjectFile(t, dir, "pipelines/empty/notes.txt", "x")
	writeProjectFile(t, dir, "pipelines/Not_An_Id/pipeline.yaml", "x")

	briefs, err = store.LoadPipelineBriefs(ctx)
	require.NoError(t, err)
	assert.Equal(t, []datatug.PipelineBrief{{ID: "a-flow", HasManifest: true, HasLayout: true}, {ID: "b-flow"}}, briefs)

	doc, err := store.LoadPipeline(ctx, "a-flow")
	require.NoError(t, err)
	assert.Equal(t, testPipelineYAML, string(doc.Pipeline), "stored byte for byte")
	assert.Equal(t, "---\nid: a-flow\n---\n", string(doc.Manifest))
	assert.Equal(t, "spec: openflange.org/layout/v0.1\n", string(doc.Layout))

	doc, err = store.LoadPipeline(ctx, "b-flow")
	require.NoError(t, err)
	assert.Nil(t, doc.Manifest)
	assert.Nil(t, doc.Layout)

	// nil leaves an optional file, empty removes it.
	require.NoError(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "a-flow", Pipeline: []byte(testPipelineYAML + "# edited\n"), Manifest: []byte{}}))
	doc, err = store.LoadPipeline(ctx, "a-flow")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(string(doc.Pipeline), "# edited\n"))
	assert.Nil(t, doc.Manifest)
	assert.NotNil(t, doc.Layout)

	// No stage file is left behind.
	entries, err := os.ReadDir(filepath.Join(dir, "pipelines", "a-flow"))
	require.NoError(t, err)
	for _, entry := range entries {
		assert.False(t, strings.HasPrefix(entry.Name(), "."), entry.Name())
	}

	require.NoError(t, store.SavePipelineLayout(ctx, "a-flow", []byte("spec: openflange.org/layout/v0.1\nnodes: {}\n")))
	doc, err = store.LoadPipeline(ctx, "a-flow")
	require.NoError(t, err)
	assert.Contains(t, string(doc.Layout), "nodes: {}")
	require.NoError(t, store.SavePipelineLayout(ctx, "a-flow", nil))
	doc, err = store.LoadPipeline(ctx, "a-flow")
	require.NoError(t, err)
	assert.Nil(t, doc.Layout)

	require.NoError(t, store.DeletePipeline(ctx, "a-flow"))
	require.NoError(t, store.DeletePipeline(ctx, "a-flow"), "deleting what is not there is not an error")
	_, err = store.LoadPipeline(ctx, "a-flow")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	assert.NotContains(t, err.Error(), dir, "an error names a path inside the project only")
}

func TestFsPipelinesStore_PipelineErrors(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)

	assert.ErrorContains(t, store.SavePipeline(ctx, nil), "pipeline is nil")
	assert.ErrorContains(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "../x", Pipeline: []byte("a: b")}), "invalid pipeline id")
	_, err := store.LoadPipeline(ctx, "../x")
	assert.ErrorContains(t, err, "invalid pipeline id")
	assert.ErrorContains(t, store.DeletePipeline(ctx, "a/b"), "invalid pipeline id")
	assert.ErrorContains(t, store.SavePipelineLayout(ctx, "p", make([]byte, datatug.MaxPipelineFileSize+1)), "is larger than")
	assert.ErrorIs(t, store.SavePipelineLayout(ctx, "missing", []byte("x")), fs.ErrNotExist)

	// A stored file that is too large, or is a folder, is refused.
	writeProjectFile(t, dir, "pipelines/big/pipeline.yaml", strings.Repeat("#", datatug.MaxPipelineFileSize+1))
	_, err = store.LoadPipeline(ctx, "big")
	assert.ErrorContains(t, err, "larger than")
	writeProjectFile(t, dir, "pipelines/odd/pipeline.yaml", "a: b\n")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines", "odd", "OPENFLANGE.md"), 0o777))
	_, err = store.LoadPipeline(ctx, "odd")
	assert.ErrorContains(t, err, "failed to load pipeline[odd]")
	require.NoError(t, os.Remove(filepath.Join(dir, "pipelines", "odd", "OPENFLANGE.md")))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines", "odd", "pipeline.layout.yaml"), 0o777))
	_, err = store.LoadPipeline(ctx, "odd")
	assert.ErrorContains(t, err, "failed to load pipeline[odd]")

	// Writes over a folder fail and leave no stage file.
	doc := &datatug.PipelineDocument{ID: "odd", Pipeline: []byte("a: b\n"), Layout: []byte("x: 1\n")}
	assert.ErrorContains(t, store.SavePipeline(ctx, doc), "failed to save pipeline[odd]")
	assert.ErrorIs(t, store.SavePipelineLayout(ctx, "big2", []byte("x")), fs.ErrNotExist)
	writeProjectFile(t, dir, "pipelines/odd2/pipeline.yaml", "a: b\n")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines", "odd2", "pipeline.layout.yaml", "sub"), 0o777))
	_, err = store.LoadPipeline(ctx, "odd2")
	require.Error(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines", "dirs", "pipeline.yaml"), 0o777))
	assert.ErrorContains(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "dirs", Pipeline: []byte("a: b\n")}), "failed to save pipeline[dirs]")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines", "mdir", "OPENFLANGE.md"), 0o777))
	assert.ErrorContains(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "mdir", Pipeline: []byte("a: b\n"), Manifest: []byte("m")}), "failed to save pipeline[mdir]")
	entries, err := os.ReadDir(filepath.Join(dir, "pipelines", "dirs"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "the stage file is removed when the rename fails")
}

func TestFsPipelinesStore_LayoutWriteFailure(t *testing.T) {
	ctx := context.Background()
	store, _ := newPipelinesTestStore(t)
	require.NoError(t, store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "p", Pipeline: []byte("a: b\n")}))
	failure := errors.New("disk full")
	pipelinesRename = func(string, string) error { return failure }
	t.Cleanup(func() { pipelinesRename = os.Rename })
	err := store.SavePipelineLayout(ctx, "p", []byte("x: 1\n"))
	assert.ErrorIs(t, err, failure)
	assert.ErrorContains(t, err, "failed to save the layout of pipeline[p]")
}

func TestFsPipelinesStore_MissingProjectFolder(t *testing.T) {
	ctx := context.Background()
	store := newFsPipelinesStore(filepath.Join(t.TempDir(), "absent"))
	pipelines, err := store.LoadPipelineBriefs(ctx)
	require.NoError(t, err)
	assert.Empty(t, pipelines)
	pipes, err := store.LoadPipeBriefs(ctx)
	require.NoError(t, err)
	assert.Empty(t, pipes)
	_, err = store.LoadPipeline(ctx, "p")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = store.LoadPipe(ctx, "p")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFsPipelinesStore_ProjectFolderIsAFile(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	store := newFsPipelinesStore(file)
	_, err := store.LoadPipelineBriefs(ctx)
	assert.ErrorContains(t, err, "failed to open the project folder")
	_, err = store.LoadPipeBriefs(ctx)
	assert.ErrorContains(t, err, "failed to open the project folder")
}

func TestFsPipelinesStore_ListFolderIsAFile(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)
	writeProjectFile(t, dir, "pipelines", "not a folder")
	writeProjectFile(t, dir, "pipes", "not a folder")
	_, err := store.LoadPipelineBriefs(ctx)
	assert.ErrorContains(t, err, "failed to list pipelines")
	_, err = store.LoadPipeBriefs(ctx)
	assert.ErrorContains(t, err, "failed to list pipes")
}

func testPipe(id string) *datatug.PipeDocument {
	return &datatug.PipeDocument{ID: id, Files: []datatug.PipeFile{
		{Path: datatug.PipeManifestFileName, Content: []byte("---\nid: " + id + "\n---\n# " + id + "\n")},
		{Path: "mask.star", Content: []byte("def run(): pass\n")},
		{Path: "tests/mask.test.yaml", Content: []byte("spec: openflange.org/test/v0.1\n")},
	}}
}

func TestFsPipelinesStore_PipeRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)

	require.NoError(t, store.SavePipe(ctx, testPipe("mask-email")))
	require.NoError(t, store.SavePipe(ctx, &datatug.PipeDocument{ID: "lowercase", Files: []datatug.PipeFile{{Path: datatug.PipeManifestFileName, Content: []byte("m")}}}))
	// Not part of a pipe: hidden entries and folders with names a document cannot hold.
	writeProjectFile(t, dir, "pipes/mask-email/.DS_Store", "x")
	writeProjectFile(t, dir, "pipes/mask-email/.cache/blob", "x")
	writeProjectFile(t, dir, "pipes/no-manifest/readme.txt", "x")

	briefs, err := store.LoadPipeBriefs(ctx)
	require.NoError(t, err)
	assert.Equal(t, []datatug.PipeBrief{
		{ID: "lowercase", Files: []string{"OPENFLANGE.md"}},
		{ID: "mask-email", Files: []string{"OPENFLANGE.md", "mask.star", "tests/mask.test.yaml"}},
	}, briefs)

	pipe, err := store.LoadPipe(ctx, "mask-email")
	require.NoError(t, err)
	assert.Equal(t, testPipe("mask-email"), pipe)

	// Saving again removes the files the document no longer holds, and only those.
	smaller := testPipe("mask-email")
	smaller.Files = smaller.Files[:2]
	require.NoError(t, store.SavePipe(ctx, smaller))
	pipe, err = store.LoadPipe(ctx, "mask-email")
	require.NoError(t, err)
	assert.Equal(t, smaller, pipe)
	assert.FileExists(t, filepath.Join(dir, "pipes", "mask-email", ".DS_Store"))

	require.NoError(t, store.DeletePipe(ctx, "mask-email"))
	_, err = store.LoadPipe(ctx, "mask-email")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFsPipelinesStore_PipeErrors(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)

	assert.ErrorContains(t, store.SavePipe(ctx, nil), "pipe is nil")
	assert.ErrorContains(t, store.SavePipe(ctx, &datatug.PipeDocument{ID: "X"}), "invalid pipe id")
	_, err := store.LoadPipe(ctx, "X")
	assert.ErrorContains(t, err, "invalid pipe id")
	assert.ErrorContains(t, store.DeletePipe(ctx, "X"), "invalid pipe id")

	// A stored file that is too large.
	writeProjectFile(t, dir, "pipes/big/OPENFLANGE.md", "m")
	writeProjectFile(t, dir, "pipes/big/blob.bin", strings.Repeat("#", datatug.MaxPipelineFileSize+1))
	_, err = store.LoadPipe(ctx, "big")
	assert.ErrorContains(t, err, "larger than")

	// Too many files, and too large together.
	writeProjectFile(t, dir, "pipes/many/OPENFLANGE.md", "m")
	for i := 0; i <= datatug.MaxPipeFiles; i++ {
		writeProjectFile(t, dir, "pipes/many/f"+strings.Repeat("x", i%7)+"-"+string(rune('a'+i%26))+string(rune('a'+i/26)), "x")
	}
	_, err = store.LoadPipe(ctx, "many")
	assert.ErrorContains(t, err, "more than 256 files")
	writeProjectFile(t, dir, "pipes/heavy/OPENFLANGE.md", "m")
	for i := 0; i < datatug.MaxPipeSize/datatug.MaxPipelineFileSize; i++ {
		writeProjectFile(t, dir, "pipes/heavy/f"+string(rune('a'+i)), strings.Repeat("#", datatug.MaxPipelineFileSize))
	}
	_, err = store.LoadPipe(ctx, "heavy")
	assert.ErrorContains(t, err, "larger than 16777216 bytes together")

	// A write over a folder fails.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipes", "dirs", "mask.star"), 0o777))
	assert.ErrorContains(t, store.SavePipe(ctx, testPipe("dirs")), "failed to save pipe[dirs]")
}

func TestFsPipelinesStore_Links(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "OPENFLANGE.md"), []byte("m"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "pipeline.yaml"), []byte("a: b\n"), 0o644))

	// A pipeline folder that is a link out of the project: not listed, not read, not written.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipelines"), 0o777))
	if err := os.Symlink(outside, filepath.Join(dir, "pipelines", "linked")); err != nil {
		t.Skip("links are not available:", err)
	}
	briefs, err := store.LoadPipelineBriefs(ctx)
	require.NoError(t, err)
	assert.Empty(t, briefs)
	_, err = store.LoadPipeline(ctx, "linked")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), outside)
	err = store.SavePipeline(ctx, &datatug.PipelineDocument{ID: "linked", Pipeline: []byte("changed: true\n")})
	assert.ErrorIs(t, err, plainfs.ErrNotPlain)
	data, err := os.ReadFile(filepath.Join(outside, "pipeline.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "a: b\n", string(data), "nothing was written through the link")

	// A file of a pipe that is a link is not part of the pipe.
	require.NoError(t, store.SavePipe(ctx, testPipe("mask-email")))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "pipes", "mask-email", "leak.txt")))
	pipe, err := store.LoadPipe(ctx, "mask-email")
	require.NoError(t, err)
	_, found := pipe.File("leak.txt")
	assert.False(t, found)

	// A manifest that is a link does not make a pipe.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pipes", "fake"), 0o777))
	require.NoError(t, os.Symlink(filepath.Join(outside, "OPENFLANGE.md"), filepath.Join(dir, "pipes", "fake", "OPENFLANGE.md")))
	_, err = store.LoadPipe(ctx, "fake")
	assert.ErrorIs(t, err, fs.ErrNotExist)

	// Saving a pipe whose stale file sits behind a folder that became a link is refused.
	require.NoError(t, store.SavePipe(ctx, testPipe("stale")))
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "pipes", "stale", "tests")))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "pipes", "stale", "tests")))
	smaller := testPipe("stale")
	smaller.Files = smaller.Files[:2]
	require.NoError(t, store.SavePipe(ctx, smaller), "a linked folder holds no files of the pipe")
}

func TestFsPipelinesStore_SavePipeFailures(t *testing.T) {
	ctx := context.Background()
	store, dir := newPipelinesTestStore(t)
	require.NoError(t, store.SavePipe(ctx, testPipe("p")))

	// The stale file cannot be removed: its folder is not writable.
	testsDir := filepath.Join(dir, "pipes", "p", "tests")
	require.NoError(t, os.Chmod(testsDir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(testsDir, 0o777) })
	smaller := testPipe("p")
	smaller.Files = smaller.Files[:2]
	if err := store.SavePipe(ctx, smaller); err != nil {
		assert.ErrorContains(t, err, "failed to save pipe[p]")
	} else {
		t.Log("running as a user that ignores folder permissions")
	}
	require.NoError(t, os.Chmod(testsDir, 0o777))

	// The pipe folder cannot be listed.
	require.NoError(t, os.Chmod(testsDir, 0o000))
	_, err := store.LoadPipe(ctx, "p")
	if err != nil {
		assert.ErrorContains(t, err, "failed to list pipes/p")
		_, err = store.LoadPipeBriefs(ctx)
		assert.ErrorContains(t, err, "failed to list pipes/p")
		assert.ErrorContains(t, store.SavePipe(ctx, smaller), "failed to list pipes/p")
	}
	require.NoError(t, os.Chmod(testsDir, 0o777))

	// The project folder disappears between the write and the listing.
	pipelinesRename = func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		return os.Rename(dir, dir+"-moved")
	}
	t.Cleanup(func() { pipelinesRename = os.Rename })
	one := &datatug.PipeDocument{ID: "q", Files: []datatug.PipeFile{{Path: datatug.PipeManifestFileName, Content: []byte("m")}}}
	assert.ErrorContains(t, store.SavePipe(ctx, one), "failed to open the project folder")
}

func TestPathless(t *testing.T) {
	plain := errors.New("plain")
	assert.Same(t, plain, pathless(plain))
	assert.Equal(t, fs.ErrNotExist, pathless(&fs.PathError{Op: "open", Path: "/abs", Err: fs.ErrNotExist}))
}
