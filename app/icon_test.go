package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMacOSIconConfigurationAndOriginalArtwork(t *testing.T) {
	var config struct {
		MacOS struct {
			Icon string `json:"icon"`
		} `json:"macos"`
	}
	b, err := os.ReadFile("../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &config); err != nil {
		t.Fatal(err)
	}
	if config.MacOS.Icon != "app/resources/app.icns" {
		t.Fatalf("missing macOS app icon: %q", config.MacOS.Icon)
	}
	icon, err := os.ReadFile(filepath.Join("..", config.MacOS.Icon))
	if err != nil {
		t.Fatal(err)
	}
	if len(icon) < 8 || string(icon[:4]) != "icns" || int(binary.BigEndian.Uint32(icon[4:8])) != len(icon) {
		t.Fatal("invalid ICNS resource")
	}
	const original = "6b1ec065dfff1fd057cac3d6fde1a4ce0f0ec8a1c1b690397db765e201484f25"
	if digest(icon) != original {
		t.Fatal("app icon differs from original Swift Yaji artwork")
	}
}
