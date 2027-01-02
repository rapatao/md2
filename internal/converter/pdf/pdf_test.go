package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	htmlconv "github.com/rapatao/md2/internal/converter/html"
)

// tiny1x1PNG is a minimal valid 1x1 transparent PNG, base64-encoded.
const tiny1x1PNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestHasNonBMP(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"ascii", "hello world", false},
		{"latin accents", "Configuração à ré", false},
		{"bmp symbols", "€ — → ·", false},
		{"astral emoji", "status 🟢 ok", true},
		{"mixed emoji", "🟢🟡🔴 x", true},
		{"emoji amid text", "a🔴b", true},
	}
	for _, tt := range tests {
		if got := hasNonBMP([]byte(tt.in)); got != tt.want {
			t.Errorf("%s: hasNonBMP(%q) = %v, want %v", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestNeedsBrowserExtraCSS(t *testing.T) {
	htmlconv.ExtraCSS = "body{color:red}"
	t.Cleanup(func() { htmlconv.ExtraCSS = "" })
	if !needsBrowser([]byte("plain text, no diagrams")) {
		t.Error("expected needsBrowser to be true when ExtraCSS is set")
	}
}

func TestRenderPureGoIgnoresExtraCSS(t *testing.T) {
	htmlconv.ExtraCSS = "body{color:red}"
	t.Cleanup(func() { htmlconv.ExtraCSS = "" })

	var buf bytes.Buffer
	if err := renderPureGo([]byte("# Title\n\nbody\n"), "", &buf); err != nil {
		t.Fatalf("renderPureGo: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Errorf("output is not a PDF: %q", buf.Bytes()[:min(4, buf.Len())])
	}
	if bytes.Contains(buf.Bytes(), []byte("color:red")) {
		t.Error("pure-Go PDF path must not see -css content")
	}
}

func TestRenderPureGoSimple(t *testing.T) {
	var buf bytes.Buffer
	if err := renderPureGo([]byte("# Title\n\nbody\n"), "", &buf); err != nil {
		t.Fatalf("renderPureGo: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Errorf("output is not a PDF: %q", buf.Bytes()[:min(4, buf.Len())])
	}
}

func TestRenderPureGoDoesNotEscapeHTML(t *testing.T) {
	src := "1. **topic**\n  * *subtopic*: on: `200 {\"status\": \"Ok\"}`\n\nsay \"hi\" & <b>\n"
	var buf bytes.Buffer
	if err := renderPureGo([]byte(src), "", &buf); err != nil {
		t.Fatalf("renderPureGo: %v", err)
	}

	var text bytes.Buffer
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(buf.Bytes(), -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		_, _ = io.Copy(&text, r)
	}
	plain := bytes.ReplaceAll(text.Bytes(), []byte{0}, nil)

	for _, entity := range []string{"&quot;", "&amp;", "&lt;", "&gt;"} {
		if bytes.Contains(plain, []byte(entity)) {
			t.Errorf("PDF text contains escaped entity %s", entity)
		}
	}
	for _, want := range []string{`{"status": "Ok"}`, `say "hi" &`} {
		if !bytes.Contains(plain, []byte(want)) {
			t.Errorf("PDF text missing %q", want)
		}
	}
}

func TestRenderPureGoTableFirst(t *testing.T) {
	// A table as the first block previously panicked; it must now render.
	md := "| a | b |\n|---|---|\n| 1 | 2 |\n"
	var buf bytes.Buffer
	if err := renderPureGo([]byte(md), "", &buf); err != nil {
		t.Fatalf("renderPureGo: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Error("table-first document did not render to PDF")
	}
}

func TestRenderPureGoRelativeImageResolvesAgainstSrcDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Docs", "chapter")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString(tiny1x1PNG)
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fig.png"), png, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	// Run from outside dir, as md2 would when invoked with a path to a file
	// elsewhere; only srcPath (not the CWD) should determine image lookup.
	md := "# Doc\n\n![x](fig.png)\n"
	t.Chdir(filepath.Dir(dir))
	for _, srcPath := range []string{filepath.Join(dir, "doc.md"), filepath.Join(filepath.Base(dir), "doc.md")} {
		var buf bytes.Buffer
		if err := renderPureGo([]byte(md), srcPath, &buf); err != nil {
			t.Fatalf("renderPureGo: %v", err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
			t.Error("document with relative image did not render to PDF")
		}
		// goldmark-pdf logs a missing-image error but still returns a (blank)
		// PDF, so a bare success check isn't enough; confirm the image actually
		// got embedded as an XObject.
		if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
			t.Errorf("image was not embedded for %q", srcPath)
		}
	}
}

func TestRenderPureGoAbsoluteImageResolves(t *testing.T) {
	// An explicit absolute image must remain readable after rebasing.
	dir := t.TempDir()
	png, err := base64.StdEncoding.DecodeString(tiny1x1PNG)
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	imgPath := filepath.Join(dir, "fig.png")
	if err := os.WriteFile(imgPath, png, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	md := "# Doc\n\n![x](" + filepath.ToSlash(imgPath) + ")\n"
	var buf bytes.Buffer
	if err := renderPureGo([]byte(md), filepath.Join(dir, "doc.md"), &buf); err != nil {
		t.Fatalf("renderPureGo: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
		t.Error("image was not embedded in the PDF")
	}
}
