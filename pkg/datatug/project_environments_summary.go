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

// MaxProjectFileJSONSize bounds the project file that
// SyncProjectFileJSONEnvironmentsSummary and SetProjectFileJSONEnvironmentOrder
// accept: a caller that runs them on files it does not control, such as a
// hosted service on a user's repository, must refuse a larger file before
// calling (they return ErrProjectFileJSONTooLarge for one). The work they do is
// linear in the size of the file.
const MaxProjectFileJSONSize = 4 << 20

// ErrProjectFileJSONTooLarge reports a project file over MaxProjectFileJSONSize.
var ErrProjectFileJSONTooLarge = fmt.Errorf("project file is larger than %d bytes", MaxProjectFileJSONSize)

// SyncProjectFileJSONEnvironmentsSummary is SyncProjectFileJSONEnvironments
// for a caller that must carry the rest of the project file opaquely, such as
// a hosted service committing to a user's repository. It decodes only the
// members the summary depends on, environmentOrder and environments, so a
// member this version cannot decode (for example a future dataModels version)
// neither fails the sync nor changes. body must be a JSON object or null, of
// at most MaxProjectFileJSONSize bytes; a null project file becomes an object
// holding the summary.
//
// The summary follows the environmentOrder that encoding/json reads from body
// (of duplicate members in any letter case, the last). The result holds one
// summary member, the first one rewritten where it stands: other copies are
// removed even when the one a decoder reads is in sync, since a case-sensitive
// reader may read another. A malformed or empty summary of a project with no
// environments is removed. An environment ID or title that is not valid
// Unicode is refused. A second call on the result changes nothing.
func SyncProjectFileJSONEnvironmentsSummary(body []byte, environments Environments) (synced []byte, changed bool, err error) {
	if err = checkProjectFileJSONMembers(body); err != nil {
		return nil, false, err
	}
	for _, env := range environments {
		if !utf8.ValidString(env.ID) || !utf8.ValidString(env.Title) {
			// json.Marshal would write U+FFFD: the file would never be in sync.
			return nil, false, fmt.Errorf("environment %q: invalid Unicode in its ID or title", env.ID)
		}
	}
	var order struct {
		EnvironmentOrder []string `json:"environmentOrder"`
	}
	// Decoded from body as it stands, so duplicates resolve as any decoder of
	// the file resolves them.
	if err = json.Unmarshal(body, &order); err != nil {
		return nil, false, err
	}
	want, err := EnvironmentsSummary(environments, order.EnvironmentOrder)
	if err != nil {
		return nil, false, err
	}
	var current struct {
		Environments []*ProjEnvBrief `json:"environments"`
	}
	malformed := json.Unmarshal(body, &current) != nil
	object, _ := jsonlayout.Scan(body)
	copies := len(membersNamed(object, "environments"))
	inSync := copies == 0 && want == nil ||
		copies == 1 && !malformed && want != nil && sameEnvironmentsSummary(current.Environments, want)
	if inSync {
		return body, false, nil
	}
	return setEnvironmentsSummaryMember(body, want), true, nil
}

// SetProjectFileJSONEnvironmentOrder sets the "environmentOrder" member of the
// project file body to order, in place, like SyncProjectFileJSONEnvironments
// sets the summary: only that member's bytes change, in the file's own layout,
// and a duplicate member in any letter case is removed. A nil order removes
// the member. It returns body unchanged, and false, when the file already
// holds just that order. body must be a JSON object or null, of at most
// MaxProjectFileJSONSize bytes; other members are not decoded. Rebuild the
// summary afterwards, since it follows this order.
func SetProjectFileJSONEnvironmentOrder(body []byte, order []string) (synced []byte, changed bool, err error) {
	if err = checkProjectFileJSONMembers(body); err != nil {
		return nil, false, err
	}
	for _, id := range order {
		if !utf8.ValidString(id) {
			// json.Marshal would silently replace the invalid bytes.
			return nil, false, fmt.Errorf("invalid Unicode environment ID %q", id)
		}
	}
	var value []byte
	if order != nil {
		value, _ = json.Marshal(order) // valid strings always marshal
	}
	object, _ := jsonlayout.Scan(body)
	found := membersNamed(object, "environmentOrder")
	switch {
	case order == nil && len(found) == 0,
		len(found) == 1 && order != nil && jsonlayout.Equal(body[object.Members[found[0]].ValueStart:object.Members[found[0]].ValueEnd], value):
		return body, false, nil
	}
	return setProjectFileJSONMember(body, "environmentOrder", value), true, nil
}

// checkProjectFileJSONMembers refuses a body the in-place member edits do not
// take: one over MaxProjectFileJSONSize, invalid JSON, anything but an object
// or null, or an environmentOrder that is not valid Unicode.
func checkProjectFileJSONMembers(body []byte) error {
	if len(body) > MaxProjectFileJSONSize {
		return ErrProjectFileJSONTooLarge
	}
	return validateProjectEnvironmentOrderJSON(body)
}

func setEnvironmentsSummaryMember(body []byte, summary []*ProjEnvBrief) []byte {
	var value []byte
	if summary != nil {
		value, _ = json.Marshal(summary) // briefs hold only strings
	}
	return setProjectFileJSONMember(body, "environments", value)
}

// membersNamed lists the indexes of the members of object named name in any
// letter case, as encoding/json matches a field name.
func membersNamed(object jsonlayout.Object, name string) (found []int) {
	for i, m := range object.Members {
		if strings.EqualFold(m.Name, name) {
			found = append(found, i)
		}
	}
	return found
}

// setProjectFileJSONMember sets the top-level member name of body, a JSON
// object or null, to value, valid JSON, or removes it when value is nil. The
// first member of that name in any letter case is rewritten where it stands
// and any other one is removed, so a decoder (which reads the last) sees
// value; every other byte is kept.
func setProjectFileJSONMember(body []byte, name string, value []byte) []byte {
	object, ok := jsonlayout.Scan(body)
	found := membersNamed(object, name)
	switch {
	case value == nil: // a null project file has no member to remove
		return editMembers(body, object, -1, nil, found)
	case !ok: // a null project file
		synced, _ := json.MarshalIndent(map[string]json.RawMessage{name: value}, "", jsonlayout.DefaultIndent)
		return append(synced, '\n')
	case len(found) == 0:
		return object.Append(body, name, value)
	default:
		return editMembers(body, object, found[0], object.Layout.Encode(value), found[1:])
	}
}

// editMembers rewrites the value of the member at index rewrite (none when it
// is negative) to value and removes the members at the ascending indexes
// removed, all after rewrite, each with the separator before it (the first
// member with the one after it), as jsonlayout.Object.Remove does. It scans
// nothing and builds the result in one pass, so any number of duplicates costs
// one copy of body.
func editMembers(body []byte, object jsonlayout.Object, rewrite int, value []byte, removed []int) []byte {
	if len(removed) == 0 && rewrite < 0 {
		return body
	}
	if len(removed) == len(object.Members) { // every member goes
		return jsonlayout.Splice(body, object.Open+1, object.Close, nil)
	}
	type edit struct {
		start, end int
		with       []byte
	}
	var edits []edit
	if rewrite >= 0 {
		m := object.Members[rewrite]
		edits = append(edits, edit{m.ValueStart, m.ValueEnd, value})
	}
	lead := 0 // members removed from the start of the object
	for lead < len(removed) && removed[lead] == lead {
		lead++
	}
	if lead > 0 {
		edits = append(edits, edit{object.Members[0].KeyStart, object.Members[lead].KeyStart, nil})
	}
	for _, i := range removed[lead:] {
		edits = append(edits, edit{object.Members[i-1].ValueEnd, object.Members[i].ValueEnd, nil})
	}
	out := make([]byte, 0, len(body))
	at := 0
	for _, e := range edits {
		out = append(out, body[at:e.start]...)
		out = append(out, e.with...)
		at = e.end
	}
	return append(out, body[at:]...)
}
