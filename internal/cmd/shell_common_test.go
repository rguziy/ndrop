package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPullRegistryCommand(t *testing.T) {
	got := pullRegistryCommand(`C:\Tools\ndrop\ndrop.exe`)
	want := `"C:\Tools\ndrop\ndrop.exe" pull --save "%V\." --pause-on-error`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestShortcutScriptHasNoDoubleQuotes(t *testing.T) {
	// The script is passed as a single -Command argument; double quotes in it
	// would need fragile escaping.
	if strings.Contains(shortcutScript, `"`) {
		t.Fatalf("shortcut script must not contain double quotes: %s", shortcutScript)
	}
	for _, want := range []string{"CreateShortcut($env:NDROP_LNK)", "push --pause-on-error", "$env:NDROP_ICO", "$s.Save()"} {
		if !strings.Contains(shortcutScript, want) {
			t.Fatalf("shortcut script is missing %q", want)
		}
	}
}

func TestIconPathIsNextToConfig(t *testing.T) {
	cfg := filepath.Join("home", ".config", "ndrop", "ndrop.toml")
	want := filepath.Join("home", ".config", "ndrop", "ndrop.ico")
	if got := iconPath(cfg); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSendToDir(t *testing.T) {
	got := sendToDir(filepath.Join("C:", "Users", "r", "AppData", "Roaming"))
	want := filepath.Join("C:", "Users", "r", "AppData", "Roaming", "Microsoft", "Windows", "SendTo")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
