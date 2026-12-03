package datatug

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// OpenFlange pipes and pipelines are stored in a project as the canonical
// OpenFlange files, byte for byte: DataTug adds no format of its own. This
// package therefore knows their names, their sizes and where they may be
// written, and nothing of what they mean; parsing and validation belong to the
// OpenFlange runner that reads them.
const (
	// PipeManifestFileName is the manifest of a pipe, and the optional
	// manifest of a pipeline.
	PipeManifestFileName = "OPENFLANGE.md"
	// PipelineFileName is the executable graph of a pipeline.
	PipelineFileName = "pipeline.yaml"
	// PipelineLayoutFileName is the designer's layout of a pipeline. Layout is
	// kept in this file only, never in the pipeline file.
	PipelineLayoutFileName = "pipeline.layout.yaml"

	// MaxPipelineFileSize bounds each file of a pipeline and each file of a pipe.
	MaxPipelineFileSize = 2 << 20
	// MaxPipeFiles bounds the files of one pipe.
	MaxPipeFiles = 256
	// MaxPipeSize bounds the files of one pipe together.
	MaxPipeSize = 16 << 20
	// maxPipeFilePathLength and maxPipeFilePathDepth bound the path of a file
	// inside a pipe.
	maxPipeFilePathLength = 255
	maxPipeFilePathDepth  = 8
)

// PipelineIDPattern is the shape of the id of a project pipe or pipeline: the
// OpenFlange pipe id. The id is also the name of the item's folder, so it
// never holds a path separator or a dot.
var PipelineIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ValidatePipelineID reports an id that cannot name a pipe or a pipeline.
func ValidatePipelineID(kind, id string) error {
	if !PipelineIDPattern.MatchString(id) {
		return fmt.Errorf("invalid %s id %q: must match %s", kind, id, PipelineIDPattern)
	}
	return nil
}

// PipelineBrief is a pipeline in a listing.
type PipelineBrief struct {
	ID          string `json:"id"`
	HasManifest bool   `json:"hasManifest,omitempty"`
	HasLayout   bool   `json:"hasLayout,omitempty"`
}

// PipelineDocument is the files of one pipeline.
type PipelineDocument struct {
	ID string
	// Pipeline is the content of pipeline.yaml. Required.
	Pipeline []byte
	// Manifest is the content of the optional OPENFLANGE.md.
	Manifest []byte
	// Layout is the content of the optional pipeline.layout.yaml.
	Layout []byte
}

// Validate checks the id, the sizes, and that the pipeline file keeps no
// layout: a top-level `layout` key belongs in the layout file.
func (d PipelineDocument) Validate() error {
	if err := ValidatePipelineID("pipeline", d.ID); err != nil {
		return err
	}
	if len(bytes.TrimSpace(d.Pipeline)) == 0 {
		return fmt.Errorf("pipeline %q: %s is empty", d.ID, PipelineFileName)
	}
	for name, content := range map[string][]byte{PipelineFileName: d.Pipeline, PipeManifestFileName: d.Manifest, PipelineLayoutFileName: d.Layout} {
		if len(content) > MaxPipelineFileSize {
			return fmt.Errorf("pipeline %q: %s is larger than %d bytes", d.ID, name, MaxPipelineFileSize)
		}
	}
	return ValidatePipelineHasNoLayout(d.Pipeline)
}

// ValidatePipelineHasNoLayout refuses a pipeline file with a top-level
// `layout` key. A file that is not a YAML mapping is left to the runner,
// which reports it with a location.
func ValidatePipelineHasNoLayout(pipeline []byte) error {
	var top map[string]yaml.Node
	if err := yaml.Unmarshal(pipeline, &top); err != nil {
		return nil
	}
	if _, found := top["layout"]; found {
		return fmt.Errorf("%s must not hold layout: move the `layout` key to %s", PipelineFileName, PipelineLayoutFileName)
	}
	return nil
}

// PipeBrief is a project pipe in a listing.
type PipeBrief struct {
	ID string `json:"id"`
	// Files are the paths of the pipe's files, relative to its folder, sorted.
	Files []string `json:"files"`
}

// PipeFile is one file of a pipe: Path is relative to the pipe's folder and
// uses `/`.
type PipeFile struct {
	Path    string
	Content []byte
}

// PipeDocument is the files of one project pipe: its manifest and the
// implementation files it names.
type PipeDocument struct {
	ID    string
	Files []PipeFile
}

// File returns the content of the named file.
func (d PipeDocument) File(path string) ([]byte, bool) {
	for _, f := range d.Files {
		if f.Path == path {
			return f.Content, true
		}
	}
	return nil, false
}

// Validate checks the id, that the manifest is there, and every path and size.
func (d PipeDocument) Validate() error {
	if err := ValidatePipelineID("pipe", d.ID); err != nil {
		return err
	}
	if len(d.Files) > MaxPipeFiles {
		return fmt.Errorf("pipe %q: more than %d files", d.ID, MaxPipeFiles)
	}
	if manifest, found := d.File(PipeManifestFileName); !found || len(bytes.TrimSpace(manifest)) == 0 {
		return fmt.Errorf("pipe %q: %s is missing or empty", d.ID, PipeManifestFileName)
	}
	seen := make(map[string]bool, len(d.Files))
	total := 0
	for _, f := range d.Files {
		if err := ValidatePipeFilePath(f.Path); err != nil {
			return fmt.Errorf("pipe %q: %w", d.ID, err)
		}
		// Two paths that differ only by case are one file on some file systems.
		key := strings.ToLower(f.Path)
		if seen[key] {
			return fmt.Errorf("pipe %q: duplicate file %q", d.ID, f.Path)
		}
		seen[key] = true
		if len(f.Content) > MaxPipelineFileSize {
			return fmt.Errorf("pipe %q: file %q is larger than %d bytes", d.ID, f.Path, MaxPipelineFileSize)
		}
		total += len(f.Content)
	}
	if total > MaxPipeSize {
		return fmt.Errorf("pipe %q: its files are larger than %d bytes together", d.ID, MaxPipeSize)
	}
	return nil
}

// pipeFileSegment is one folder or file name inside a pipe: it starts with a
// letter, a digit or `_`, so it is never `.`, `..` or a hidden entry.
var pipeFileSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._ -]*$`)

// ValidatePipeFilePath reports a path that may not be written inside a pipe's
// folder: it must be relative, use `/`, and stay inside the folder.
func ValidatePipeFilePath(p string) error {
	if p == "" || len(p) > maxPipeFilePathLength {
		return fmt.Errorf("invalid file path %q: must hold 1 to %d characters", p, maxPipeFilePathLength)
	}
	segments := strings.Split(p, "/")
	if len(segments) > maxPipeFilePathDepth {
		return fmt.Errorf("invalid file path %q: deeper than %d folders", p, maxPipeFilePathDepth)
	}
	for _, segment := range segments {
		if !pipeFileSegment.MatchString(segment) || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
			return fmt.Errorf("invalid file path %q: every name must match %s and not end with a dot or a space", p, pipeFileSegment)
		}
	}
	return nil
}

// PipelinesStore reads and writes the OpenFlange pipes (`pipes/<id>/`) and
// pipelines (`pipelines/<id>/`) of a project. It is an optional interface of a
// project store: a caller asks for it with a type assertion, and a store that
// keeps no pipelines does not implement it.
type PipelinesStore interface {
	// LoadPipelineBriefs lists the pipelines, sorted by id.
	LoadPipelineBriefs(ctx context.Context) ([]PipelineBrief, error)
	// LoadPipeline reads one pipeline; a pipeline that is not there is an
	// error that wraps os.ErrNotExist.
	LoadPipeline(ctx context.Context, id string) (*PipelineDocument, error)
	// SavePipeline writes the pipeline file, and the manifest and the layout
	// when they are given: nil leaves the stored file as it is, and an empty,
	// non-nil content removes it.
	SavePipeline(ctx context.Context, pipeline *PipelineDocument) error
	// SavePipelineLayout writes only the layout of a pipeline that exists;
	// an empty layout removes the file.
	SavePipelineLayout(ctx context.Context, id string, layout []byte) error
	DeletePipeline(ctx context.Context, id string) error

	// LoadPipeBriefs lists the project's own pipes, sorted by id.
	LoadPipeBriefs(ctx context.Context) ([]PipeBrief, error)
	// LoadPipe reads one pipe with its files; a pipe that is not there is an
	// error that wraps os.ErrNotExist.
	LoadPipe(ctx context.Context, id string) (*PipeDocument, error)
	// SavePipe writes the pipe's files and removes the stored files that the
	// document no longer holds.
	SavePipe(ctx context.Context, pipe *PipeDocument) error
	DeletePipe(ctx context.Context, id string) error
}
