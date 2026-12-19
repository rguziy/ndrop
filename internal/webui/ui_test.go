package webui

import "testing"

func TestFaviconIsAnIcoFile(t *testing.T) {
	b, err := Favicon()
	if err != nil {
		t.Fatal(err)
	}
	// ICONDIR: reserved=0, type=1 (icon), count>=1
	if len(b) < 22 || b[0] != 0 || b[1] != 0 || b[2] != 1 || b[3] != 0 || b[4] == 0 {
		t.Fatalf("favicon.ico does not look like a Windows icon (%d bytes)", len(b))
	}
}
