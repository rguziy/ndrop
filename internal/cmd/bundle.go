package cmd

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rguziy/ndrop/internal/client"
)

// bundleName is the entry name used for bundle transfers. It is only a label:
// the real names are the top-level entries inside the zip.
const bundleName = "bundle"

// zipBundle packs several files and/or folders into one zip. Every selected
// item becomes a top-level entry named after its base name (files as files,
// folders with their whole tree). Name clashes between selected items get a
// "-N" suffix. Symlinks are skipped, like in folder transfers.
func zipBundle(paths []string) (data []byte, items int, err error) {
	var missing []string
	for _, p := range paths {
		if _, statErr := os.Lstat(p); statErr != nil {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return nil, 0, fmt.Errorf("not found: %s", strings.Join(missing, ", "))
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	used := map[string]bool{}
	skipped := 0

	for _, p := range paths {
		abs, absErr := filepath.Abs(p)
		if absErr != nil {
			return nil, 0, fmt.Errorf("resolve %q: %w", p, absErr)
		}
		base := filepath.Base(abs)
		if base == "." || base == string(os.PathSeparator) {
			return nil, 0, fmt.Errorf("cannot push %q: it has no name (drive or filesystem root)", p)
		}

		info, lerr := os.Lstat(abs)
		if lerr != nil {
			return nil, 0, lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			fmt.Fprintf(os.Stderr, "warning: skipping symlink %q\n", p)
			skipped++
			continue
		}

		entry := uniqueEntryName(used, base, info.IsDir())
		if info.IsDir() {
			err = addDir(zw, abs, entry, &skipped)
		} else {
			err = addFile(zw, abs, info, entry)
		}
		if err != nil {
			zw.Close()
			return nil, 0, fmt.Errorf("zip bundle: %w", err)
		}
		items++
	}

	if closeErr := zw.Close(); closeErr != nil {
		return nil, 0, fmt.Errorf("zip bundle: %w", closeErr)
	}
	if items == 0 {
		return nil, 0, fmt.Errorf("nothing to push: every selected item was skipped")
	}
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, "warning: skipped %d symlink(s); symlinks are not included in transfers\n", skipped)
	}
	return buf.Bytes(), items, nil
}

// addFile writes a single regular file to the archive under name.
func addFile(zw *zip.Writer, path string, info fs.FileInfo, name string) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(name)
	header.Method = zip.Deflate

	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(w, file)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// addDir writes the directory tree rooted at root to the archive. With an
// empty prefix the contents sit at the archive root (folder transfers); with a
// prefix they sit under "prefix/" (bundle items).
func addDir(zw *zip.Writer, root, prefix string, skippedSymlinks *int) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		if path == root {
			if prefix == "" {
				return nil
			}
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = prefix + "/"
			_, err = zw.CreateHeader(header)
			return err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			*skippedSymlinks++
			fmt.Fprintf(os.Stderr, "warning: skipping symlink %q\n", path)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if prefix != "" {
			name = prefix + "/" + name
		}

		if d.IsDir() {
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = name + "/"
			_, err = zw.CreateHeader(header)
			return err
		}
		return addFile(zw, path, info, name)
	})
}

// --- pulling a bundle ---

// bundleEntry is one archive entry below a top-level directory.
type bundleEntry struct {
	rel  string // path relative to the top-level directory, slash separated
	file *zip.File
}

// bundleItem is one top-level item of a bundle: a file or a directory tree.
type bundleItem struct {
	name    string
	isDir   bool
	file    *zip.File     // set for top-level files
	entries []bundleEntry // set for directories
}

// zipNameParts splits an archive entry name into clean components.
func zipNameParts(name string) []string {
	name = strings.ReplaceAll(name, "\\", "/")
	var parts []string
	for _, p := range strings.Split(name, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	return parts
}

// bundleItems groups archive entries by top-level name and validates every
// entry up front, so a malicious bundle is rejected before anything is written.
func bundleItems(zr *zip.Reader, destAbs string) ([]*bundleItem, error) {
	byName := map[string]*bundleItem{}
	var order []*bundleItem

	for _, f := range zr.File {
		if _, err := secureZipTarget(destAbs, f.Name); err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe archive entry %q: symlinks are not allowed", f.Name)
		}

		parts := zipNameParts(f.Name)
		for _, p := range parts {
			if p == ".." {
				return nil, fmt.Errorf("unsafe archive entry %q", f.Name)
			}
		}
		if len(parts) == 0 {
			return nil, fmt.Errorf("unsafe archive entry %q", f.Name)
		}

		top, rest := parts[0], parts[1:]
		it := byName[top]
		if it == nil {
			it = &bundleItem{name: top}
			byName[top] = it
			order = append(order, it)
		}

		isDirEntry := f.FileInfo().IsDir()
		if len(rest) > 0 || isDirEntry {
			it.isDir = true
		}
		switch {
		case len(rest) > 0:
			it.entries = append(it.entries, bundleEntry{rel: strings.Join(rest, "/"), file: f})
		case !isDirEntry:
			it.file = f
		}
	}

	for _, it := range order {
		if it.isDir && it.file != nil {
			return nil, fmt.Errorf("bundle contains both a file and a folder named %q", it.name)
		}
	}
	return order, nil
}

// saveBundle unpacks a bundle into dir: top-level files become files and
// top-level folders become folders. Existing names are never overwritten; the
// new item gets a "-N" suffix (except for files when force is set).
func saveBundle(plaintext []byte, resp *client.PullResponse, dir string, force bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %q: %w", dir, err)
	}

	zr, err := zip.NewReader(bytes.NewReader(plaintext), int64(len(plaintext)))
	if err != nil {
		return fmt.Errorf("read bundle archive: %w", err)
	}
	destAbs, err := filepath.Abs(filepath.Clean(dir))
	if err != nil {
		return fmt.Errorf("resolve destination: %w", err)
	}

	items, err := bundleItems(zr, destAbs)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fmt.Errorf("bundle is empty")
	}

	var saved []string
	for _, it := range items {
		path, err := extractBundleItem(destAbs, it, force)
		if err != nil {
			if len(saved) > 0 {
				return fmt.Errorf("%w (already saved: %s)", err, strings.Join(saved, ", "))
			}
			return err
		}
		saved = append(saved, path)
		kind := "file"
		if it.isDir {
			kind = "folder"
		}
		fmt.Fprintf(os.Stderr, "saved %s %q\n", kind, path)
	}

	fmt.Fprintf(os.Stderr, "saved bundle: %d item(s) to %q (%d bytes)\n", len(items), destAbs, len(plaintext))
	return nil
}

func extractBundleItem(destAbs string, it *bundleItem, force bool) (string, error) {
	name := platformName(it.name)

	if it.isDir {
		root, err := createUniqueDir(destAbs, name)
		if err != nil {
			return "", err
		}
		for _, e := range it.entries {
			if err := extractZipEntry(root, e.rel, e.file); err != nil {
				return "", err
			}
		}
		return root, nil
	}

	perm := it.file.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	dst, path, err := createUniqueFile(destAbs, name, perm, force)
	if err != nil {
		return "", err
	}
	src, err := it.file.Open()
	if err != nil {
		dst.Close()
		if !force {
			os.Remove(path)
		}
		return "", fmt.Errorf("open archive entry %q: %w", it.file.Name, err)
	}
	_, copyErr := io.Copy(dst, src)
	src.Close()
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		if !force {
			os.Remove(path)
		}
		if copyErr != nil {
			return "", fmt.Errorf("write archive entry %q: %w", it.file.Name, copyErr)
		}
		return "", fmt.Errorf("close file %q: %w", path, closeErr)
	}
	return path, nil
}
