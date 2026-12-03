package datatug

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePipelineID(t *testing.T) {
	for _, id := range []string{"a", "customer-analysis", "0abc", strings.Repeat("a", 64)} {
		assert.NoError(t, ValidatePipelineID("pipeline", id), id)
	}
	for _, id := range []string{"", "-a", "A", "a.b", "a/b", "..", "a_b", strings.Repeat("a", 65), "a b"} {
		err := ValidatePipelineID("pipe", id)
		require.Error(t, err, id)
		assert.Contains(t, err.Error(), "invalid pipe id")
	}
}

func TestPipelineDocument_Validate(t *testing.T) {
	valid := PipelineDocument{ID: "p1", Pipeline: []byte("spec: openflange.org/pipeline/v0.1\nnodes: {}\n")}
	require.NoError(t, valid.Validate())

	bad := valid
	bad.ID = "../x"
	assert.ErrorContains(t, bad.Validate(), "invalid pipeline id")

	bad = valid
	bad.Pipeline = []byte(" \n")
	assert.ErrorContains(t, bad.Validate(), "pipeline.yaml is empty")

	bad = valid
	bad.Layout = make([]byte, MaxPipelineFileSize+1)
	assert.ErrorContains(t, bad.Validate(), "pipeline.layout.yaml is larger")

	bad = valid
	bad.Pipeline = []byte("spec: x\nlayout:\n  a: {x: 1}\n")
	assert.ErrorContains(t, bad.Validate(), "must not hold layout")
}

func TestValidatePipelineHasNoLayout(t *testing.T) {
	assert.NoError(t, ValidatePipelineHasNoLayout([]byte("nodes:\n  layout: {pipe: std:map}\n")), "a node may be named layout")
	assert.NoError(t, ValidatePipelineHasNoLayout([]byte("- not\n- a mapping\n")), "left to the runner")
	assert.NoError(t, ValidatePipelineHasNoLayout([]byte("{unclosed")), "left to the runner")
	assert.Error(t, ValidatePipelineHasNoLayout([]byte("layout: {}\n")))
}

func TestValidatePipeFilePath(t *testing.T) {
	for _, p := range []string{"OPENFLANGE.md", "mask.star", "tests/mask-email.test.yaml", "a/b/c/d/e/f/g/h", "_private/x.py", "My File.txt"} {
		assert.NoError(t, ValidatePipeFilePath(p), p)
	}
	for _, p := range []string{
		"", "/abs", "../up", "a/../b", "./a", "a//b", "a/", ".git/config", ".hidden", `a\b`, "a\x00b", "C:/x", "a/b:c",
		"a/b/c/d/e/f/g/h/i", "trailing.", "trailing ", strings.Repeat("a", 256),
	} {
		assert.Error(t, ValidatePipeFilePath(p), "%q", p)
	}
}

func TestPipeDocument_Validate(t *testing.T) {
	manifest := PipeFile{Path: PipeManifestFileName, Content: []byte("---\nid: p\n---\n")}
	valid := PipeDocument{ID: "p", Files: []PipeFile{manifest, {Path: "mask.star", Content: []byte("x")}}}
	require.NoError(t, valid.Validate())
	content, found := valid.File("mask.star")
	assert.True(t, found)
	assert.Equal(t, "x", string(content))
	_, found = valid.File("nope")
	assert.False(t, found)

	assert.ErrorContains(t, PipeDocument{ID: "P"}.Validate(), "invalid pipe id")
	assert.ErrorContains(t, PipeDocument{ID: "p"}.Validate(), "OPENFLANGE.md is missing or empty")
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: []PipeFile{{Path: PipeManifestFileName, Content: []byte(" ")}}}.Validate(), "missing or empty")
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: make([]PipeFile, MaxPipeFiles+1)}.Validate(), "more than")
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: []PipeFile{manifest, {Path: "../x"}}}.Validate(), "invalid file path")
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: []PipeFile{manifest, {Path: "A.txt"}, {Path: "a.txt"}}}.Validate(), "duplicate file")
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: []PipeFile{manifest, {Path: "big", Content: make([]byte, MaxPipelineFileSize+1)}}}.Validate(), "is larger than")

	files := []PipeFile{manifest}
	for i := 0; i < MaxPipeSize/MaxPipelineFileSize; i++ {
		files = append(files, PipeFile{Path: "f" + string(rune('a'+i)), Content: make([]byte, MaxPipelineFileSize)})
	}
	assert.ErrorContains(t, PipeDocument{ID: "p", Files: files}.Validate(), "larger than 16777216 bytes together")
}
