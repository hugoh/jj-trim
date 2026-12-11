package review

import (
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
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
		name     string
		key      tea.KeyPressMsg
		wantQuit bool
	}{
		{name: "enter", key: tea.KeyPressMsg{Code: tea.KeyEnter}},
		{name: "q", key: tea.KeyPressMsg{Code: 'q', Text: "q"}},
		{name: "esc", key: tea.KeyPressMsg{Code: tea.KeyEscape}},
		{name: "help", key: tea.KeyPressMsg{Code: '?', Text: "?"}},
		{
			name:     "ctrl+c still quits",
			key:      tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl},
			wantQuit: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := applyingModel(t)

			_, cmd := m.handleKey(tt.key)

			require.Equal(t, tt.wantQuit, cmd != nil)
			require.Equal(t, screenApplying, m.screen)
			require.False(t, m.showHelp)
		})
	}
}
