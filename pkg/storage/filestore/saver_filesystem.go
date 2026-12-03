package filestore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path"

	"github.com/datatug/datatug-core/internal/jsonlayout"
	"github.com/datatug/datatug-core/internal/plainfs"
	"github.com/datatug/datatug-core/pkg/parallel"
)

//// fileSystemSaver saves or updates DataTug project
//type fileSystemSaver struct {
//	// pathByID map[string]string
//	projFileMutex *sync.Mutex
//	projDirPath   string
//	readmeEncoder models.ReadmeEncoder
//}
//
//// newSaver creates a new project saver
//func newSaver(projDirPath string, readmeEncoder models.ReadmeEncoder) fileSystemSaver {
//	return fileSystemSaver{
//		projDirPath:   projDirPath,
//		readmeEncoder: readmeEncoder,
//		projFileMutex: new(sync.Mutex),
//	}
//}

// saveJSONFile writes v as indented JSON to dirPath/fileName, making the
// folders above it. Both must be inside projectDir, and the write goes only
// through plain files and plain folders: a link, in the file's place or in a
// folder above it, is refused (see internal/plainfs). It returns the error of
// the create, of the encode and of the close.
//
// Project files live in Git repositories, so a file that already holds the
// same value (whatever its layout) is not written, and a file that changes
// keeps its indentation; a new file is indented with tabs.
func saveJSONFile(projectDir, dirPath, fileName string, v interface{ Validate() error }) error {
	if err := v.Validate(); err != nil {
		return fmt.Errorf("an attempt to save invalid data %T: %w", v, err)
	}
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	indent := jsonlayout.DefaultIndent
	if existing, ok := existingJSONFile(path.Join(dirPath, fileName)); ok {
		if jsonlayout.Equal(existing, body) {
			return nil
		}
		if unit := jsonlayout.IndentOf(existing); unit != "" {
			indent = unit
		}
	}
	return plainfs.WriteFile(projectDir, path.Join(dirPath, fileName), func(w io.Writer) error {
		var out bytes.Buffer
		_ = json.Indent(&out, body, "", indent) // body was just marshalled
		out.WriteByte('\n')
		_, err := w.Write(out.Bytes())
		return err
	})
}

// existingJSONFile is the content of the plain file at name when it holds
// valid JSON. A link is not followed: the write refuses it.
func existingJSONFile(name string) ([]byte, bool) {
	if st, err := os.Lstat(name); err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	body, err := os.ReadFile(name)
	return body, err == nil && json.Valid(body)
}

// Saves each item in a parallel
func saveItems(plural string, count int, getWorker func(i int) func() error) error {
	//log.Printf("Saving %v %v...", count, plural)
	switch count {
	case 0:
		log.Print("No " + plural)
		return nil
	case 1:
		return getWorker(0)()
	}
	workers := make([]func() error, count)
	for i := 0; i < count; i++ {
		workers[i] = getWorker(i)
	}
	if err := parallel.Run(workers...); err != nil {
		return fmt.Errorf("failed to save %v: %w", plural, err)
	}
	return nil
}
