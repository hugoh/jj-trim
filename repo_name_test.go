package main

import (
	"context"
	"errors"
	"testing"

	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/stretchr/testify/require"
)

func TestRepoName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		fake *jj.Fake
		want string
	}{
		{
			name: "base of workspace root",
			fake: &jj.Fake{Stdout: map[string]string{jj.Key("root"): "/code/myrepo\n"}},
			want: "myrepo",
		},
		{
			name: "empty when jj fails",
			fake: &jj.Fake{Errs: map[string]error{jj.Key("root"): errors.New("boom")}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, repoName(context.Background(), tt.fake))
		})
	}
}
