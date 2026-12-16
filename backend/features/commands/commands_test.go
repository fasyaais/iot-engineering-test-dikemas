package commands

import "testing"

func TestNormalizeCommand(t *testing.T) {
	cases := []struct {
		input    string
		expected string
		ok       bool
	}{
		{"START", "START", true},
		{" start ", "START", true},
		{"Stop", "STOP", true},
		{"reset", "RESET", true},
		{"OPEN_VALVE", "", false},
		{"", "", false},
		{"START; DROP TABLE", "", false},
	}

	for _, tc := range cases {
		actual, ok := normalizeCommand(tc.input)
		if ok != tc.ok || actual != tc.expected {
			t.Fatalf("normalizeCommand(%q) = (%q, %v), want (%q, %v)",
				tc.input, actual, ok, tc.expected, tc.ok)
		}
	}
}
