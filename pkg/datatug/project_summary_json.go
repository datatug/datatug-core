package datatug

import (
	"encoding/json"
	"strings"
)

// ProjectSummary embeds ProjectFile, so without methods of its own it would
// use ProjectFile's JSON methods. Those know nothing of the summary's own
// fields: Entities was dropped when a summary was marshalled, and when one
// was unmarshalled it landed in the file's opaque metadata instead of
// Entities. These methods encode the file as ProjectFile does and the
// summary's own fields on top of it.

// MarshalJSON encodes the project file members and the summary's entities.
func (v ProjectSummary) MarshalJSON() ([]byte, error) {
	body, err := v.ProjectFile.MarshalJSON()
	if err != nil || (len(v.Entities) == 0 && !hasEntitiesMember(v.jsonMetadata)) {
		return body, err
	}
	var fields map[string]json.RawMessage
	// ProjectFile.MarshalJSON emits a JSON object.
	_ = json.Unmarshal(body, &fields)
	// The typed field is the summary's entities: opaque metadata of that name
	// never shadows or duplicates it.
	for key := range fields {
		if strings.EqualFold(key, "entities") {
			delete(fields, key)
		}
	}
	if len(v.Entities) > 0 {
		// A slice of plain briefs always marshals.
		fields["entities"], _ = json.Marshal(v.Entities)
	}
	return json.Marshal(fields)
}

// UnmarshalJSON decodes the project file members as ProjectFile does and the
// summary's entities into Entities.
func (v *ProjectSummary) UnmarshalJSON(body []byte) error {
	var file ProjectFile
	if err := file.UnmarshalJSON(body); err != nil {
		return err
	}
	var own struct {
		Entities []*ProjEntityBrief `json:"entities"`
	}
	if err := json.Unmarshal(body, &own); err != nil {
		return err
	}
	for key := range file.jsonMetadata {
		if strings.EqualFold(key, "entities") {
			delete(file.jsonMetadata, key)
		}
	}
	if len(file.jsonMetadata) == 0 {
		file.jsonMetadata = nil
	}
	*v = ProjectSummary{ProjectFile: file, Entities: own.Entities}
	return nil
}

func hasEntitiesMember(fields map[string]json.RawMessage) bool {
	for key := range fields {
		if strings.EqualFold(key, "entities") {
			return true
		}
	}
	return false
}
