package browse

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/hugoh/jj-trim/internal/trimconfig"
	"github.com/stretchr/testify/require"
)

// An invalid trunk revset used to end the whole session.
func TestApplyFilters_LoadErrorReturnsToForm(t *testing.T) {
	t.Parallel()

	fake := deleteOneItemFake(t)
	opts := deleteOneItemOpts(fake)
	good := opts.Bookmarks
	opts.Bookmarks = func(ctx context.Context, r jj.Runner, cfg trimconfig.Config) (Session, error) {
		if cfg.Trunk == "bad(" {
			return Session{}, &jj.ExecError{
				Args: []string{"log"}, Err: errors.New("exit status 1"),
				Stderr: "Error: Failed to parse revset\n",
			}
		}

		return good(ctx, r, cfg)
	}

	m := loadedModel(t, buildModel(t.Context(), fake, trimconfig.Config{}, opts))
	m = applyDeleteThenDismiss(t, m)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = driveLoad(t, asModel(t, next), cmd)

	_, _ = m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	require.Equal(t, screenFilters, m.screen)
	m.filters.fields[0].SetValue("bad(")

	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd = m.Update(drainForSessionLoaded(t, cmd))
	require.Nil(t, cmd, "must not quit")
	require.Equal(t, screenFilters, m.screen)
	require.Contains(t, m.View().Content, "error: Failed to parse revset")
	require.Equal(t, "bad(", m.filters.fields[0].Value(), "the input is kept for correcting")
	require.Empty(t, m.cfg.Trunk)

	result, err := resultFromFinishedModel(m)
	require.NoError(t, err)
	require.Equal(t, []string{testOpID}, result.OpIDs, "earlier batches are still reported")

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Equal(t, screenChild, m.screen)
}

func TestFiltersForm_RejectsNegativeStaleAfter(t *testing.T) {
	t.Parallel()

	f := newFiltersForm(ModeBookmarks, trimconfig.Config{})
	f.fields[2].SetValue("-1h")

	_, err := f.apply(trimconfig.Config{})
	require.ErrorIs(t, err, errNegative)
}

func TestTab_WithMarksWarnsBeforeDiscarding(t *testing.T) {
	t.Parallel()

	fake := deleteOneItemFake(t)
	m := loadedModel(t, buildModel(t.Context(), fake, trimconfig.Config{}, deleteOneItemOpts(fake)))
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.Equal(t, screenChild, m.screen)
	require.Equal(t, ModeCommits, m.mode)

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.Equal(t, screenLoading, m.screen)
}
