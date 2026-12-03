package dalgostore

import (
	"context"
	"encoding/json"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/datatug/datatug-core/pkg/datatug"
)

var summarizeStoredEnvironment = datatug.Environment.Summary

func (s *ProjectStore) LoadEnvironment(ctx context.Context, id string, _ ...datatug.StoreOption) (*datatug.Environment, error) {
	v := new(datatug.Environment)
	if err := s.loadAsset(ctx, "environments", id, v); err != nil {
		return nil, err
	}
	return v, nil
}
func (s *ProjectStore) LoadEnvironmentSummary(ctx context.Context, id string) (*datatug.EnvironmentSummary, error) {
	v, err := s.LoadEnvironment(ctx, id)
	if err != nil {
		return nil, err
	}
	summary, err := summarizeStoredEnvironment(*v)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}
func (s *ProjectStore) LoadEnvironments(ctx context.Context, _ ...datatug.StoreOption) (datatug.Environments, error) {
	out, err := s.listEnvironments(ctx)
	if err != nil {
		return nil, err
	}
	saved := s.environmentOrder
	if s.itemRoot == nil {
		file, loadErr := s.LoadProjectFile(ctx)
		if loadErr != nil {
			return nil, loadErr
		}
		saved = file.EnvironmentOrder
	}
	ids := make([]string, len(out))
	byID := make(map[string]*datatug.Environment, len(out))
	for i, environment := range out {
		ids[i] = environment.ID
		byID[environment.ID] = environment
	}
	order, _, err := datatug.ResolveEnvironmentOrder(ids, saved)
	if err != nil {
		return nil, err
	}
	for i, id := range order {
		out[i] = byID[id]
	}
	return out, nil
}

// SaveEnvironment, SaveEnvironments and DeleteEnvironment of a full store
// rebuild the project record's environments summary in the same transaction.
// A store made by NewProjectItemsStore cannot read or change the parent
// project record: its caller rebuilds the summary there with
// datatug.EnvironmentsSummary.
func (s *ProjectStore) SaveEnvironment(ctx context.Context, v *datatug.Environment) error {
	if v == nil {
		return ErrAssetInvalid
	}
	return s.withEnvironmentsSummary(ctx, func(before datatug.Environments) datatug.Environments {
		after := make(datatug.Environments, 0, len(before)+1)
		for _, env := range before {
			if env.ID != v.ID {
				after = append(after, env)
			}
		}
		return append(after, v)
	}, func(ctx context.Context, items *ProjectStore) error {
		return items.saveAsset(ctx, "environments", v.ID, v)
	})
}
func (s *ProjectStore) SaveEnvironments(ctx context.Context, values datatug.Environments) error {
	for _, v := range values {
		if err := s.SaveEnvironment(ctx, v); err != nil {
			return err
		}
	}
	return nil
}
func (s *ProjectStore) DeleteEnvironment(ctx context.Context, id string) error {
	return s.withEnvironmentsSummary(ctx, func(before datatug.Environments) datatug.Environments {
		after := make(datatug.Environments, 0, len(before))
		for _, env := range before {
			if env.ID != id {
				after = append(after, env)
			}
		}
		return after
	}, func(ctx context.Context, items *ProjectStore) error {
		return items.deleteAsset(ctx, "environments", id)
	})
}

// withEnvironmentsSummary runs write against the environments and, for a full
// store, rebuilds the project record's summary in the same transaction from
// apply(environments before the write). Every read precedes every write, as
// transactions of document databases require.
func (s *ProjectStore) withEnvironmentsSummary(ctx context.Context, apply func(datatug.Environments) datatug.Environments, write func(context.Context, *ProjectStore) error) error {
	if s.itemSession != nil {
		return write(ctx, s)
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		items, err := NewProjectItemsStore(tx, s.projectID, s.assetRoot())
		if err != nil {
			return err
		}
		key := projectKey(s.projectID)
		var fields map[string]json.RawMessage
		exists := true
		if err = tx.Get(ctx, record.NewRecordWithData(key, &fields)); err != nil {
			if !record.IsNotFound(err) {
				return err
			}
			exists = false
		}
		var file datatug.ProjectFile
		var before datatug.Environments
		if exists {
			// As SaveProject does: the record is read raw, then decoded.
			if file, err = decodeProjectMetadata(fields); err != nil {
				return err
			}
			if before, err = items.listEnvironments(ctx); err != nil {
				return err
			}
		}
		if err = write(ctx, items); err != nil || !exists {
			return err
		}
		// Stored and written environment IDs match assetIDPattern and are
		// unique keys, so the summary cannot fail to build.
		if changed, _ := file.SyncEnvironmentsSummary(apply(before)); !changed {
			return nil
		}
		return tx.Set(ctx, record.NewRecordWithData(key, &file))
	})
}

func (s *ProjectStore) listEnvironments(ctx context.Context) (datatug.Environments, error) {
	values, err := s.listAssets(ctx, "environments", func() any { return new(datatug.Environment) })
	if err != nil {
		return nil, err
	}
	out := make(datatug.Environments, len(values))
	for i, v := range values {
		out[i] = v.(*datatug.Environment)
	}
	return out, nil
}
