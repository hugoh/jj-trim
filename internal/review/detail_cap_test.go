package review

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCapDetail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		in    string
		check func(t *testing.T, out string)
	}{
		{
			name: "short content is untouched",
			in:   "line one\nline two\n",
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.Equal(t, "line one\nline two\n", out)
			},
		},
		{
			name: "a huge single line is cut to the max width",
			in:   "head\n" + strings.Repeat("x", 800_000) + "\ntail",
			check: func(t *testing.T, out string) {
				t.Helper()

				for line := range strings.SplitSeq(out, "\n") {
					require.LessOrEqual(t, ansi.StringWidth(line), maxDetailLineWidth)
				}

				assert.Contains(t, out, "head")
				assert.Contains(t, out, "tail")
			},
		},
		{
			name: "too many lines are cut with a notice",
			in:   strings.Repeat("l\n", maxDetailLines*3),
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.LessOrEqual(t, strings.Count(out, "\n"), maxDetailLines+2)
				assert.Contains(t, out, "truncated")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.check(t, capDetail(tt.in))
		})
	}
}

func TestHandleDetailFetched_CapsHugeContent(t *testing.T) {
	t.Parallel()

	m := newSingleItemModel(t, Action{Verb: testVerbDelete, Past: testPastDeleted})

	_, _ = m.handleDetailFetched(
		detailFetchedMsg{cache: m.detailCache, index: 0, content: strings.Repeat("x", 1_000_000)},
	)

	require.Less(t, len(m.detailCache.byIndex[0]), 100_000)
}
