package main

import "testing"

func hasChoice(list []string, want string) bool {
	for _, c := range list {
		if c == want {
			return true
		}
	}
	return false
}

// The font setting offers the system's own faces, not a short list of the
// original's: a reader who installed a face expects to set a note in it.
func TestTheFontSettingOffersTheSystemsFaces(t *testing.T) {
	choices := settingsFontChoices("TsangerJinKai02")
	if choices[0] != "系统字体" {
		t.Fatalf("the first choice is %q, not the system's own face", choices[0])
	}
	if len(choices) < 10 {
		t.Fatalf("the setting offers %d faces: the system's were not read", len(choices))
	}
	if !hasChoice(choices, "TsangerJinKai02") {
		t.Fatalf("the face the note is set in is not offered: %v", choices[:5])
	}
	// A face the system no longer lists is still choosable, or opening the
	// settings would quietly change the note's type.
	if got := settingsFontChoices("No Such Face 123"); !hasChoice(got, "No Such Face 123") {
		t.Fatal("a face the system does not list was dropped from the choices")
	}
	if got := fontNameOf("系统字体"); got != "" {
		t.Fatalf("系统字体 sets %q, not the engine's own choice", got)
	}
	if got := fontNameOf("Songti SC"); got != "Songti SC" {
		t.Fatalf("a family name became %q", got)
	}
}
