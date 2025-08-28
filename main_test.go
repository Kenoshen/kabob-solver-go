package main

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSolve(t *testing.T) {
	testCases := []struct {
		in  string
		out string
		win bool
	}{
		{
			in:  ``,
			out: ``,
			win: true,
		},
		{
			in:  `@`,
			out: `@`,
			win: true,
		},
		{
			in:  `@.`,
			out: `@.`,
			win: true,
		},
		{
			in:  `@.T`,
			out: `@.T`,
			win: true,
		},
		{
			in: `..
@.
.T`,
			out: `..
.@
.T`,
			win: true,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%d", i), func(t *testing.T) {
			t.Parallel()
			b, err := FromString(tc.in)
			require.NoError(t, err, "failed to parse")
			require.NotNil(t, b, "board is nil")
			b.Solve(false)
			require.Equal(t, tc.win, b.Win)
			if b.Win {
				require.Equal(t, tc.out, b.String(false))
			}
		})
	}
}
