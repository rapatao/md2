package odt

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type renderer struct {
	strings.Builder
	src    []byte
	tables int
}

func content(src []byte) string {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	doc := md.Parser().Parse(text.NewReader(src))
	r := renderer{src: src}
	r.WriteString(xml.Header + `<office:document-content office:version="1.2"
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 xmlns:xlink="http://www.w3.org/1999/xlink">
<office:automatic-styles>
  <style:style style:name="Cell" style:family="table-cell">
    <style:table-cell-properties fo:border="0.5pt solid #B7C3CE" fo:padding="0.1cm"/>
  </style:style>
</office:automatic-styles>
<office:body><office:text>`)
	r.children(doc)
	r.WriteString("</office:text></office:body></office:document-content>")
	return r.String()
}

func (r *renderer) children(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		r.node(c)
	}
}

func (r *renderer) wrap(n ast.Node, open, close string) {
	r.WriteString(open)
	r.children(n)
	r.WriteString(close)
}

func (r *renderer) node(n ast.Node) {
	switch t := n.(type) {
	case *ast.Heading:
		fmt.Fprintf(r, `<text:h text:style-name="H%d" text:outline-level="%d">`, t.Level, t.Level)
		r.children(n)
		r.WriteString("</text:h>")
	case *ast.Paragraph, *ast.TextBlock:
		if _, quoted := n.Parent().(*ast.Blockquote); quoted {
			r.wrap(n, `<text:p text:style-name="Quote">`, "</text:p>")
		} else {
			r.wrap(n, "<text:p>", "</text:p>")
		}
	case *ast.ThematicBreak:
		r.WriteString(`<text:p text:style-name="Rule"/>`)
	case *ast.List:
		style := "Bullets"
		if t.IsOrdered() {
			style = "Numbers"
		}
		r.wrap(n, `<text:list text:style-name="`+style+`">`, "</text:list>")
	case *ast.ListItem:
		open := "<text:list-item>"
		if list, ok := n.Parent().(*ast.List); ok && list.IsOrdered() && n == list.FirstChild() && list.Start != 1 {
			open = fmt.Sprintf(`<text:list-item text:start-value="%d">`, list.Start)
		}
		r.wrap(n, open, "</text:list-item>")
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		r.WriteString(`<text:p text:style-name="CodeBlock">`)
		code := strings.ReplaceAll(string(n.Lines().Value(r.src)), "\r\n", "\n")
		r.writeCode(strings.TrimSuffix(code, "\n"))
		r.WriteString("</text:p>")
	case *east.Table:
		for p := n.Parent(); p != nil; p = p.Parent() {
			if _, inList := p.(*ast.ListItem); inList {
				r.tableInList(t)
				return
			}
		}
		r.tables++
		fmt.Fprintf(r, `<table:table table:name="Table%d"><table:table-column table:number-columns-repeated="%d"/>`, r.tables, len(t.Alignments))
		r.children(n)
		r.WriteString("</table:table>")
	case *east.TableHeader:
		r.wrap(n, "<table:table-header-rows><table:table-row>", "</table:table-row></table:table-header-rows>")
	case *east.TableRow:
		r.wrap(n, "<table:table-row>", "</table:table-row>")
	case *east.TableCell:
		r.WriteString(`<table:table-cell table:style-name="Cell" office:value-type="string">`)
		if _, header := n.Parent().(*east.TableHeader); header {
			r.wrap(n, `<text:p text:style-name="TableHeading">`, "</text:p>")
		} else {
			r.wrap(n, "<text:p>", "</text:p>")
		}
		r.WriteString("</table:table-cell>")
	case *ast.HTMLBlock, *ast.RawHTML:
		// Ignore raw HTML, as in DOCX.
	default:
		r.inline(n)
	}
}

// A text:list-item cannot contain a table in ODF 1.2. Keep the rows in
// the item as paragraphs with tab stops between the cells.
func (r *renderer) tableInList(t *east.Table) {
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		// Both goldmark's header and body rows contain cells directly.
		switch row.(type) {
		case *east.TableHeader:
			r.WriteString(`<text:p text:style-name="TableHeading">`)
		case *east.TableRow:
			r.WriteString("<text:p>")
		default:
			continue
		}
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			if c != row.FirstChild() {
				r.WriteString("<text:tab/>")
			}
			r.children(c)
		}
		r.WriteString("</text:p>")
	}
}

func (r *renderer) inline(n ast.Node) {
	switch t := n.(type) {
	case *ast.Text:
		value := t.Segment.Value(r.src)
		if !t.IsRaw() {
			value = unescape(value)
		}
		_ = xml.EscapeText(&r.Builder, value)
		if t.HardLineBreak() {
			r.WriteString("<text:line-break/>")
		} else if t.SoftLineBreak() {
			r.WriteByte(' ')
		}
	case *ast.String:
		_ = xml.EscapeText(&r.Builder, t.Value)
	case *ast.Emphasis:
		style := "Italic"
		if t.Level >= 2 {
			style = "Bold"
		}
		r.wrap(n, `<text:span text:style-name="`+style+`">`, "</text:span>")
	case *east.Strikethrough:
		r.wrap(n, `<text:span text:style-name="Strike">`, "</text:span>")
	case *ast.CodeSpan:
		r.WriteString(`<text:span text:style-name="Code">`)
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			var value string
			switch child := c.(type) {
			case *ast.Text:
				value = string(child.Segment.Value(r.src))
			case *ast.String:
				value = string(child.Value)
			default:
				continue
			}
			if strings.HasSuffix(value, "\n") {
				value = strings.TrimRight(value, "\r\n") + " "
			}
			r.writeCode(value)
		}
		r.WriteString("</text:span>")
	case *ast.Link:
		r.wrap(n, linkStart(string(unescape(t.Destination))), "</text:a>")
	case *ast.AutoLink:
		url := string(t.URL(r.src))
		if t.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(url, "mailto:") {
			url = "mailto:" + url
		}
		r.WriteString(linkStart(url))
		_ = xml.EscapeText(&r.Builder, t.Label(r.src))
		r.WriteString("</text:a>")
	case *east.TaskCheckBox:
		if t.IsChecked {
			r.WriteString("[x] ")
		} else {
			r.WriteString("[ ] ")
		}
	default:
		// Includes blockquotes and the alt text of images.
		r.children(n)
	}
}

func linkStart(url string) string {
	return `<text:a text:style-name="Link" xlink:type="simple" xlink:href="` + escape(url) + `">`
}

func unescape(s []byte) []byte {
	if bytes.IndexByte(s, '&') < 0 {
		return util.UnescapePunctuations(s)
	}
	// Goldmark handles backslash escapes and references in a single pass.
	// Undo only the writer's HTML escaping before escaping the text for XML.
	var b strings.Builder
	w := bufio.NewWriterSize(&b, len(s))
	gmhtml.DefaultWriter.Write(w, s)
	_ = w.Flush()
	return []byte(html.UnescapeString(b.String()))
}

// ODF collapses runs of whitespace. Use its explicit space, tab and break
// elements for indentation, repeated spaces and line breaks in code.
func (r *renderer) writeCode(s string) {
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			r.WriteString(escape(s[start:i]))
			r.WriteString("<text:line-break/>")
		case '\t':
			r.WriteString(escape(s[start:i]))
			r.WriteString("<text:tab/>")
		case ' ':
			end := i + 1
			for end < len(s) && s[end] == ' ' {
				end++
			}
			if end == i+1 && i > start {
				continue
			}
			r.WriteString(escape(s[start:i]))
			if end == i+1 {
				r.WriteString("<text:s/>")
			} else {
				fmt.Fprintf(r, `<text:s text:c="%d"/>`, end-i)
			}
			i = end - 1
		default:
			continue
		}
		start = i + 1
	}
	r.WriteString(escape(s[start:]))
}
