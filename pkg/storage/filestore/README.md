# filestore

An implementation of a [store](..) that persist and retrieves DataTug projects. 

The file store writes only plain files in plain folders of the project: it
does not write through a link. Every write, and every delete, of a project file
or folder walks from the project folder down to the target (internal/plainfs)
and refuses a link, or an entry that is not a plain file or folder, anywhere on
the way; the refusal names the path inside the project. Reads are not covered.

## Foreign keys of a DB model

`LoadModelForeignKeys` and `SaveModelForeignKeys` read and write the foreign
keys of a DB model as one file beside the model's own file, `<model>.refs.json`.
The format is specified in
[spec/features/model-foreign-keys-file](../../../spec/features/model-foreign-keys-file/README.md).
A project without the file has no stored foreign keys; no other file of the
project is read or changed by it.
Deleting a model (`DeleteDbModel`) removes the file of its foreign keys with its own file.

## OpenFlange pipes and pipelines

`fsProjectStore` implements the optional `datatug.PipelinesStore`: the project's own
[OpenFlange](https://openflange.org/) pipes in `pipes/<id>/` (`OPENFLANGE.md` and the
implementation files) and its pipelines in `pipelines/<id>/` (`pipeline.yaml`, an optional
`OPENFLANGE.md`, and the designer's layout in `pipeline.layout.yaml`, never in the pipeline
file). The files are stored byte for byte and replaced by a rename; reads go through an
`os.Root` of the project. The contract is
[spec/features/openflange-pipelines-storage](../../../spec/features/openflange-pipelines-storage/README.md).
