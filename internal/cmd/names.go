package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// maxNameAttempts bounds the "-N" search so a pathological directory cannot
// make us loop forever.
const maxNameAttempts = 10000

// splitName splits a base name into stem and extension for numbering.
//
//	report.pdf     -> "report", ".pdf"
//	archive.tar.gz -> "archive", ".tar.gz"
//	.bashrc        -> ".bashrc", ""
//	notes          -> "notes", ""
//
// Anything that does not look like a real extension (contains spaces or is
// unreasonably long) is treated as part of the stem.
func splitName(name string) (stem, ext string) {
	ext = filepath.Ext(name)
	if ext == "" || ext == name || len(ext) > 10 || strings.ContainsAny(ext, " \t") {
		return name, ""
	}
	stem = strings.TrimSuffix(name, ext)

	// Keep compound tar extensions together: .tar.gz, .tar.xz, ...
	if inner := filepath.Ext(stem); strings.EqualFold(inner, ".tar") && stem != inner {
		return strings.TrimSuffix(stem, inner), inner + ext
	}
	return stem, ext
}

// candidateName returns name for n == 0, otherwise name with "-n" inserted
// before the extension (files) or appended (directories).
func candidateName(name string, n int, isDir bool) string {
	if n == 0 {
		return name
	}
	if isDir {
		return fmt.Sprintf("%s-%d", name, n)
	}
	stem, ext := splitName(name)
	return fmt.Sprintf("%s-%d%s", stem, n, ext)
}

// createUniqueFile creates dir/name for writing. If it already exists a "-N"
// suffix is added before the extension. The name is reserved atomically with
// O_EXCL, so concurrent pulls cannot clobber each other. With force the
// existing file is truncated and reused instead.
func createUniqueFile(dir, name string, perm os.FileMode, force bool) (*os.File, string, error) {
	if force {
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
		if err != nil {
			return nil, "", fmt.Errorf("write file: %w", err)
		}
		return f, path, nil
	}

	for n := 0; n < maxNameAttempts; n++ {
		path := filepath.Join(dir, candidateName(name, n, false))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			return f, path, nil
		}
		if !os.IsExist(err) {
			return nil, "", fmt.Errorf("write file: %w", err)
		}
	}
	return nil, "", fmt.Errorf("no free name for %q in %q", name, dir)
}

// createUniqueDir creates dir/name, adding "-N" if it already exists. Folders
// are never merged into an existing one.
func createUniqueDir(dir, name string) (string, error) {
	for n := 0; n < maxNameAttempts; n++ {
		path := filepath.Join(dir, candidateName(name, n, true))
		err := os.Mkdir(path, 0o755)
		if err == nil {
			return path, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("create directory %q: %w", path, err)
		}
	}
	return "", fmt.Errorf("no free name for %q in %q", name, dir)
}

// uniqueEntryName picks a name that is not yet in used (compared
// case-insensitively, because Windows and macOS file systems are) and records it.
func uniqueEntryName(used map[string]bool, name string, isDir bool) string {
	for n := 0; ; n++ {
		candidate := candidateName(name, n, isDir)
		key := strings.ToLower(candidate)
		if !used[key] {
			used[key] = true
			return candidate
		}
	}
}

// windowsReserved are device names Windows refuses as file names, with or
// without an extension.
var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitizeWindowsName makes a single path component valid on Windows:
// forbidden characters become "_", trailing dots and spaces are dropped and
// reserved device names get a "_" prefix.
func sanitizeWindowsName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20, strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		return "_"
	}

	stem := out
	if i := strings.IndexByte(out, '.'); i >= 0 {
		stem = out[:i]
	}
	if windowsReserved[strings.ToUpper(strings.TrimRight(stem, " "))] {
		return "_" + out
	}
	return out
}

// platformName adapts a path component received from another machine to the
// local file system. It only changes anything on Windows.
func platformName(name string) string {
	if runtime.GOOS == "windows" {
		return sanitizeWindowsName(name)
	}
	return name
}

// platformPath applies platformName to every component of a relative path.
func platformPath(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	parts := strings.Split(p, string(os.PathSeparator))
	for i, part := range parts {
		if part != "" {
			parts[i] = sanitizeWindowsName(part)
		}
	}
	return strings.Join(parts, string(os.PathSeparator))
}
