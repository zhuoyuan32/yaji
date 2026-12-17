package main

import "testing"

// Reveal's line spec names the lines to band: groups apart by "|", ranges by
// "-", and repeats collapse.
func TestRevealLineSpec(t *testing.T) {
	cases := []struct {
		info string
		want []int
	}{
		{"swift [1|2-4|5-7|8]", []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{"go [2,4-5]", []int{2, 4, 5}},
		{"go [1|1]", []int{1}},
		{"go", nil},
		{"go []", nil},
		{"go [x-y]", nil},
		{"go [5-2]", nil},
	}
	for _, tc := range cases {
		got := revealLineSpec(tc.info)
		if len(got) != len(tc.want) {
			t.Fatalf("revealLineSpec(%q) = %v, want %v", tc.info, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("revealLineSpec(%q) = %v, want %v", tc.info, got, tc.want)
			}
		}
	}
}
