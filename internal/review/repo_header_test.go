package review_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/hugoh/jj-trim/internal/review"
	"github.com/stretchr/testify/require"
)

func TestHeadingShowsRepoName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []review.Option
		want string
	}{
		{
			name: "with repo",
			opts: []review.Option{review.WithRepo("myrepo")},
			want: "jj-trim review · myrepo ",
		},
		{name: "without repo", want: "jj-trim review "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := review.NewModel(
				t.Context(), &jj.Fake{}, nil,
				review.Action{Verb: "delete", Past: pastDeleted}, nil, tt.opts...,
			)
			m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})

			require.Contains(t, m.View().Content, tt.want)
		})
	}
}
