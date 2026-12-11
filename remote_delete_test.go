package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/stretchr/testify/require"
)

func TestRemoteBookmarkDeletion(t *testing.T) {
	tests := []struct {
		name         string
		hook         string
		body         string
		wantErr      bool
		wantBranches []string
	}{
		{
			name:         "one push for all bookmarks on a remote",
			hook:         "pre-receive",
			body:         "echo push >>pushes",
			wantBranches: []string{branchMain, branchOpen, branchReused},
		},
		{
			name:    "rejected push leaves everything as it was",
			hook:    "pre-receive",
			body:    "exit 1",
			wantErr: true,
			wantBranches: []string{
				branchDone,
				branchMain,
				branchOpen,
				"reused",
				"squashed",
				branchTip,
			},
		},
		{
			name:         "one rejected ref leaves no pending deletion",
			hook:         "update",
			body:         `[ "$1" != refs/heads/tip ]`,
			wantErr:      true,
			wantBranches: []string{branchMain, branchOpen, branchReused, branchTip},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, remote := repoWithRemoteOnlyBookmarks(t)
			ctx := context.Background()
			r := jj.ExecRunner{Repository: dir}

			merged, probably, err := remoteBookmarks(ctx, r, defaultTrunkRevset, nil)
			require.NoError(t, err)

			all := slices.Concat(merged, probably)
			hook := filepath.Join(remote, "hooks", tt.hook)
			//nolint:gosec // a hook has to be executable
			require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\n"+tt.body+"\n"), 0o700))

			err = bookmarkDeleter(all)(ctx, r, remoteIDs(all))

			require.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			require.ElementsMatch(t, tt.wantBranches, lines(remoteBranches(t, remote)))
			require.NotContains(
				t,
				mustRun(t, dir, "jj", "bookmark", "list", "--all-remotes"),
				"(deleted)",
			)

			if !tt.wantErr {
				//nolint:gosec // path inside the test's temp dir
				pushes, err := os.ReadFile(filepath.Join(remote, "pushes"))
				require.NoError(t, err)
				require.Equal(t, []string{"push"}, lines(string(pushes)))
			}
		})
	}
}
