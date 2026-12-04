package datatug

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/datatug/datatug-core/internal/jsonlayout"
)

// ErrEnvironmentsSummaryDrift reports a project file whose "environments"
// summary no longer matches the project's environments folder.
var ErrEnvironmentsSummaryDrift = errors.New("project file environments summary does not match the environments folder")

// EnvironmentsSummaryRepairHint says how to repair a drifted summary. Every
// store of the project file rebuilds the summary from the environments folder.
const EnvironmentsSummaryRepairHint = "store the project file again to rebuild the summary from the environments folder"

// EnvironmentsSummary builds the project file's "environments" summary from
// the environments stored in the project's environments folder.
//
// Each entry holds the environment's id and, when set, its title: the fields
// the summary's readers (environment selector, quick search, query editor)
// use. Entries follow ResolveEnvironmentOrder(ids, order): the project's saved
// environmentOrder first, then the remaining environments by stage. A project
// with no environments has a nil summary, so the key is omitted.
func EnvironmentsSummary(environments Environments, order []string) ([]*ProjEnvBrief, error) {
	if len(environments) == 0 {
		return nil, nil
	}
	resolved, _, err := ResolveEnvironmentOrder(environments.IDs(), order)
	if err != nil {
		return nil, err
	}
	summary := make([]*ProjEnvBrief, len(resolved))
	for i, id := range resolved {
		summary[i] = &ProjEnvBrief{ID: id, Title: environments.GetByID(id).Title}
	}
	return summary, nil
}

// SyncEnvironmentsSummary sets v.Environments from environments and reports
// whether the summary changed.
func (v *ProjectFile) SyncEnvironmentsSummary(environments Environments) (changed bool, err error) {
	summary, err := EnvironmentsSummary(environments, v.EnvironmentOrder)
	if err != nil {
		return false, err
	}
	changed = !sameEnvironmentsSummary(v.Environments, summary)
	v.Environments = summary
	return changed, nil
}

// CheckEnvironmentsSummary returns an error wrapping ErrEnvironmentsSummaryDrift
// when v's "environments" summary differs from what EnvironmentsSummary builds
// from environments. The error names the difference and the repair hint.
func (v ProjectFile) CheckEnvironmentsSummary(environments Environments) error {
	want, err := EnvironmentsSummary(environments, v.EnvironmentOrder)
	if err != nil {
		return err
	}
	if sameEnvironmentsSummary(v.Environments, want) {
		return nil
	}
	return fmt.Errorf("%w: summary lists [%s], environments folder holds [%s]; %s",
		ErrEnvironmentsSummaryDrift, environmentsSummaryText(v.Environments), environmentsSummaryText(want), EnvironmentsSummaryRepairHint)
}

func sameEnvironmentsSummary(a, b []*ProjEnvBrief) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == nil || b[i] == nil {
			if a[i] != b[i] {
				return false
			}
			continue
		}
		if *a[i] != *b[i] {
			return false
		}
	}
	return true
}

func environmentsSummaryText(summary []*ProjEnvBrief) string {
	items := make([]string, 0, len(summary))
	for _, item := range summary {
		switch {
		case item == nil:
			items = append(items, "<null>")
		case item.Title == "":
			items = append(items, item.ID)
		default:
			items = append(items, fmt.Sprintf("%s (%q)", item.ID, item.Title))
		}
	}
	return strings.Join(items, ", ")
}

// SyncProjectFileJSONEnvironments rebuilds the "environments" summary of the
// project file body from environments, changing only the bytes of that
// member: every other member keeps its position, its value and its
// formatting, and the summary is written in the file's own layout (its
// indentation, or one line for a compact file). A project file with no
// environments loses the member. It returns body unchanged, and false, when
// the summary is already in sync.
func SyncProjectFileJSONEnvironments(body []byte, environments Environments) (synced []byte, changed bool, err error) {
	var file ProjectFile
	if err = json.Unmarshal(body, &file); err != nil {
		return nil, false, err
	}
	if changed, err = file.SyncEnvironmentsSummary(environments); err != nil || !changed {
		return body, false, err
	}
	return setEnvironmentsSummaryMember(body, file.Environments), true, nil
}

// SyncProjectFileJSONEnvironmentsSummary is SyncProjectFileJSONEnvironments
// for a caller that must carry the rest of the project file opaquely, such as
// a hosted service committing to a user's repository. It decodes only the
// members the summary depends on, environmentOrder and environments, so a
// member this version cannot decode (for example a future dataModels version)
// neither fails the sync nor changes. body must be a JSON object or null; a
// null project file becomes an object holding the summary.
func SyncProjectFileJSONEnvironmentsSummary(body []byte, environments Environments) (synced []byte, changed bool, err error) {
	if err = validateProjectEnvironmentOrderJSON(body); err != nil {
		return nil, false, err
	}
	var members struct {
		EnvironmentOrder []string        `json:"environmentOrder"`
		Environments     []*ProjEnvBrief `json:"environments"`
	}
	if err = json.Unmarshal(withoutMalformedEnvironmentsSummary(body), &members); err != nil {
		return nil, false, err
	}
	file := ProjectFile{EnvironmentOrder: members.EnvironmentOrder}
	file.Environments = members.Environments
	if changed, err = file.SyncEnvironmentsSummary(environments); err != nil || !changed {
		return body, false, err
	}
	return setEnvironmentsSummaryMember(body, file.Environments), true, nil
}

// SetProjectFileJSONEnvironmentOrder sets the "environmentOrder" member of the
// project file body to order, in place, like SyncProjectFileJSONEnvironments
// sets the summary: only that member's bytes change, in the file's own layout,
// and a duplicate member in another letter case is removed. A nil order
// removes the member. body must be a JSON object or null; other members are
// not decoded. Rebuild the summary afterwards, since it follows this order.
func SetProjectFileJSONEnvironmentOrder(body []byte, order []string) ([]byte, error) {
	if err := validateProjectEnvironmentOrderJSON(body); err != nil {
		return nil, err
	}
	for _, id := range order {
		if !utf8.ValidString(id) {
			// json.Marshal would silently replace the invalid bytes.
			return nil, fmt.Errorf("invalid Unicode environment ID %q", id)
		}
	}
	var value []byte
	if order != nil {
		value, _ = json.Marshal(order) // valid strings always marshal
	}
	return setProjectFileJSONMember(body, "environmentOrder", value), nil
}

func setEnvironmentsSummaryMember(body []byte, summary []*ProjEnvBrief) []byte {
	var value []byte
	if summary != nil {
		value, _ = json.Marshal(summary) // briefs hold only strings
	}
	return setProjectFileJSONMember(body, "environments", value)
}

// setProjectFileJSONMember sets the top-level member name of body, a JSON
// object or null, to value, valid JSON, or removes it when value is nil. The
// first member of that name in any letter case is rewritten where it stands
// and any other one is removed, so a decoder (which reads the last) sees
// value; every other byte is kept.
func setProjectFileJSONMember(body []byte, name string, value []byte) []byte {
	object, ok := jsonlayout.Scan(body)
	if !ok { // a null project file
		if value == nil {
			return body
		}
		synced, _ := json.MarshalIndent(map[string]json.RawMessage{name: value}, "", jsonlayout.DefaultIndent)
		return append(synced, '\n')
	}
	for replaced := false; ; object, _ = jsonlayout.Scan(body) {
		var found []int // indexes of the members of that name
		for i, m := range object.Members {
			if strings.EqualFold(m.Name, name) {
				found = append(found, i)
			}
		}
		switch {
		case value == nil && len(found) > 0:
			body = object.Remove(body, found[0])
		case value == nil:
			return body
		case len(found) == 0:
			return object.Append(body, name, value)
		case !replaced:
			// The first member is rewritten where it stands.
			m := object.Members[found[0]]
			body = jsonlayout.Splice(body, m.ValueStart, m.ValueEnd, object.Layout.Encode(value))
			replaced = true
		case len(found) > 1:
			// Any other one (a duplicate, possibly in another letter case) is removed.
			body = object.Remove(body, found[1])
		default:
			return body
		}
	}
}
