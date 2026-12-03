package datatug

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// ProjectSummary embeds ProjectFile, whose JSON methods are promoted to it:
// without its own methods, the summary's own fields (entities) were dropped
// when it was marshalled and left in the file's opaque metadata when it was
// unmarshalled.
func TestProjectSummaryJSONRoundTripKeepsOwnFields(t *testing.T) {
	summary := ProjectSummary{
		ProjectFile: ProjectFile{
			ProjectItem: ProjectItem{ProjItemBrief: ProjItemBrief{ID: "p", Title: "P"}, Access: "private"},
			Created:     &ProjectCreated{At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		},
		Entities: []*ProjEntityBrief{{ProjItemBrief: ProjItemBrief{ID: "Album", Title: "Album"}}},
	}
	body, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["entities"]) != `[{"id":"Album","title":"Album"}]` || string(fields["id"]) != `"p"` {
		t.Fatalf("marshalled summary: %s", body)
	}
	var decoded ProjectSummary
	if err = json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, summary) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", decoded, summary)
	}
	// A pointer marshals the same way.
	if again, _ := json.Marshal(&decoded); string(again) != string(body) {
		t.Fatalf("pointer marshal: %s", again)
	}
}

func TestProjectSummaryJSONKeepsOpaqueMembersApartFromEntities(t *testing.T) {
	body := []byte(`{"id":"p","access":"private","future":{"n":9007199254740993},"Entities":[{"id":"Track"}]}`)
	var summary ProjectSummary
	if err := json.Unmarshal(body, &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Entities) != 1 || summary.Entities[0].ID != "Track" || len(summary.jsonMetadata) != 1 {
		t.Fatalf("decoded %+v metadata %s", summary, summary.jsonMetadata)
	}
	again, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != `{"access":"private","entities":[{"id":"Track"}],"future":{"n":9007199254740993},"id":"p"}` {
		t.Fatalf("re-marshalled: %s", again)
	}
	// Metadata named entities never outlives the typed field.
	summary.Entities = nil
	summary.jsonMetadata["ENTITIES"] = json.RawMessage(`[{"id":"stale"}]`)
	if again, _ = json.Marshal(summary); string(again) != `{"access":"private","future":{"n":9007199254740993},"id":"p"}` {
		t.Fatalf("stale entities metadata: %s", again)
	}
	// With no entities and no such metadata, the file's own encoding is kept.
	plain := ProjectSummary{ProjectFile: ProjectFile{ProjectItem: ProjectItem{ProjItemBrief: ProjItemBrief{ID: "p"}}}}
	want, _ := plain.ProjectFile.MarshalJSON()
	if got, _ := json.Marshal(plain); string(got) != string(want) {
		t.Fatalf("plain summary: %s, file: %s", got, want)
	}
}

func TestProjectSummaryJSONErrors(t *testing.T) {
	var summary ProjectSummary
	if err := json.Unmarshal([]byte(`{"id":"p","entities":5}`), &summary); err == nil {
		t.Fatal("entities of the wrong type accepted")
	}
	if err := json.Unmarshal([]byte(`{"id":5}`), &summary); err == nil {
		t.Fatal("project file error not returned")
	}
	bad := ProjectSummary{ProjectFile: ProjectFile{jsonMetadata: map[string]json.RawMessage{"x": json.RawMessage(`{`)}}}
	if _, err := json.Marshal(bad); err == nil {
		t.Fatal("project file marshal error not returned")
	}
}

// A summary carries the project file's environments summary (#659) and its
// own entities: both survive a JSON round trip, and neither lands in the
// file's opaque metadata.
func TestProjectSummaryJSONRoundTripKeepsEnvironmentsAndEntities(t *testing.T) {
	summary := ProjectSummary{
		ProjectFile: ProjectFile{
			ProjectItem:  ProjectItem{ProjItemBrief: ProjItemBrief{ID: "p"}, Access: "private"},
			Created:      &ProjectCreated{At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
			Environments: []*ProjEnvBrief{{ID: "local"}, {ID: "prod", Title: "Production"}},
		},
		Entities: []*ProjEntityBrief{{ProjItemBrief: ProjItemBrief{ID: "Album"}}},
	}
	body, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"access":"private","created":{"at":"2026-01-02T03:04:05Z"},"entities":[{"id":"Album"}],"environments":[{"id":"local"},{"id":"prod","title":"Production"}],"id":"p"}`
	if string(body) != want {
		t.Fatalf("marshalled:\n got %s\nwant %s", body, want)
	}
	var decoded ProjectSummary
	if err = json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, summary) || decoded.jsonMetadata != nil {
		t.Fatalf("round trip:\n got %+v\nwant %+v", decoded, summary)
	}
	// The project file alone keeps its environments and ignores nothing.
	var file ProjectFile
	if err = json.Unmarshal(body, &file); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(file.Environments, summary.Environments) || string(file.jsonMetadata["entities"]) != `[{"id":"Album"}]` {
		t.Fatalf("project file: %+v metadata %s", file.Environments, file.jsonMetadata)
	}
}
