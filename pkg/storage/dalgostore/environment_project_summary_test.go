package dalgostore

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/datatug/datatug-core/pkg/datatug"
)

var errSummaryBackend = errors.New("summary backend failure")

// summaryFailingDB fails reads made inside a read-write transaction.
type summaryFailingDB struct {
	dal.DB
	failGet, failQuery bool
}

func (db summaryFailingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, summaryFailingTx{ReadwriteTransaction: tx, db: db})
	}, options...)
}

type summaryFailingTx struct {
	dal.ReadwriteTransaction
	db summaryFailingDB
}

func (tx summaryFailingTx) Get(ctx context.Context, r record.Record) error {
	if tx.db.failGet {
		return errSummaryBackend
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func (tx summaryFailingTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if tx.db.failQuery {
		return nil, errSummaryBackend
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

func summaryRecordEnvironments(t *testing.T, s *ProjectStore) string {
	t.Helper()
	file, err := s.LoadProjectFile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if file.Environments == nil {
		return ""
	}
	body, _ := json.Marshal(file.Environments)
	return string(body)
}

func summaryTestProject(s *ProjectStore) *datatug.Project {
	p := datatug.NewProjectWithStore(s.projectID, s)
	p.Access = "private"
	p.Created = &datatug.ProjectCreated{At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	return p
}

func summaryTestEnv(id, title string) *datatug.Environment {
	env := new(datatug.Environment)
	env.SetID(id)
	env.Title = title
	return env
}

// TestEnvironmentWritesKeepProjectRecordSummary is the dalgostore side of
// datatug-cli#659: the project record summarizes its environments.
func TestEnvironmentWritesKeepProjectRecordSummary(t *testing.T) {
	ctx := context.Background()
	s := NewProjectStore(dalgo2memory.New(dalgo2memory.FirestoreProfile()), "p")
	if err := s.SaveEnvironment(ctx, summaryTestEnv("prod", "")); err != nil {
		t.Fatal(err) // no project record yet: nothing to summarize into
	}
	p := summaryTestProject(s)
	p.EnvironmentOrder = []string{"prod"}
	if err := s.SaveProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got := summaryRecordEnvironments(t, s); got != `[{"id":"prod"}]` {
		t.Fatalf("after project save: %s", got)
	}
	if err := s.SaveEnvironments(ctx, datatug.Environments{summaryTestEnv("dev", "Development")}); err != nil {
		t.Fatal(err)
	}
	if got := summaryRecordEnvironments(t, s); got != `[{"id":"prod"},{"id":"dev","title":"Development"}]` {
		t.Fatalf("after add: %s", got)
	}
	if err := s.SaveEnvironment(ctx, summaryTestEnv("dev", "Development")); err != nil {
		t.Fatal(err) // unchanged summary: the record is not rewritten
	}
	if err := s.DeleteEnvironment(ctx, "prod"); err != nil {
		t.Fatal(err)
	}
	if got := summaryRecordEnvironments(t, s); got != `[{"id":"dev","title":"Development"}]` {
		t.Fatalf("after delete: %s", got)
	}
	if err := s.DeleteEnvironment(ctx, "dev"); err != nil {
		t.Fatal(err)
	}
	if got := summaryRecordEnvironments(t, s); got != "" {
		t.Fatalf("after deleting every environment: %s", got)
	}
}

func TestEnvironmentItemStoreLeavesParentRecord(t *testing.T) {
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	full := NewProjectStore(db, "p")
	if err := full.SaveProject(ctx, summaryTestProject(full)); err != nil {
		t.Fatal(err)
	}
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		items, err := NewProjectItemsStore(tx, "p", projectKey("p"))
		if err != nil {
			return err
		}
		return items.SaveEnvironment(ctx, summaryTestEnv("dev", ""))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaryRecordEnvironments(t, full); got != "" {
		t.Fatalf("item store changed the parent record: %s", got)
	}
}

func TestEnvironmentProjectSummaryFailures(t *testing.T) {
	ctx := context.Background()
	newSaved := func(t *testing.T, failGet, failQuery bool) *ProjectStore {
		t.Helper()
		db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
		s := NewProjectStore(db, "p")
		if err := s.SaveProject(ctx, summaryTestProject(s)); err != nil {
			t.Fatal(err)
		}
		return NewProjectStore(summaryFailingDB{DB: db, failGet: failGet, failQuery: failQuery}, "p")
	}
	if err := newSaved(t, true, false).SaveEnvironment(ctx, summaryTestEnv("dev", "")); !errors.Is(err, errSummaryBackend) {
		t.Fatalf("get failure: %v", err)
	}
	if err := newSaved(t, false, true).DeleteEnvironment(ctx, "dev"); !errors.Is(err, errSummaryBackend) {
		t.Fatalf("list failure: %v", err)
	}
	if err := newSaved(t, false, false).SaveEnvironment(ctx, summaryTestEnv("bad id", "")); !errors.Is(err, ErrAssetInvalid) {
		t.Fatalf("write failure: %v", err)
	}
	if err := NewProjectStore(dalgo2memory.New(dalgo2memory.FirestoreProfile()), "bad id").SaveEnvironment(ctx, summaryTestEnv("dev", "")); !errors.Is(err, ErrAssetInvalid) {
		t.Fatalf("invalid project scope: %v", err)
	}
	// A record the store refuses to decode is not rewritten.
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(projectKey("p"), &map[string]any{"dataModels": map[string]any{"version": 1}}))
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = NewProjectStore(db, "p").SaveEnvironment(ctx, summaryTestEnv("dev", "")); err == nil {
		t.Fatalf("undecodable record: %v", err)
	}
	// SaveProject lists the environments it summarizes inside its transaction.
	s := newSaved(t, false, true)
	if err = s.SaveProject(ctx, summaryTestProject(s)); !errors.Is(err, errSummaryBackend) {
		t.Fatalf("project save list failure: %v", err)
	}
	s = NewProjectStore(dalgo2memory.New(dalgo2memory.FirestoreProfile()), "bad id")
	if err = s.SaveProject(ctx, summaryTestProject(s)); !errors.Is(err, ErrAssetInvalid) {
		t.Fatalf("project save of an invalid project scope: %v", err)
	}
}

// Rebuilding the summary rewrites the project record; members the store does
// not model must survive it, as they survive SaveProject.
func TestEnvironmentSummaryKeepsUnknownProjectRecordMembers(t *testing.T) {
	ctx := context.Background()
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	s := NewProjectStore(db, "p")
	if err := s.SaveProject(ctx, summaryTestProject(s)); err != nil {
		t.Fatal(err)
	}
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var fields map[string]json.RawMessage
		if err := tx.Get(ctx, record.NewRecordWithData(projectKey("p"), &fields)); err != nil {
			return err
		}
		fields["future"] = json.RawMessage(`{"large":9007199254740993}`)
		return tx.Set(ctx, record.NewRecordWithData(projectKey("p"), &fields))
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveEnvironment(ctx, summaryTestEnv("dev", "")); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = db.Get(ctx, record.NewRecordWithData(projectKey("p"), &fields)); err != nil {
		t.Fatal(err)
	}
	if string(fields["future"]) != `{"large":9007199254740993}` || string(fields["environments"]) != `[{"id":"dev"}]` {
		t.Fatalf("record after an environment save: %s", fields)
	}
}
