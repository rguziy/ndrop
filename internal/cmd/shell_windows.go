//go:build windows

package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rguziy/ndrop/internal/config"
	"github.com/rguziy/ndrop/internal/webui"
	"github.com/spf13/cobra"
)

// newShellCmd builds `ndrop shell install|uninstall` (Windows Explorer).
func newShellCmd() *cobra.Command {
	shell := &cobra.Command{
		Use:   "shell",
		Short: "Integrate ndrop with Windows Explorer",
		Long: `Integrate ndrop with Windows Explorer.

  ndrop shell install     add "Send to → Ndrop" and "Pull from Ndrop"
  ndrop shell uninstall   remove both

"Send to → Ndrop" pushes the selected files and folders (several are packed
into one bundle). "Pull from Ndrop" is in the menu of the empty area of a
folder window and saves what is on the server into that folder; text is
copied to the clipboard instead. On Windows 11 both are under
"Show more options".`,
	}

	shell.AddCommand(
		&cobra.Command{
			Use:   "install",
			Short: "Add the Explorer menu entries for the current user",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, args []string) error { return shellInstall() },
		},
		&cobra.Command{
			Use:   "uninstall",
			Short: "Remove the Explorer menu entries",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, args []string) error { return shellUninstall() },
		},
	)
	return shell
}

func sendToShortcutPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "", fmt.Errorf("APPDATA is not set")
	}
	return filepath.Join(sendToDir(appData), sendToShortcutName), nil
}

// installIcon writes the web UI favicon next to the config and returns its path.
func installIcon() (string, error) {
	data, err := webui.Favicon()
	if err != nil {
		return "", fmt.Errorf("load icon: %w", err)
	}
	path := iconPath(config.DefaultConfigPath())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create icon folder: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write icon: %w", err)
	}
	return path, nil
}

func shellInstall() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate ndrop.exe: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	ico, err := installIcon()
	if err != nil {
		return err
	}

	lnk, err := sendToShortcutPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return fmt.Errorf("create SendTo folder: %w", err)
	}

	ps := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", shortcutScript)
	ps.Env = append(os.Environ(), "NDROP_LNK="+lnk, "NDROP_EXE="+exe, "NDROP_ICO="+ico)
	if out, err := ps.CombinedOutput(); err != nil {
		return fmt.Errorf("create Send to shortcut: %w: %s", err, strings.TrimSpace(string(out)))
	}

	for _, args := range [][]string{
		{"add", pullRegistryKey, "/ve", "/d", pullMenuLabel, "/f"},
		{"add", pullRegistryKey, "/v", "Icon", "/d", ico + ",0", "/f"},
		{"add", pullRegistryKey + `\command`, "/ve", "/d", pullRegistryCommand(exe), "/f"},
	} {
		if err := runReg(args...); err != nil {
			return err
		}
	}

	fmt.Fprintf(os.Stderr, "installed for ndrop at %s\n", exe)
	fmt.Fprintf(os.Stderr, "  push: select files/folders → Show more options → Send to → Ndrop\n")
	fmt.Fprintf(os.Stderr, "  pull: right-click empty space in a folder → Show more options → %s\n", pullMenuLabel)
	return nil
}

func shellUninstall() error {
	lnk, err := sendToShortcutPath()
	if err != nil {
		return err
	}
	if err := os.Remove(lnk); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove Send to shortcut: %w", err)
	}

	// `reg delete` fails when the key is absent; that just means "not installed".
	if exec.Command("reg", "query", pullRegistryKey).Run() == nil {
		if err := runReg("delete", pullRegistryKey, "/f"); err != nil {
			return err
		}
	}

	if err := os.Remove(iconPath(config.DefaultConfigPath())); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove icon: %w", err)
	}

	fmt.Fprintln(os.Stderr, "removed Explorer menu entries")
	return nil
}

func runReg(args ...string) error {
	out, err := exec.Command("reg", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
