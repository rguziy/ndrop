package cmd

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rguziy/ndrop/internal/client"
	"github.com/rguziy/ndrop/internal/crypto"
	"github.com/spf13/cobra"
)

func newPullCmd(globals *globalFlags) *cobra.Command {
	var (
		flagClipboard bool
		flagSaveDir   string
		flagStdout    bool
		flagForce     bool
	)

	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull content from the shared buffer",
		Long: `Pull content from the shared buffer.

Output options are mutually exclusive.

If a file or folder with the same name already exists, the new one is saved
with a "-1", "-2", ... suffix (report.pdf → report-1.pdf). Use --force to
overwrite an existing file instead. Folders are never merged.

With --save, a text entry is copied to the system clipboard instead.
A bundle (several files/folders pushed together) is unpacked into the target
directory: files become files, folders become folders.

Examples:
  ndrop pull                         # text → stdout (default)
  ndrop pull --clipboard             # text → system clipboard
  ndrop pull --save ./downloads/     # file/folder/bundle → save to directory
  ndrop pull --stdout                # raw bytes → stdout (pipe-friendly)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(globals)
			if err != nil {
				return err
			}

			// Validate flag combinations.
			flagCount := 0
			for _, f := range []bool{flagClipboard, flagSaveDir != "", flagStdout} {
				if f {
					flagCount++
				}
			}
			if flagCount > 1 {
				return fmt.Errorf("--clipboard, --save, and --stdout are mutually exclusive")
			}

			cl := client.New(cfg.Server.URL, cfg.Server.APIKey, cfg.TimeoutSeconds)
			resp, err := cl.Pull()
			if err != nil {
				return err
			}

			if resp == nil {
				fmt.Fprintln(os.Stderr, "buffer is empty or expired")
				if globals.PauseOnError {
					waitForEnter()
				}
				return nil
			}

			// Decrypt.
			plaintext, err := crypto.Decrypt(cfg.Server.APIKey, resp.Data, resp.Nonce)
			if err != nil {
				return fmt.Errorf("decrypt: %w", err)
			}

			// Route output based on flags.
			switch {
			case flagStdout:
				_, err = os.Stdout.Write(plaintext)
				return err

			case flagClipboard:
				return writeToClipboard(plaintext)

			case flagSaveDir != "":
				if resp.Type == client.EntryTypeText {
					return copyTextToClipboard(plaintext)
				}
				return savePayload(plaintext, resp, cleanDir(flagSaveDir), flagForce)

			default:
				// Default behaviour depends on type.
				if resp.Type == client.EntryTypeFile || resp.Type == client.EntryTypeFolder || resp.Type == client.EntryTypeBundle {
					// For files, folders and bundles default to saving in the configured dir.
					saveDir := cfg.Pull.DefaultSaveDir
					if saveDir == "" {
						saveDir = "."
					}
					return savePayload(plaintext, resp, cleanDir(saveDir), flagForce)
				}
				// Text → stdout.
				_, err = fmt.Fprint(os.Stdout, string(plaintext))
				return err
			}
		},
	}

	cmd.Flags().BoolVar(&flagClipboard, "clipboard", false, "write text to system clipboard")
	cmd.Flags().StringVar(&flagSaveDir, "save", "", "save file or folder to this directory")
	cmd.Flags().BoolVar(&flagStdout, "stdout", false, "write raw bytes to stdout")
	cmd.Flags().BoolVar(&flagForce, "force", false, "overwrite an existing file instead of adding a -N suffix")

	return cmd
}

// cleanDir expands "~" and normalises a user supplied directory.
func cleanDir(path string) string {
	return filepath.Clean(expandHome(path))
}

// clipboardWrite is swapped out in tests.
var clipboardWrite = writeToClipboard

// copyTextToClipboard is the --save behaviour for text entries.
func copyTextToClipboard(text []byte) error {
	if err := clipboardWrite(text); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "text copied to clipboard (%d bytes)\n", len(text))
	return nil
}

func savePayload(plaintext []byte, resp *client.PullResponse, dir string, force bool) error {
	switch resp.Type {
	case client.EntryTypeFolder:
		return saveFolder(plaintext, resp, dir)
	case client.EntryTypeBundle:
		return saveBundle(plaintext, resp, dir, force)
	default:
		return saveFile(plaintext, resp, dir, force)
	}
}

// saveFile writes plaintext to dir/<name>, creating the directory if needed.
// An existing file is never replaced unless force is set; a "-N" suffix is
// added to the new file's name instead.
func saveFile(plaintext []byte, resp *client.PullResponse, dir string, force bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %q: %w", dir, err)
	}

	name := safeOutputName(resp.Name, "ndrop-download")

	f, dest, err := createUniqueFile(dir, name, 0o644, force)
	if err != nil {
		return err
	}
	if _, err := f.Write(plaintext); err != nil {
		f.Close()
		if !force {
			os.Remove(dest)
		}
		return fmt.Errorf("write file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	fmt.Fprintf(os.Stderr, "saved %q (%d bytes)\n", dest, len(plaintext))
	return nil
}

// saveFolder extracts a zip archive into a unique dir/<name> directory.
func saveFolder(plaintext []byte, resp *client.PullResponse, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %q: %w", dir, err)
	}

	name := safeOutputName(resp.Name, "ndrop-folder")

	dest, err := createUniqueDir(dir, name)
	if err != nil {
		return err
	}

	if err := unzipSecure(plaintext, dest); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "saved folder %q (%d bytes)\n", dest, len(plaintext))
	return nil
}

func safeOutputName(name, fallback string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(filepath.Clean(filepath.FromSlash(name)))
	if name == "." || name == string(os.PathSeparator) || name == "" {
		return fallback
	}
	return platformName(name)
}

func unzipSecure(data []byte, dest string) error {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("read folder archive: %w", err)
	}

	destClean, err := filepath.Abs(filepath.Clean(dest))
	if err != nil {
		return fmt.Errorf("resolve destination: %w", err)
	}

	for _, file := range reader.File {
		if err := extractZipEntry(destClean, file.Name, file); err != nil {
			return err
		}
	}

	return nil
}

// extractZipEntry writes one archive entry to destClean/relName. relName is
// validated against path traversal; existing files are never overwritten.
func extractZipEntry(destClean, relName string, file *zip.File) error {
	target, err := secureZipTarget(destClean, relName)
	if err != nil {
		return err
	}

	mode := file.Mode()
	if mode&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe archive entry %q: symlinks are not allowed", file.Name)
	}

	if file.FileInfo().IsDir() {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return fmt.Errorf("create directory %q: %w", target, err)
		}
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create directory %q: %w", filepath.Dir(target), err)
	}

	src, err := file.Open()
	if err != nil {
		return fmt.Errorf("open archive entry %q: %w", file.Name, err)
	}

	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		src.Close()
		return fmt.Errorf("write archive entry %q: %w", file.Name, err)
	}

	_, copyErr := io.Copy(dst, src)
	closeSrcErr := src.Close()
	closeDstErr := dst.Close()
	if copyErr != nil {
		return fmt.Errorf("write archive entry %q: %w", file.Name, copyErr)
	}
	if closeSrcErr != nil {
		return fmt.Errorf("close archive entry %q: %w", file.Name, closeSrcErr)
	}
	if closeDstErr != nil {
		return fmt.Errorf("close file %q: %w", target, closeDstErr)
	}
	return nil
}

func secureZipTarget(dest, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || filepath.IsAbs(name) {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}

	cleanName := filepath.Clean(filepath.FromSlash(name))
	if cleanName == "." || cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}
	cleanName = platformPath(cleanName)

	target := filepath.Join(dest, cleanName)
	targetClean, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return "", fmt.Errorf("resolve archive entry %q: %w", name, err)
	}

	if targetClean != dest && !strings.HasPrefix(targetClean, dest+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}

	return targetClean, nil
}

// expandHome replaces a leading ~ with the user home directory.
func expandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[1:])
}
