package cmd

import (
	"path/filepath"
)

// Pieces of the Windows Explorer integration that are plain data. They live in
// an untagged file so they can be unit-tested on every OS.

const (
	// sendToShortcutName is the file name of the "Send to" shortcut; Explorer
	// shows it without the extension, i.e. "Send to → Ndrop".
	sendToShortcutName = "Ndrop.lnk"

	// pullMenuLabel is the text of the folder-background menu entry.
	pullMenuLabel = "Pull from Ndrop"

	// pullRegistryKey is the per-user (no admin needed) context-menu key for
	// the empty area of a folder window.
	pullRegistryKey = `HKCU\Software\Classes\Directory\Background\shell\Ndrop`
)

// shortcutScript creates the Send to shortcut. Paths are passed through the
// NDROP_LNK, NDROP_EXE and NDROP_ICO environment variables so no quoting is needed. Send
// to appends every selected path to Arguments, so one process receives the
// whole selection.
const shortcutScript = `$ws = New-Object -ComObject WScript.Shell; ` +
	`$s = $ws.CreateShortcut($env:NDROP_LNK); ` +
	`$s.TargetPath = $env:NDROP_EXE; ` +
	`$s.Arguments = 'push --pause-on-error'; ` +
	`$s.IconLocation = $env:NDROP_ICO + ',0'; ` +
	`$s.Description = 'Push to ndrop'; ` +
	`$s.Save()`

// iconFileName is the icon (taken from the web UI favicon) that install writes
// next to the client config; ndrop.exe itself has no embedded icon.
const iconFileName = "ndrop.ico"

// iconPath returns where the menu icon is stored, next to the config file.
func iconPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), iconFileName)
}

// sendToDir returns the per-user "Send to" folder.
func sendToDir(appData string) string {
	return filepath.Join(appData, "Microsoft", "Windows", "SendTo")
}

// pullRegistryCommand is the command stored under the menu key. %V is the
// folder the user right-clicked in. It is written as "%V\." so that a drive
// root such as D:\ does not end the quoted argument with \" (which the Windows
// command-line parser would read as an escaped quote); pull cleans the path.
func pullRegistryCommand(exe string) string {
	return `"` + exe + `" pull --save "%V\." --pause-on-error`
}
