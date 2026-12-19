package cli

import (
	"slices"
	"testing"
)

func TestParseFlagsPositionalArgumentError(t *testing.T) {
	testCases := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "args with equals argument",
			args:     []string{"--args=foo", "."},
			expected: "flag `--args' cannot have an argument",
		},
		{
			name:     "jsonargs with equals argument",
			args:     []string{"--jsonargs=1", "."},
			expected: "flag `--jsonargs' cannot have an argument",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var opts flagopts
			_, err := parseFlags(tc.args, &opts)
			if err == nil {
				t.Fatalf("expected error %q, got nil", tc.expected)
			}
			if err.Error() != tc.expected {
				t.Errorf("got error %q, expected %q", err.Error(), tc.expected)
			}
		})
	}
}

func TestParseFlagsDoesNotMutateInput(t *testing.T) {
	testCases := [][]string{
		{"--indent=4", "."},
		{"--arg=k", "v", "."},
		{"-Ldir", "."},
		{"-L=dir", "."},
	}

	for _, orig := range testCases {
		args := slices.Clone(orig)
		var opts flagopts
		if _, err := parseFlags(args, &opts); err != nil {
			t.Fatalf("parseFlags(%v) unexpected error: %v", orig, err)
		}
		if !slices.Equal(args, orig) {
			t.Errorf("parseFlags mutated input slice: got %v, expected %v", args, orig)
		}
	}
}
