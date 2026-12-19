package review_test

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/hugoh/jj-trim/internal/review"
	"github.com/stretchr/testify/require"
)

func TestReview_PartialFailure_RecordsWhatWasDone(t *testing.T) {
	t.Parallel()

	gone := classify.RemoteRef{Name: "gone", Remote: "origin"}
	kept := classify.RemoteRef{Name: "kept", Remote: "origin"}
	items := []review.Item{{
		IDs: []string{gone.String(), kept.String()},
		Candidate: classify.Candidate{
			ChangeID:        "w",
			RemoteBookmarks: []classify.RemoteRef{gone, kept},
		},
		Legend: classify.LegendEntry{ChangeIDShort: "w", Reason: classify.ReasonMerged},
	}}
	action := review.Action{
		Verb: verbDelete, Past: pastDeleted,
		Apply: func(context.Context, jj.Runner, []string) error {
			return &review.PartialError{Done: []string{gone.String()}, Err: errors.New("boom")}
		},
	}
	tm := newTestModel(t, &jj.Fake{}, items, action)
	markAndConfirm(t, tm, tea.KeyPressMsg{Code: 'd'})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	waitForApplied(t, tm)
	tm.Send(tea.KeyPressMsg{Code: 'q'})

	fs, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(review.FinishedSession)
	require.True(t, ok)

	result, err := fs.Outcome()

	require.ErrorContains(t, err, "boom")
	require.Empty(t, result.OpIDs, "a failed batch has no operation worth reverting")
	require.Len(t, result.Applied, 1)
	require.Equal(t, []string{gone.String()}, result.Applied[0].RemoteIDs())
}

func TestReview_PartialFailure_KeepsOnlyWhatFailed(t *testing.T) {
	t.Parallel()

	var calls [][]string

	action := review.Action{
		Verb: verbDelete, Past: pastDeleted,
		Apply: func(_ context.Context, _ jj.Runner, ids []string) error {
			calls = append(calls, ids)

			return &review.PartialError{Done: []string{"gone@origin"}, Err: errors.New("boom")}
		},
	}
	items := []review.Item{{
		IDs:       []string{"gone@origin", "kept@origin"},
		Candidate: classify.Candidate{ChangeID: "w"},
		Legend:    classify.LegendEntry{ChangeIDShort: "w", Reason: classify.ReasonMerged},
	}}
	m := review.NewModel(t.Context(), &jj.Fake{}, items, action, noopFetch)

	press := func(code rune) {
		var cmd tea.Cmd

		m, cmd = m.Update(tea.KeyPressMsg{Code: code})
		if code == tea.KeyEnter && cmd != nil {
			if batch, ok := cmd().(tea.BatchMsg); ok {
				for _, c := range batch {
					m, _ = m.Update(c())
				}
			}
		}
	}

	press('d')
	press(tea.KeyEnter) // confirm screen
	press(tea.KeyEnter) // apply
	press(tea.KeyEscape)
	press(tea.KeyEnter)
	press(tea.KeyEnter)

	require.Len(t, calls, 2)
	require.Equal(t, []string{"kept@origin"}, calls[1])
}
