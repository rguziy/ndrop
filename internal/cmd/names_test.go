package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCandidateName(t *testing.T) {
	cases := []struct {
		name  string
		n     int
		isDir bool
		want  string
	}{
		{"report.pdf", 0, false, "report.pdf"},
		{"report.pdf", 1, false, "report-1.pdf"},
		{"report.pdf", 12, false, "report-12.pdf"},
		{"archive.tar.gz", 2, false, "archive-2.tar.gz"},
		{"ARCHIVE.TAR.XZ", 1, false, "ARCHIVE-1.TAR.XZ"},
		{".bashrc", 1, false, ".bashrc-1"},
		{"notes", 1, false, "notes-1"},
		{"my file. final", 1, false, "my file. final-1"},
		{"v1.2", 1, true, "v1.2-1"},
		{"bundle", 1, true, "bundle-1"},
	}
	for _, c := range cases {
		if got := candidateName(c.name, c.n, c.isDir); got != c.want {
			t.Errorf("candidateName(%q, %d, dir=%v) = %q, want %q", c.name, c.n, c.isDir, got, c.want)
		}
	}
}

func TestCreateUniqueFileNumbersAndKeepsExisting(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	for i, want := range []string{"a-1.txt", "a-2.txt"} {
		f, path, err := createUniqueFile(dir, "a.txt", 0o644, false)
		if err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		f.WriteString("new")
		f.Close()
		if filepath.Base(path) != want {
			t.Fatalf("attempt %d: got %q, want %q", i, filepath.Base(path), want)
		}
	}

	got, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if string(got) != "old" {
		t.Fatalf("existing file was modified: %q", got)
	}
}

func TestCreateUniqueFileForceOverwrites(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old content"), 0o644); err != nil {
		t.Fatal(err)
	}

	f, path, err := createUniqueFile(dir, "a.txt", 0o644, true)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("new")
	f.Close()

	if filepath.Base(path) != "a.txt" {
		t.Fatalf("force should reuse the name, got %q", path)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "new" {
		t.Fatalf("expected truncated+rewritten file, got %q", got)
	}
}

func TestCreateUniqueDir(t *testing.T) {
	dir := t.TempDir()
	var got []string
	for i := 0; i < 3; i++ {
		p, err := createUniqueDir(dir, "docs")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.Base(p))
	}
	want := []string{"docs", "docs-1", "docs-2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestUniqueEntryNameIsCaseInsensitive(t *testing.T) {
	used := map[string]bool{}
	a := uniqueEntryName(used, "Report.txt", false)
	b := uniqueEntryName(used, "report.TXT", false)
	c := uniqueEntryName(used, "Report.txt", false)
	if a != "Report.txt" || b != "report-1.TXT" || c != "Report-2.txt" {
		t.Fatalf("unexpected names: %q %q %q", a, b, c)
	}
}

func TestSanitizeWindowsName(t *testing.T) {
	cases := map[string]string{
		"plain.txt":     "plain.txt",
		"a:b.txt":       "a_b.txt",
		`we"ird*?.txt`:  "we_ird__.txt",
		"trailing. ":    "trailing",
		"...":           "_",
		"":              "_",
		"CON":           "_CON",
		"con.txt":       "_con.txt",
		"Lpt1.tar.gz":   "_Lpt1.tar.gz",
		"console.txt":   "console.txt",
		"COM10":         "COM10",
		"привіт.txt":    "привіт.txt",
		"tab\tname.txt": "tab_name.txt",
	}
	for in, want := range cases {
		if got := sanitizeWindowsName(in); got != want {
			t.Errorf("sanitizeWindowsName(%q) = %q, want %q", in, got, want)
		}
	}
}
