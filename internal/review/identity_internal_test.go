package review

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/stretchr/testify/require"
)

func TestLeave_WarnsOnceWithMarks(t *testing.T) {
	t.Parallel()

	m := manyItemsModel(t, 2, 120, 24)

	leave, handled := m.Leave("tab")
	require.True(t, handled)
	require.True(t, leave, "nothing to lose")

	m.setDecision(0, decisionMarked)
	require.False(t, m.Idle())

	leave, handled = m.Leave("tab")
	require.True(t, handled)
	require.False(t, leave)
	require.Contains(t, m.tally(), "tab again to discard")

	leave, _ = m.Leave("f")
	require.False(t, leave, "the warning for one key doesn't confirm another")

	leave, _ = m.Leave("f")
	require.True(t, leave)

	m.openConfirm()

	_, handled = m.Leave("tab")
	require.False(t, handled)
}

func TestDetailFetched_IgnoresOtherModelsAndEarlierLists(t *testing.T) {
	t.Parallel()

	previous := manyItemsModel(t, 2, 80, 24)
	m := manyItemsModel(t, 2, 80, 24)

	_, _ = m.Update(detailFetchedMsg{cache: previous.detailCache, index: 0, content: "other"})
	require.Empty(t, m.detailCache.byIndex)

	stale := m.detailCache
	m.lastBatch = appliedMsg{result: Result{
		Applied: []classify.Candidate{m.items[0].Candidate},
	}}
	_ = m.pruneApplied()
	_, _ = m.Update(detailFetchedMsg{cache: stale, index: 0, content: "removed item"})
	require.Empty(t, m.detailCache.byIndex)
}

func TestPruneApplied_KeepsOtherItemsOfTheSameChange(t *testing.T) {
	t.Parallel()

	local := classify.Candidate{ChangeID: "x", CommitID: "1", LocalBookmarks: []string{"a"}}
	remote := classify.Candidate{
		ChangeID: "x", CommitID: "1",
		RemoteBookmarks: []classify.RemoteRef{{Name: "b", Remote: "origin"}},
	}
	divergent := classify.Candidate{ChangeID: "x", CommitID: "2", LocalBookmarks: []string{"a"}}

	candidates := []classify.Candidate{local, remote, divergent}
	items := make([]Item, 0, len(candidates))

	for _, c := range candidates {
		items = append(items, Item{
			IDs: []string{"id"}, Candidate: c,
			Legend: classify.LegendEntry{Reason: classify.ReasonMerged},
		})
	}

	m := newModel(t.Context(), nil, items, Action{Verb: testVerbDelete}, noopFetch)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.lastBatch = appliedMsg{result: Result{Applied: []classify.Candidate{local}}}
	_ = m.pruneApplied()

	require.Len(t, m.items, 2)
	require.Equal(t, remote, m.items[0].Candidate)
	require.Equal(t, divergent, m.items[1].Candidate)
}
