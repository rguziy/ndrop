package cmd

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rguziy/ndrop/internal/client"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func zipNames(t *testing.T, data []byte) map[string]bool {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	return names
}

// sampleSelection builds: a.txt, docs/{x.txt,sub/y.txt}, empty/, b.pdf
func sampleSelection(t *testing.T) (root string, paths []string) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "AAA")
	writeFile(t, filepath.Join(root, "docs", "x.txt"), "XXX")
	writeFile(t, filepath.Join(root, "docs", "sub", "y.txt"), "YYY")
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "b.pdf"), "PDF")
	paths = []string{
		filepath.Join(root, "a.txt"),
		filepath.Join(root, "docs"),
		filepath.Join(root, "empty"),
		filepath.Join(root, "b.pdf"),
	}
	return root, paths
}

func TestZipBundleLayout(t *testing.T) {
	_, paths := sampleSelection(t)
	data, items, err := zipBundle(paths)
	if err != nil {
		t.Fatal(err)
	}
	if items != 4 {
		t.Fatalf("items = %d, want 4", items)
	}
	names := zipNames(t, data)
	for _, want := range []string{"a.txt", "docs/", "docs/x.txt", "docs/sub/y.txt", "empty/", "b.pdf"} {
		if !names[want] {
			t.Errorf("bundle is missing %q (have %v)", want, names)
		}
	}
}

func TestBundleRoundTripFilesAsFilesFoldersAsFolders(t *testing.T) {
	_, paths := sampleSelection(t)
	data, _, err := zipBundle(paths)
	if err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "out")
	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, false); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "AAA" {
		t.Errorf("a.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "b.pdf")); got != "PDF" {
		t.Errorf("b.pdf = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "docs", "x.txt")); got != "XXX" {
		t.Errorf("docs/x.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "docs", "sub", "y.txt")); got != "YYY" {
		t.Errorf("docs/sub/y.txt = %q", got)
	}
	if info, err := os.Stat(filepath.Join(dest, "empty")); err != nil || !info.IsDir() {
		t.Errorf("empty dir not recreated: %v", err)
	}
	// No wrapper directory around the items.
	if _, err := os.Stat(filepath.Join(dest, bundleName)); err == nil {
		t.Errorf("bundle must not create a %q wrapper folder", bundleName)
	}
}

func TestSaveBundleIncrementsExistingNames(t *testing.T) {
	_, paths := sampleSelection(t)
	data, _, err := zipBundle(paths)
	if err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "a.txt"), "OLD-A")
	writeFile(t, filepath.Join(dest, "docs", "keep.txt"), "KEEP")

	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, false); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "OLD-A" {
		t.Errorf("existing a.txt was changed: %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "a-1.txt")); got != "AAA" {
		t.Errorf("a-1.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "docs", "keep.txt")); got != "KEEP" {
		t.Errorf("existing folder was modified")
	}
	if got := readFile(t, filepath.Join(dest, "docs-1", "sub", "y.txt")); got != "YYY" {
		t.Errorf("docs-1/sub/y.txt = %q", got)
	}
}

func TestSaveBundleForceOverwritesFilesButNotFolders(t *testing.T) {
	_, paths := sampleSelection(t)
	data, _, err := zipBundle(paths)
	if err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "a.txt"), "OLD-A")
	writeFile(t, filepath.Join(dest, "docs", "keep.txt"), "KEEP")

	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, true); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "AAA" {
		t.Errorf("force should overwrite a.txt, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "a-1.txt")); err == nil {
		t.Errorf("force must not create a-1.txt")
	}
	if got := readFile(t, filepath.Join(dest, "docs-1", "x.txt")); got != "XXX" {
		t.Errorf("folders are never merged; docs-1/x.txt = %q", got)
	}
}

func TestZipBundleDisambiguatesSelectedNames(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "one", "x.txt"), "1")
	writeFile(t, filepath.Join(root, "two", "x.txt"), "2")
	writeFile(t, filepath.Join(root, "three", "X.TXT"), "3")

	data, items, err := zipBundle([]string{
		filepath.Join(root, "one", "x.txt"),
		filepath.Join(root, "two", "x.txt"),
		filepath.Join(root, "three", "X.TXT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if items != 3 {
		t.Fatalf("items = %d", items)
	}
	names := zipNames(t, data)
	for _, want := range []string{"x.txt", "x-1.txt", "X-2.TXT"} {
		if !names[want] {
			t.Errorf("missing %q in %v", want, names)
		}
	}
}

func TestZipBundleReportsMissingPaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ok.txt"), "ok")

	_, _, err := zipBundle([]string{
		filepath.Join(root, "ok.txt"),
		filepath.Join(root, "nope1"),
		filepath.Join(root, "nope2"),
	})
	if err == nil {
		t.Fatal("expected an error for missing paths")
	}
	if !strings.Contains(err.Error(), "nope1") || !strings.Contains(err.Error(), "nope2") {
		t.Fatalf("error should list both missing paths: %v", err)
	}
}

func TestZipBundleSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "real.txt"), "real")
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink("real.txt", link); err != nil {
		t.Skipf("symlink not available: %v", err)
	}

	data, items, err := zipBundle([]string{filepath.Join(root, "real.txt"), link})
	if err != nil {
		t.Fatal(err)
	}
	if items != 1 || zipNames(t, data)["link.txt"] {
		t.Fatalf("symlink should be skipped (items=%d)", items)
	}

	if _, _, err := zipBundle([]string{link, link}); err == nil {
		t.Fatal("expected an error when everything was skipped")
	}
}

func TestSaveBundleRejectsUnsafeArchiveBeforeWriting(t *testing.T) {
	data := testZip(t, map[string]string{"ok.txt": "fine", "../evil.txt": "oops"})

	dest := t.TempDir()
	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, false); err == nil {
		t.Fatal("expected unsafe archive to be rejected")
	}
	if _, err := os.Stat(filepath.Join(dest, "ok.txt")); err == nil {
		t.Fatal("nothing may be written when the archive is rejected")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); err == nil {
		t.Fatal("zip slip wrote outside the destination")
	}
}

func TestSaveBundleRejectsInnerDotDot(t *testing.T) {
	data := testZip(t, map[string]string{"docs/../../evil.txt": "oops", "docs/x.txt": "x"})
	dest := t.TempDir()
	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, false); err == nil {
		t.Fatal("expected archive with .. components to be rejected")
	}
	if _, err := os.Stat(filepath.Join(dest, "docs")); err == nil {
		t.Fatal("nothing may be written when the archive is rejected")
	}
}

func TestSaveBundleEmptyArchive(t *testing.T) {
	data := testZip(t, map[string]string{})
	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, t.TempDir(), false); err == nil {
		t.Fatal("expected an error for an empty bundle")
	}
}

func TestSaveFileIncrementsAndForce(t *testing.T) {
	dir := t.TempDir()
	resp := &client.PullResponse{Type: client.EntryTypeFile, Name: "report.pdf"}

	for _, want := range []string{"report.pdf", "report-1.pdf", "report-2.pdf"} {
		if err := saveFile([]byte("v-"+want), resp, dir, false); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dir, want)); got != "v-"+want {
			t.Fatalf("%s = %q", want, got)
		}
	}

	if err := saveFile([]byte("forced"), resp, dir, true); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "report.pdf")); got != "forced" {
		t.Fatalf("force did not overwrite: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "report-3.pdf")); err == nil {
		t.Fatal("force must not add a new numbered file")
	}
}

func TestSaveFileSanitizesTraversalName(t *testing.T) {
	dir := t.TempDir()
	resp := &client.PullResponse{Type: client.EntryTypeFile, Name: "../../escape.txt"}
	if err := saveFile([]byte("x"), resp, dir, false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "escape.txt")); got != "x" {
		t.Fatalf("escape.txt = %q", got)
	}
}
