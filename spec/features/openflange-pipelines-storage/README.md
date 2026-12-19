---
format: https://specscore.org/feature-specification
status: Draft
---

# Feature: OpenFlange pipes and pipelines of a project

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/datatug/datatug-core/spec/features/openflange-pipelines-storage?op=explore) | [Edit](https://specscore.studio/app/github.com/datatug/datatug-core/spec/features/openflange-pipelines-storage?op=edit) | [Ask question](https://specscore.studio/app/github.com/datatug/datatug-core/spec/features/openflange-pipelines-storage?op=ask) | [Request change](https://specscore.studio/app/github.com/datatug/datatug-core/spec/features/openflange-pipelines-storage?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

A project stores its own OpenFlange pipes in `pipes/<id>/` and its pipelines in `pipelines/<id>/`, as the canonical OpenFlange files, byte for byte. DataTug adds no format of its own: any OpenFlange runner can read the folders, and DataTug can read folders another tool wrote. The file store reads and writes them through an optional interface, `datatug.PipelinesStore`, which a project store implements when it keeps pipelines; `ProjectStore` does not grow.

> This feature is a draft awaiting the founder's approval; the code that implements it ships as a draft pull request.

## Problem

DataTug builds pipelines visually and runs them with databases as sources. The pipelines have to live in the project's Git repository beside its queries, in the format the OpenFlange specifications define (<https://openflange.org/pipeline/v0.1>, <https://openflange.org/pipe/v0.1>, <https://openflange.org/layout/v0.1>), so that they stay portable. This repository is engine-free and holds no runner: it stores the files and knows where they may be written; what they mean is the runner's business (datatug-cli).

## Behavior

### Files

#### REQ: pipeline-files

A pipeline `<id>` is the folder `pipelines/<id>/` holding:

| File | Required | Content |
|---|---|---|
| `pipeline.yaml` | yes | the executable graph (OpenFlange pipeline) |
| `OPENFLANGE.md` | no | the manifest, when the pipeline is also a composite pipe |
| `pipeline.layout.yaml` | no | the designer's layout (OpenFlange layout) |

A folder without a plain `pipeline.yaml`, or whose name is not an id, is not a pipeline and is not listed.

#### REQ: layout-is-separate

Layout is kept in `pipeline.layout.yaml` only. Saving a pipeline whose `pipeline.yaml` has a top-level `layout` key is refused, with a sentence that names the layout file. A `pipeline.yaml` that is not a YAML mapping is stored as it is: the runner reports it with a location.

#### REQ: pipe-files

A project pipe `<id>` is the folder `pipes/<id>/` holding `OPENFLANGE.md` (required, not empty) and the implementation files the manifest names, at relative paths (`mask.star`, `tests/mask.test.yaml`). A folder without a plain `OPENFLANGE.md` is not a pipe. Hidden entries, links and entries that are not plain files are not part of a pipe: they are not listed, not read and not removed.

#### REQ: ids

The id of a pipe or a pipeline matches `^[a-z0-9][a-z0-9-]{0,63}$`, the OpenFlange pipe id. It is the name of the item's folder, so it holds no path separator and no dot. Every operation refuses another id before it touches the file system.

#### REQ: pipe-file-paths

A path of a file inside a pipe is relative, uses `/`, is at most 255 characters and 8 names deep, and every name starts with a letter, a digit or `_`, holds only letters, digits, `.`, `_`, `-` and spaces, and does not end with a dot or a space. So a path is never absolute, never holds `.` or `..`, a backslash, a colon or a NUL, and never names a hidden entry such as `.git`. Two paths that differ only by case are refused as duplicates.

#### REQ: bounds

Each file is at most 2 MiB; a pipe has at most 256 files and 16 MiB together. A stored file over a bound is refused on read, not truncated.

### Reading and writing

#### REQ: bytes-kept

A file is stored and returned byte for byte: the store does not parse, reformat or reorder it, so node ids, comments and key order of a pipeline survive a save.

#### REQ: safe-writes

Every write goes through plain files and plain folders of the project (`internal/plainfs`): a link on the way is refused and nothing is written through it. A file is replaced by writing a hidden sibling and renaming it, so a reader sees the old file or the new one, never half of one; a failed write leaves the stored file as it was and removes the sibling.

#### REQ: safe-reads

Reads go through an `os.Root` of the project folder, so a link cannot lead a read out of the project. An error names a path inside the project only, never an absolute path.

#### REQ: optional-files

`SavePipeline` always writes `pipeline.yaml`. For the manifest and the layout, `nil` leaves the stored file as it is and an empty, non-nil content removes it. `SavePipelineLayout` writes only the layout of a pipeline that exists; an empty layout removes the file.

#### REQ: save-pipe-replaces

`SavePipe` writes the files of the document and then removes the stored files of the pipe that the document no longer holds.

#### REQ: delete-is-idempotent

Deleting a pipe or a pipeline removes its folder; deleting one that is not there is not an error.

#### REQ: optional-interface

`datatug.PipelinesStore` is not part of `datatug.ProjectStore`. The file store's project store implements it; a caller obtains it with a type assertion and reports a store that does not keep pipelines.

## Not in scope

- Parsing, validating or running a pipe or a pipeline (datatug-cli, with the OpenFlange Go SDK).
- Secrets and cached records: neither is ever written to these folders. Pipeline datasets are kept outside the repository by datatug-cli.
- Archive visibility of pipes and pipelines ([project-item-archive-visibility](../project-item-archive-visibility/README.md) does not list them yet).
- The DALGO project store (`dalgostore`), which does not implement the interface.

## Open Questions

- Should pipes and pipelines take part in project item archive visibility?

---
*This document follows the https://specscore.org/feature-specification*
