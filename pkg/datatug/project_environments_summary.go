package datatug

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	object, ok := jsonlayout.Scan(body)
	if !ok { // a null project file
		// Briefs hold only strings.
		synced, _ = json.MarshalIndent(map[string]any{"environments": file.Environments}, "", jsonlayout.DefaultIndent)
		return append(synced, '\n'), true, nil
	}
	// Briefs hold only strings.
	summary, _ := json.Marshal(file.Environments)
	synced = body
	for replaced := false; ; object, _ = jsonlayout.Scan(synced) {
		var summaries []int // indexes of the summary members
		for i, m := range object.Members {
			if strings.EqualFold(m.Name, "environments") {
				summaries = append(summaries, i)
			}
		}
		switch {
		case file.Environments == nil && len(summaries) > 0:
			// A project with no environments has no summary member.
			synced = object.Remove(synced, summaries[0])
		case file.Environments == nil:
			return synced, true, nil
		case len(summaries) == 0:
			return object.Append(synced, "environments", summary), true, nil
		case !replaced:
			// The first summary member is rewritten where it stands.
			m := object.Members[summaries[0]]
			synced = jsonlayout.Splice(synced, m.ValueStart, m.ValueEnd, object.Layout.Encode(summary))
			replaced = true
		case len(summaries) > 1:
			// Any other one (a duplicate in another letter case) is removed.
			synced = object.Remove(synced, summaries[1])
		default:
			return synced, true, nil
		}
	}
}
