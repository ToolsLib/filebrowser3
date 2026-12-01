package cmd

import (
	"encoding/json"
	"os"
	"runtime"
	"testing"
)

func TestEnvironmentNamesMatchLegacyFlags(t *testing.T) {
	// Captured from the v1.1.0 helper before removing its string dependency.
	data, err := os.ReadFile("testdata/environment-flags.json")
	if err != nil {
		t.Fatal(err)
	}
	var original map[string]string
	if err := json.Unmarshal(data, &original); err != nil {
		t.Fatal(err)
	}
	for name, expected := range original {
		if actual := environmentKey(name); actual != expected {
			t.Errorf("flag %q: got %q; existing environment key is %q", name, actual, expected)
		}
	}
}

func TestHomeDirectoryEnvironmentPrecedence(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	got, err := homeDirectory()
	if err != nil || got != os.Getenv("HOME") {
		t.Fatalf("HOME precedence: %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		return
	}
	t.Setenv("HOME", "")
	got, err = homeDirectory()
	if err != nil || got != os.Getenv("USERPROFILE") {
		t.Fatalf("USERPROFILE: %q, %v", got, err)
	}
	t.Setenv("USERPROFILE", "")
	t.Setenv("HOMEDRIVE", "C:")
	t.Setenv("HOMEPATH", `\fixture-home`)
	got, err = homeDirectory()
	if err != nil || got != `C:\fixture-home` {
		t.Fatalf("home drive fallback: %q, %v", got, err)
	}
}
