package datatug

import (
	"encoding/json"
	"strings"

	"github.com/datatug/datatug-core/internal/jsonlayout"
)

type projectFileJSON ProjectFile

func (v *ProjectFile) UnmarshalJSON(body []byte) error {
	if err := validateProjectDataModelsJSON(body); err != nil {
		return err
	}
	if err := validateProjectEnvironmentOrderJSON(body); err != nil {
		return err
	}
	body = withoutMalformedEnvironmentsSummary(body)
	var typed projectFileJSON
	if err := json.Unmarshal(body, &typed); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	// The typed decode above has already established a JSON object (or null).
	_ = json.Unmarshal(body, &fields)
	for key := range fields {
		switch strings.ToLower(key) {
		case "id", "title", "folder", "tags", "userids", "access", "created", "repository", "environmentorder", "environments", "datamodels", "coordination", "databases":
			delete(fields, key)
		}
	}
	if len(fields) > 0 {
		typed.jsonMetadata = fields
	}
	*v = ProjectFile(typed)
	return nil
}

// withoutMalformedEnvironmentsSummary drops an "environments" member that is
// not a list of environment briefs. The summary is derived data: before it
// was typed it was kept as opaque metadata, so a legacy value of another shape
// must not make the project unreadable. The dropped summary reads as drifted
// and the next store of the project file rebuilds it. The member is cut out of
// body as it stands, so every other member keeps its place: of duplicate
// members, a decoder still reads the same one.
func withoutMalformedEnvironmentsSummary(body []byte) []byte {
	object, ok := jsonlayout.Scan(body)
	if !ok { // null: validateProjectEnvironmentOrderJSON has refused the rest
		return body
	}
	var malformed []int
	for _, i := range membersNamed(object, "environments") {
		var summary []*ProjEnvBrief
		if m := object.Members[i]; json.Unmarshal(body[m.ValueStart:m.ValueEnd], &summary) != nil {
			malformed = append(malformed, i)
		}
	}
	return editMembers(body, object, -1, nil, malformed)
}

func (v ProjectFile) MarshalJSON() ([]byte, error) {
	body, err := json.Marshal(projectFileJSON(v))
	if err != nil || (v.Databases == nil && len(v.jsonMetadata) == 0 && (v.EnvironmentOrder == nil || len(v.EnvironmentOrder) > 0)) {
		return body, err
	}
	var fields map[string]json.RawMessage
	// body was just generated from a struct, so it is a valid JSON object.
	_ = json.Unmarshal(body, &fields)
	if v.Databases != nil {
		fields["databases"], _ = json.Marshal(v.Databases)
	}
	if v.EnvironmentOrder != nil {
		fields["environmentOrder"], _ = json.Marshal(v.EnvironmentOrder)
	}
	for key, value := range v.jsonMetadata {
		if _, exists := fields[key]; !exists {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}
