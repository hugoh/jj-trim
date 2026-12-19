package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/hugoh/jj-trim/internal/review"
	"github.com/stretchr/testify/require"
)

func TestReportReview(t *testing.T) {
	deleted := review.Result{
		Applied: []classify.Candidate{{
			CommitID:        "abc",
			RemoteBookmarks: []classify.RemoteRef{{Name: "gone", Remote: "origin"}},
		}},
		OpIDs: []string{"op1"},
	}
	boom := errors.New("boom")

	tests := []struct {
		name    string
		result  review.Result
		err     error
		want    []string
		wantNot string
	}{
		{
			name:   "an error still reports what was done",
			result: deleted,
			err:    boom,
			want:   []string{"--named gone=abc", "jj op revert op1"},
		},
		{name: "an error with nothing done", err: boom, wantNot: "Nothing done"},
		{name: "nothing done", want: []string{"Nothing done"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			err := reportReview(&out, tt.result, tt.err)

			require.ErrorIs(t, err, tt.err)

			for _, want := range tt.want {
				require.Contains(t, out.String(), want)
			}

			if tt.wantNot != "" {
				require.NotContains(t, out.String(), tt.wantNot)
			}
		})
	}
}
