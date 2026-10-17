package sidebar

import (
	"sort"
	"strings"
)

// Sort modes for SetSortMode.
const (
	// SortSlack keeps the order channels arrive in (Slack's order in
	// Slack-sections mode, bootstrap order otherwise). The default.
	SortSlack = "slack"
	// SortAlpha orders channels within each section by name,
	// case-insensitively and ignoring a leading '#'.
	SortAlpha = "alpha"
)

// SetSortMode sets the baseline ordering within each section. Unknown
// values fall back to SortSlack. Config ":N" annotations and the custom
// per-section order (SetCustomOrder / MoveSelected) still take precedence.
func (m *Model) SetSortMode(mode string) {
	if mode != SortAlpha {
		mode = SortSlack
	}
	if m.sortMode == mode {
		return
	}
	m.sortMode = mode
	m.resort()
}

// SetCustomOrder installs a saved manual order: section key (the same key
// sections are bucketed by — the section name in config mode, the Slack
// section ID in Slack mode) to channel IDs, top first. Within a section
// with a saved order, listed channels come first in list order; channels
// not in the list follow in baseline order (alphabetical under SortAlpha).
// A nil or empty map clears every custom order. The map is copied.
func (m *Model) SetCustomOrder(order map[string][]string) {
	m.customOrder = make(map[string][]string, len(order))
	for k, ids := range order {
		if len(ids) == 0 {
			continue
		}
		m.customOrder[k] = append([]string(nil), ids...)
	}
	m.resort()
}

// CustomOrder returns a copy of the current manual order.
func (m *Model) CustomOrder() map[string][]string {
	out := make(map[string][]string, len(m.customOrder))
	for k, ids := range m.customOrder {
		out[k] = append([]string(nil), ids...)
	}
	return out
}

// MoveSelected moves the selected channel one visible row up (dir < 0)
// or down (dir > 0) within its section. On the first move in a section
// the section's current display order is snapshotted so the other
// channels keep their places. Returns false (and changes nothing) when
// no channel is selected or the channel is already at the section's
// top/bottom edge.
func (m *Model) MoveSelected(dir int) bool {
	sel, ok := m.SelectedItem()
	if !ok || dir == 0 {
		return false
	}
	section := m.sectionFor(sel)

	// Full section order (including channels hidden by the staleness
	// filter) so a snapshot never forgets a channel.
	var all []int
	for i, it := range m.items {
		if m.sectionFor(it) == section {
			all = append(all, i)
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return m.lessWithin(section, all[a], all[b]) })

	visible := make(map[int]bool, len(m.filtered))
	for _, idx := range m.filtered {
		visible[idx] = true
	}
	pos := -1
	for p, idx := range all {
		if m.items[idx].ID == sel.ID {
			pos = p
			break
		}
	}
	if pos < 0 {
		return false
	}
	// Nearest visible neighbour in the move direction.
	step := 1
	if dir < 0 {
		step = -1
	}
	target := -1
	for p := pos + step; p >= 0 && p < len(all); p += step {
		if visible[all[p]] {
			target = p
			break
		}
	}
	if target < 0 {
		return false
	}

	ids := make([]string, 0, len(all))
	for _, idx := range all {
		ids = append(ids, m.items[idx].ID)
	}
	moved := ids[pos]
	ids = append(ids[:pos], ids[pos+1:]...)
	// After removal, inserting at target lands the channel just past
	// the neighbour in either direction.
	ids = append(ids[:target], append([]string{moved}, ids[target:]...)...)

	if m.customOrder == nil {
		m.customOrder = map[string][]string{}
	}
	m.customOrder[section] = ids
	m.resort()
	return true
}

// resort re-sorts the visible list after an ordering input changed,
// keeping the cursor on the same logical row.
func (m *Model) resort() {
	key, hadKey := m.currentCursorKey()
	m.rebuildFilter()
	m.rebuildNavWithCursor(key, hadKey)
	m.cacheValid = false
	m.dirty()
}

// lessWithin orders two items (indices into m.items) of the same section:
//  1. custom (manual) order: listed channels first, in list order;
//  2. Slack stars section: channels before conversations;
//  3. config ":N" annotations: annotated first, lower N wins;
//  4. SortAlpha: case-insensitive name, leading '#' ignored;
//  5. input order.
func (m *Model) lessWithin(section string, ia, ib int) bool {
	if order := m.customRank(section); order != nil {
		ra, okA := order[m.items[ia].ID]
		rb, okB := order[m.items[ib].ID]
		if okA != okB {
			return okA
		}
		if okA && ra != rb {
			return ra < rb
		}
	}
	if m.starSections[section] {
		ca := m.items[ia].Type == "channel" || m.items[ia].Type == "private"
		cb := m.items[ib].Type == "channel" || m.items[ib].Type == "private"
		if ca != cb {
			return ca
		}
	}
	oa, ob := m.items[ia].ChannelOrder, m.items[ib].ChannelOrder
	if (oa > 0) != (ob > 0) {
		return oa > 0
	}
	if oa != ob {
		return oa < ob
	}
	if m.sortMode == SortAlpha {
		ka, kb := alphaKey(m.items[ia].Name), alphaKey(m.items[ib].Name)
		if ka != kb {
			return ka < kb
		}
	}
	return ia < ib
}

// customRank returns the position map for a section's saved order,
// building and memoising it on first use within a rebuild.
func (m *Model) customRank(section string) map[string]int {
	ids, ok := m.customOrder[section]
	if !ok {
		return nil
	}
	if r, ok := m.customRankCache[section]; ok {
		return r
	}
	r := make(map[string]int, len(ids))
	for i, id := range ids {
		if _, dup := r[id]; !dup {
			r[id] = i
		}
	}
	if m.customRankCache == nil {
		m.customRankCache = map[string]map[string]int{}
	}
	m.customRankCache[section] = r
	return r
}

// alphaKey is the SortAlpha comparison key for a channel name.
func alphaKey(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "#"))
}
