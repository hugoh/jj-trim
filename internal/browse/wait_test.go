package browse_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

// waitTimeout bounds how long a test waits for the TUI to reach a state.
const waitTimeout = 5 * time.Second

// termWidth and termHeight size the teatest program.
const (
	termWidth  = 100
	termHeight = 30
)

// testModel is a teatest.TestModel that can also report the model's
// current View, for waitFor.
type testModel struct {
	*teatest.TestModel

	nextProbe atomic.Uint64

	mu      sync.Mutex
	probeID uint64
	view    string
}

// probeMsg asks the program's filter to snapshot the model's View. It is
// dropped by the filter, so the model never sees it.
type probeMsg struct{ id uint64 }

func newProbedTestModel(t *testing.T, m tea.Model) *testModel {
	t.Helper()

	tm := &testModel{}
	tm.TestModel = teatest.NewTestModel(t, m,
		teatest.WithInitialTermSize(termWidth, termHeight),
		teatest.WithProgramOptions(tea.WithFilter(tm.filter)),
	)

	return tm
}

// filter runs on the program's event loop, so m.View() reflects every
// message sent before the probe — no data race with Update.
func (tm *testModel) filter(m tea.Model, msg tea.Msg) tea.Msg {
	p, ok := msg.(probeMsg)
	if !ok {
		return msg
	}

	view := ansi.Strip(m.View().Content)

	tm.mu.Lock()
	tm.probeID, tm.view = p.id, view
	tm.mu.Unlock()

	return nil
}

// waitFor polls until cond holds for the model's *View* — what the screen
// shows — rather than for the bytes written to the terminal.
//
// Matching the raw output was flaky: Bubble Tea's renderer only emits
// cells that changed since the last frame, so toggling the tab bar from
// " Bookmarks  [Commits]" to "[Bookmarks]  Commits " writes just the moved
// brackets, because "Bookmarks" is already on screen. Whether
// "[Bookmarks]" ever appeared whole in the stream depended on whether a
// loading frame happened to render in between.
//
// Only views captured after this call starts count, so a stale view from
// before the last tm.Send can't satisfy cond.
func waitFor(t *testing.T, tm *testModel, cond func(view []byte) bool) {
	t.Helper()

	first := tm.nextProbe.Load() + 1
	deadline := time.Now().Add(waitTimeout)

	for {
		tm.Send(probeMsg{id: tm.nextProbe.Add(1)})
		time.Sleep(10 * time.Millisecond)

		tm.mu.Lock()
		id, view := tm.probeID, tm.view
		tm.mu.Unlock()

		if id >= first && cond([]byte(view)) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("waitFor: condition not met after %s. View:\n%s", waitTimeout, view)
		}
	}
}
