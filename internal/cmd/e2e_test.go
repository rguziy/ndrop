package cmd

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rguziy/ndrop/internal/client"
	"github.com/rguziy/ndrop/internal/server"
)

// runCLI executes the real cobra tree against a test server.
func runCLI(t *testing.T, srv *httptest.Server, args ...string) error {
	t.Helper()
	root := NewRootCmd()
	root.SetArgs(append([]string{"--server", srv.URL, "--api-key", "e2e-key", "--config", filepath.Join(t.TempDir(), "none.toml")}, args...))
	return root.Execute()
}

func newE2EServer(t *testing.T) *httptest.Server {
	t.Helper()
	store := server.NewStore(time.Minute)
	h := server.NewHandler(store, 10<<20, server.AuthConfig{AllowAnyAPIKey: true})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestE2EMultiPushThenPull(t *testing.T) {
	srv := newE2EServer(t)
	_, paths := sampleSelection(t)

	if err := runCLI(t, srv, append([]string{"push"}, paths...)...); err != nil {
		t.Fatalf("push: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "got")
	if err := runCLI(t, srv, "pull", "--save", dest); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if got := readFile(t, filepath.Join(dest, "a.txt")); got != "AAA" {
		t.Errorf("a.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "docs", "sub", "y.txt")); got != "YYY" {
		t.Errorf("docs/sub/y.txt = %q", got)
	}

	// Pulling the same entry again must not overwrite anything.
	if err := runCLI(t, srv, "pull", "--save", dest); err != nil {
		t.Fatalf("second pull: %v", err)
	}
	if got := readFile(t, filepath.Join(dest, "a-1.txt")); got != "AAA" {
		t.Errorf("a-1.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "docs-1", "x.txt")); got != "XXX" {
		t.Errorf("docs-1/x.txt = %q", got)
	}
}

func TestE2ESingleFileKeepsFileType(t *testing.T) {
	srv := newE2EServer(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "note.txt"), "hello")

	if err := runCLI(t, srv, "push", filepath.Join(root, "note.txt")); err != nil {
		t.Fatal(err)
	}

	cl := client.New(srv.URL, "e2e-key", 10)
	resp, err := cl.Pull()
	if err != nil || resp == nil {
		t.Fatalf("pull: %v %v", resp, err)
	}
	if resp.Type != client.EntryTypeFile {
		t.Fatalf("single file must stay type file, got %q", resp.Type)
	}

	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "note.txt"), "existing")
	if err := runCLI(t, srv, "pull", "--save", dest); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dest, "note.txt")); got != "existing" {
		t.Errorf("existing file overwritten: %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "note-1.txt")); got != "hello" {
		t.Errorf("note-1.txt = %q", got)
	}

	if err := runCLI(t, srv, "pull", "--save", dest, "--force"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dest, "note.txt")); got != "hello" {
		t.Errorf("--force should overwrite, got %q", got)
	}
}

func TestE2EMultiPushRejectsMissingPath(t *testing.T) {
	srv := newE2EServer(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ok.txt"), "ok")

	// Two arguments: the second is not a path. It must NOT be pushed as text.
	err := runCLI(t, srv, "push", filepath.Join(root, "ok.txt"), "not-a-real-path")
	if err == nil {
		t.Fatal("expected an error")
	}
	resp, _ := client.New(srv.URL, "e2e-key", 10).Pull()
	if resp != nil {
		t.Fatalf("nothing should have been pushed, got %q", resp.Type)
	}
}

func TestE2ETextWithSaveGoesToClipboard(t *testing.T) {
	srv := newE2EServer(t)

	var copied string
	orig := clipboardWrite
	clipboardWrite = func(b []byte) error { copied = string(b); return nil }
	t.Cleanup(func() { clipboardWrite = orig })

	if err := runCLI(t, srv, "push", "привіт, світ"); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := runCLI(t, srv, "pull", "--save", dest); err != nil {
		t.Fatal(err)
	}
	if copied != "привіт, світ" {
		t.Fatalf("clipboard = %q", copied)
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) != 0 {
		t.Fatalf("text with --save must not create files, found %d", len(entries))
	}
}

func TestE2EFolderStillWorks(t *testing.T) {
	srv := newE2EServer(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "proj", "main.go"), "package main")

	if err := runCLI(t, srv, "push", filepath.Join(root, "proj")); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	for i := 0; i < 2; i++ {
		if err := runCLI(t, srv, "pull", "--save", dest); err != nil {
			t.Fatal(err)
		}
	}
	if got := readFile(t, filepath.Join(dest, "proj", "main.go")); got != "package main" {
		t.Errorf("proj/main.go = %q", got)
	}
	if got := readFile(t, filepath.Join(dest, "proj-1", "main.go")); got != "package main" {
		t.Errorf("proj-1/main.go = %q", got)
	}
}

func TestE2EPullEmptyBuffer(t *testing.T) {
	srv := newE2EServer(t)
	if err := runCLI(t, srv, "pull", "--save", t.TempDir()); err != nil {
		t.Fatalf("empty buffer should not be an error: %v", err)
	}
}

func TestSaveBundleRejectsDotDotInsideName(t *testing.T) {
	data := testZip(t, map[string]string{"docs/../x.txt": "x"})
	dest := t.TempDir()
	resp := &client.PullResponse{Type: client.EntryTypeBundle, Name: bundleName}
	if err := saveBundle(data, resp, dest, false); err == nil {
		t.Fatal("expected .. component to be rejected")
	}
}
