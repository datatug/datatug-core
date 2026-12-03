package datatug

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
// project file body from environments. Only that member changes: every other
// member keeps its position and its value, and a project file with no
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
	members := projectFileMembers(body)
	// Briefs hold only strings.
	summary, _ := json.Marshal(file.Environments)
	var out bytes.Buffer
	out.WriteString("{")
	written := false
	write := func(key, value []byte) {
		if written {
			out.WriteString(",")
		}
		written = true
		out.WriteString("\n\t")
		out.Write(key)
		out.WriteString(": ")
		_ = json.Indent(&out, value, "\t", "\t") // value is valid JSON
	}
	placed := false
	for _, m := range members {
		if strings.EqualFold(m.name, "environments") {
			if !placed && file.Environments != nil {
				write(m.key, summary)
			}
			placed = true
			continue
		}
		write(m.key, m.value)
	}
	if !placed && file.Environments != nil {
		write([]byte(`"environments"`), summary)
	}
	if written {
		out.WriteString("\n")
	}
	out.WriteString("}\n")
	return out.Bytes(), true, nil
}

type projectFileMember struct {
	name  string
	key   []byte
	value json.RawMessage
}

// projectFileMembers lists the top-level members of body in order. body has
// already decoded as a project file: a JSON object, or null (no members).
func projectFileMembers(body []byte) (members []projectFileMember) {
	dec := json.NewDecoder(bytes.NewReader(body))
	_, _ = dec.Token() // '{' or null
	for dec.More() {
		token, _ := dec.Token() // a member name of an object that decoded above
		name, _ := token.(string)
		var value json.RawMessage
		_ = dec.Decode(&value) // a member value of an object that decoded above
		key, _ := json.Marshal(name)
		members = append(members, projectFileMember{name: name, key: key, value: value})
	}
	return members
}
