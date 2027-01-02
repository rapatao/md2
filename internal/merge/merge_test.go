package merge

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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

func TestInputsSingleUnchanged(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	writeFile(t, a, "# A\n\n![fig](fig.png)\n")

	got, err := Inputs([]string{a}, nil)
	if err != nil {
		t.Fatalf("Inputs: %v", err)
	}
	// A single input is passed through untouched (image paths not rewritten).
	want := "# A\n\n![fig](fig.png)"
	if string(got) != want {
		t.Errorf("Inputs(1 file) = %q, want %q", got, want)
	}
}

func TestInputsJoinsWithBlankLine(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	b := filepath.Join(dir, "b.md")
	writeFile(t, a, "first")
	writeFile(t, b, "second")

	got, err := Inputs([]string{a, b}, nil)
	if err != nil {
		t.Fatalf("Inputs: %v", err)
	}
	want := "first\n\nsecond"
	if string(got) != want {
		t.Errorf("Inputs(2 files) = %q, want %q", got, want)
	}
}

func TestInputsRewritesImagesPerOwnDir(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a", "doc.md")
	b := filepath.Join(dir, "b", "doc.md")
	writeFile(t, a, "![x](fig.png)")
	writeFile(t, b, "![y](../shared/fig.png)")

	got, err := Inputs([]string{a, b}, nil)
	if err != nil {
		t.Fatalf("Inputs: %v", err)
	}

	// Converters resolve the merged document relative to a/doc.md.
	want := "![x](fig.png)\n\n![y](../shared/fig.png)"
	if string(got) != want {
		t.Errorf("merged images = %q, want %q", got, want)
	}
}

func TestInputsLeavesAbsoluteAndURLImagesAlone(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	b := filepath.Join(dir, "b.md")
	writeFile(t, a, "![abs](/already/absolute.png)")
	writeFile(t, b, "![url](https://example.com/fig.png)")

	got, err := Inputs([]string{a, b}, nil)
	if err != nil {
		t.Fatalf("Inputs: %v", err)
	}
	if !bytes.Contains(got, []byte("](/already/absolute.png)")) {
		t.Errorf("absolute path was rewritten: %q", got)
	}
	if !bytes.Contains(got, []byte("](https://example.com/fig.png)")) {
		t.Errorf("URL was rewritten: %q", got)
	}
}

func TestInputsMissingFile(t *testing.T) {
	if _, err := Inputs([]string{filepath.Join(t.TempDir(), "nope.md")}, nil); err == nil {
		t.Fatal("expected error for missing input file")
	}
}

func TestRewriteRelativeImagePathsLeavesQuotedURLsAlone(t *testing.T) {
	src := []byte(`![x](<https://example.com/fig(1).png> "title") ![y](<//example.com/fig.png>)`)
	if got := RewriteRelativeImagePaths(src, "My Docs"); !bytes.Equal(got, src) {
		t.Errorf("quoted URL was rewritten: %q", got)
	}
}

func TestRewriteRelativeImagePathsKeepsDelimiters(t *testing.T) {
	// A second pass (for PDF) must read the whole destination.
	for _, dir := range []string{"My Docs", "chapter)"} {
		src := []byte(`![x]( fig(1).png "title" )`)
		merged := RewriteRelativeImagePaths(src, dir)
		base := t.TempDir()
		got := RewriteRelativeImagePaths(merged, base)
		want := `![x]( <` + filepath.ToSlash(filepath.Join(base, dir, "fig(1).png")) + `> "title" )`
		if string(got) != want {
			t.Errorf("rewritten image = %q, want %q", got, want)
		}
	}
}

func TestRewriteRelativeImagePathsNestedParentheses(t *testing.T) {
	for _, name := range []string{"((sample)).png", "(v(1))/fig.png", `(a\)b(c)).png`, "a(b(c))d.png"} {
		src := "![one]( " + name + " \"see ![alt](example)\")![two](next.png) tail"
		want := "![one]( <A (B)/" + name + "> \"see ![alt](example)\")![two](<A (B)/next.png>) tail"
		if got := RewriteRelativeImagePaths([]byte(src), "A (B)"); string(got) != want {
			t.Errorf("rewrote %q as %q, want %q", src, got, want)
		}
	}
}

func TestRewriteRelativeImagePathsInlineContext(t *testing.T) {
	for _, prefix := range []string{
		"![oops]( ",
		"\\![link]( fig.png) ",
		"`![example]( fig.png)` ",
		"```md\n![example]( fig.png)\n```\n",
		`[link](doc.md "see ![example]( fig.png)") `,
	} {
		src := prefix + "![one](fig.png)![two](fig.png)"
		want := prefix + "![one](b/fig.png)![two](b/fig.png)"
		if got := RewriteRelativeImagePaths([]byte(src), "b"); string(got) != want {
			t.Errorf("rewrote %q as %q, want %q", src, got, want)
		}
	}
}

func TestRewriteRelativeImagePathsMultilineTitle(t *testing.T) {
	const title = " \"line\\\nsee ![example](fig.png)\""
	src := "![one](fig.png" + title + ")![two](fig.png)"
	want := "![one](b/fig.png" + title + ")![two](b/fig.png)"
	if got := RewriteRelativeImagePaths([]byte(src), "b"); string(got) != want {
		t.Errorf("rewrote %q as %q, want %q", src, got, want)
	}
}

func TestRewriteRelativeImagePathsBlockquote(t *testing.T) {
	src := "> ![x](fig.png\n> \"caption\")![next](fig.png)"
	want := "> ![x](b/fig.png\n> \"caption\")![next](b/fig.png)"
	if got := RewriteRelativeImagePaths([]byte(src), "b"); string(got) != want {
		t.Errorf("rewrote %q as %q, want %q", src, got, want)
	}
}

func TestRewriteRelativeImagePathsLabels(t *testing.T) {
	for _, prefix := range []string{"![see [x](fig.png)](", "![a `x](fig.png)` here](", "![a `oops]("} {
		want := prefix + "b/fig.png)"
		if got := RewriteRelativeImagePaths([]byte(prefix+"fig.png)"), "b"); string(got) != want {
			t.Errorf("rewrote image label, got %q, want %q", got, want)
		}
	}
}

func TestRewriteRelativeImagePathsRawHTMLLabel(t *testing.T) {
	const label = `![<span title="[">x</span>](`
	const suffix = ") and `sample](fig.png)`"
	src := label + "fig.png" + suffix
	want := label + "b/fig.png" + suffix
	if got := RewriteRelativeImagePaths([]byte(src), "b"); string(got) != want {
		t.Errorf("rewrote %q as %q, want %q", src, got, want)
	}
}
