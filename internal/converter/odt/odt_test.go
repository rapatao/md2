package odt

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/rapatao/md2/internal/converter"
	"github.com/rapatao/md2/internal/converter/html"
	"github.com/yuin/goldmark/ast"
)

func readODT(t *testing.T, md string) map[string]string {
	t.Helper()
	c, err := converter.Get("odt")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := c.Convert([]byte(md), &buf); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) == 0 || z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store {
		t.Fatal("mimetype must be first and uncompressed")
	}
	// ODF readers look for the media type at a fixed offset. An extra
	// field (even just a timestamp) in the local header would move it.
	if off, err := z.File[0].DataOffset(); err != nil || off != 38 {
		t.Fatalf("mimetype offset = %d, err = %v", off, err)
	}
	if z.File[0].Flags&0x08 != 0 {
		t.Fatal("the stored mimetype must have its size in the local header")
	}
	parts := map[string]string{}
	for _, name := range []string{"mimetype", "META-INF/manifest.xml", "content.xml", "styles.xml", "meta.xml"} {
		data, err := fs.ReadFile(z, name)
		if err != nil {
			t.Fatal(err)
		}
		parts[name] = string(data)
		if strings.HasSuffix(name, ".xml") {
			d := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
		}
	}
	return parts
}

func TestPackage(t *testing.T) {
	p := readODT(t, "# A & B\n")
	const mime = "application/vnd.oasis.opendocument.text"
	if p["mimetype"] != mime {
		t.Errorf("mimetype = %q", p["mimetype"])
	}
	for _, s := range []string{mime, "content.xml", "styles.xml", "meta.xml"} {
		if !strings.Contains(p["META-INF/manifest.xml"], s) {
			t.Errorf("manifest missing %q", s)
		}
	}
	if !strings.Contains(p["meta.xml"], "<dc:title>A &amp; B</dc:title>") {
		t.Errorf("missing title from heading: %s", p["meta.xml"])
	}
	if strings.Contains(p["meta.xml"], "dc:creator") {
		t.Error("unexpected author")
	}
}

type rejectingWriter struct{ data []byte }

func (w *rejectingWriter) Write(p []byte) (int, error) {
	w.data = bytes.Clone(p)
	return 0, io.ErrClosedPipe
}

func TestWriteError(t *testing.T) {
	// Use enough distinct lines to exceed the ZIP writer's internal buffer.
	var src bytes.Buffer
	for i := range 3000 {
		fmt.Fprintln(&src, i)
	}
	var w rejectingWriter
	if err := (Converter{}).Convert(src.Bytes(), &w); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("Convert to closed pipe = %v", err)
	}
	if _, err := zip.NewReader(bytes.NewReader(w.data), int64(len(w.data))); err != nil {
		t.Errorf("expected a complete ZIP on the first write: %v", err)
	}
}

func TestMetadata(t *testing.T) {
	title, author := html.Title, html.Author
	t.Cleanup(func() { html.Title, html.Author = title, author })
	html.Title, html.Author = "Manual <1>", "A & B"
	meta := readODT(t, "# Heading\n")["meta.xml"]
	for _, want := range []string{"<dc:title>Manual &lt;1&gt;</dc:title>", "<dc:creator>A &amp; B</dc:creator>"} {
		if !strings.Contains(meta, want) {
			t.Errorf("metadata missing %s: %s", want, meta)
		}
	}
}

func TestTableInList(t *testing.T) {
	// ODF only allows paragraphs, headings and lists inside a list item.
	content := readODT(t, "- costs\n\n  | A | B |\n  |---|---|\n  | x | y |\n")["content.xml"]
	if strings.Contains(content, "<table:table ") ||
		!strings.Contains(content, `<text:p text:style-name="TableHeading">A<text:tab/>B</text:p>`) ||
		!strings.Contains(content, "<text:p>x<text:tab/>y</text:p>") {
		t.Errorf("expected tab-separated rows inside the list: %s", content)
	}
}

func TestTransformedInlineNodes(t *testing.T) {
	var r renderer
	em := ast.NewEmphasis(3)
	em.AppendChild(em, ast.NewString([]byte("strong")))
	r.inline(em)
	if !strings.Contains(r.String(), `text:style-name="Bold">strong`) {
		t.Errorf("expected strong emphasis: %s", r.String())
	}

	code := ast.NewCodeSpan()
	code.AppendChild(code, ast.NewString([]byte("x  < y")))
	r.inline(code)
	if !strings.Contains(r.String(), `text:style-name="Code">x<text:s text:c="2"/>&lt; y`) {
		t.Errorf("expected escaped inline code: %s", r.String())
	}
}

func TestCodeWhitespace(t *testing.T) {
	md := "`a\r\nb`\r\n\r\n```\r\n a\r\n b\r\n```\r\n"
	content := readODT(t, md)["content.xml"]
	for _, want := range []string{`text:style-name="Code">a b`, `<text:s/>a<text:line-break/><text:s/>b`} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %q in %s", want, content)
		}
	}
}

func TestInlineContent(t *testing.T) {
	md := "> See <https://example.org> or <a@example.org>.\nNext line.\n\n" +
		"![image caption](missing.png) ~~gone~~ <i>kept</i>\n\n- [x] done\n- [ ] next\n"
	content := readODT(t, md)["content.xml"]
	for _, want := range []string{
		`text:style-name="Quote"`, `xlink:href="https://example.org"`,
		`xlink:href="mailto:a@example.org"`, ". Next line.", "image caption",
		`text:style-name="Strike">gone`, "kept", "[x] done", "[ ] next",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("content.xml missing %q", want)
		}
	}
}

func TestMarkdown(t *testing.T) {
	md := "## Heading\n\nA **bold** and *italic* [link](https://example.org/?a=1&b=2)  \n" +
		"Next line &amp; `x < y`\n\n3. three\n   - nested\n\n" +
		"```go\n  a < b\n\tc & d\n```\n\n" +
		"| A | B |\n|---|---|\n| 一 | **two** |\n"
	content := readODT(t, md)["content.xml"]
	for _, want := range []string{
		`text:outline-level="2"`, "Heading", `text:style-name="Bold">bold`,
		`text:style-name="Italic">italic`, `xlink:href="https://example.org/?a=1&amp;b=2"`,
		`<text:line-break/>`, "Next line &amp; ", "x &lt; y",
		`<text:list-item text:start-value="3">`, "three", "nested",
		`<text:s text:c="2"/>a &lt; b<text:line-break/><text:tab/>c &amp; d`,
		"<table:table ", "<table:table-header-rows>", "一", `text:style-name="Bold">two`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("content.xml missing %q", want)
		}
	}
	if strings.Count(content, "<table:table-cell ") != 4 || strings.Count(content, "<text:list ") != 2 {
		t.Errorf("unexpected table or list structure: %s", content)
	}
}

func TestEscapedReferences(t *testing.T) {
	md := `\&copy; and \&#169; and &#38;copy; vs &copy; and &#169;

[link](https://example.org/?a=1\&copy;=2&amp;b=3)`
	content := readODT(t, md)["content.xml"]
	want := `<text:p>&amp;copy; and &amp;#169; and &amp;copy; vs © and ©</text:p>`
	if !strings.Contains(content, want) {
		t.Errorf("expected %q in %s", want, content)
	}
	if !strings.Contains(content, `xlink:href="https://example.org/?a=1&amp;copy;=2&amp;b=3"`) {
		t.Errorf("unexpected link destination: %s", content)
	}
}
