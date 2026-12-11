package browse

import (
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

type tickRecorder struct{ ticks *int }

func (tickRecorder) Init() tea.Cmd  { return nil }
func (tickRecorder) View() tea.View { return tea.NewView("") }

func (r tickRecorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(spinner.TickMsg); ok {
		*r.ticks++
	}

	return r, nil
}

func TestSpinnerTicksReachChild(t *testing.T) {
	t.Parallel()

	ticks := 0
	m := &model{screen: screenChild, child: tickRecorder{ticks: &ticks}}

	_, _ = m.Update(spinner.TickMsg{})

	require.Equal(t, 1, ticks)
}
