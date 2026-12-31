// Package odt converts Markdown to OpenDocument Text (ODF 1.2).
package odt

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"hash/crc32"
	"io"
	"strings"

	"github.com/rapatao/md2/internal/converter"
	"github.com/rapatao/md2/internal/converter/html"
)

func init() { converter.Register("odt", Converter{}) }

// Converter writes an editable OpenDocument Text package.
type Converter struct{}

const mediaType = "application/vnd.oasis.opendocument.text"

func (Converter) Convert(src []byte, w io.Writer) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// The first entry must be stored with no extra fields. LibreOffice
	// needs its size in the local header, not a trailing data descriptor.
	const size = uint64(len(mediaType))
	mt, err := zw.CreateRaw(&zip.FileHeader{
		Name:               "mimetype",
		Method:             zip.Store,
		ReaderVersion:      10, // ZIP 1.0 for stored data
		CRC32:              crc32.ChecksumIEEE([]byte(mediaType)),
		CompressedSize64:   size,
		UncompressedSize64: size,
	})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(mt, mediaType); err != nil {
		return err
	}
	parts := []struct{ name, data string }{
		{"META-INF/manifest.xml", manifest},
		{"content.xml", content(src)},
		{"styles.xml", styles},
		{"meta.xml", metadata(html.DocumentTitle(src), html.Author)},
	}
	for _, p := range parts {
		entry, err := zw.Create(p.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, p.data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	_, err = buf.WriteTo(w)
	return err
}

const manifest = xml.Header + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">
  <manifest:file-entry manifest:full-path="/" manifest:version="1.2" manifest:media-type="` + mediaType + `"/>
  <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
  <manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>
  <manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`

func metadata(title, author string) string {
	var b strings.Builder
	b.WriteString(xml.Header + `<office:document-meta office:version="1.2"
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:dc="http://purl.org/dc/elements/1.1/"
 xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"><office:meta>`)
	if title != "" {
		b.WriteString("<dc:title>" + escape(title) + "</dc:title>")
	}
	if author != "" {
		name := escape(author)
		b.WriteString("<meta:initial-creator>" + name + "</meta:initial-creator><dc:creator>" + name + "</dc:creator>")
	}
	b.WriteString("</office:meta></office:document-meta>")
	return b.String()
}

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
