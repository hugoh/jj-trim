package review

import (
	"context"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/stretchr/testify/require"
)

func applyingModel(t *testing.T) *model {
	t.Helper()

	m := newSingleItemModel(t, Action{Verb: testVerbDelete, Past: testPastDeleted})
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_, _ = m.handleKey(tea.KeyPressMsg{Code: 'd', Text: "d"})
	_, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)

	return m
}

func TestApplyingShowsActivity(t *testing.T) {
	t.Parallel()

	m := applyingModel(t)

	require.Equal(t, screenApplying, m.screen)
	require.Contains(t, m.View().Content, "Applying: delete 1 item(s)")
	require.False(t, m.Idle())

	_, cmd := m.Update(m.spin.Tick())
	require.NotNil(t, cmd, "the spinner keeps ticking")

	_, _ = m.Update(appliedMsg{})
	require.Equal(t, screenApplied, m.screen)

	_, cmd = m.Update(spinner.TickMsg{})
	require.Nil(t, cmd, "the spinner stops once applied")
}

func TestApplyingIgnoresKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{name: "enter", key: tea.KeyPressMsg{Code: tea.KeyEnter}},
		{name: "q", key: tea.KeyPressMsg{Code: 'q', Text: "q"}},
		{name: "esc", key: tea.KeyPressMsg{Code: tea.KeyEscape}},
		{name: "help", key: tea.KeyPressMsg{Code: '?', Text: "?"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := applyingModel(t)

			_, cmd := m.handleKey(tt.key)

			require.Nil(t, cmd)
			require.Equal(t, screenApplying, m.screen)
			require.False(t, m.showHelp)
		})
	}
}

// Quitting at once would report "Nothing done" for a batch that may well
// have been carried out.
func TestApplyingCtrlC_CancelsThenQuits(t *testing.T) {
	t.Parallel()

	m := newSingleItemModel(t, Action{
		Verb: testVerbDelete, Past: testPastDeleted,
		Apply: func(ctx context.Context, _ jj.Runner, _ []string) error {
			<-ctx.Done()

			return ctx.Err()
		},
	})
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.setDecision(0, decisionMarked)
	apply := m.applyCmd()
	m.screen = screenApplying

	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

	_, cmd := m.handleKey(ctrlC)
	require.Nil(t, cmd, "the first ctrl+c only cancels")
	require.Contains(t, m.View().Content, "ctrl+c again")

	_, cmd = m.handleKey(ctrlC)
	require.True(t, isQuit(cmd))

	_, err := m.Outcome()
	require.ErrorIs(t, err, errInterrupted)

	msg, ok := apply().(appliedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, context.Canceled)
	require.ErrorContains(t, msg.err, "jj op log")

	_, _ = m.Update(msg)
	require.Equal(t, screenApplied, m.screen)
}
