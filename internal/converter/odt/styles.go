package odt

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// All styles are shared by every document. Give the two list styles a
// marker at each level so a numbered list inside a bullet list stays numbered.
var styles = buildStyles()

func buildStyles() string {
	var b strings.Builder
	b.WriteString(xml.Header + `<office:document-styles office:version="1.2"
 xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">
<office:font-face-decls>
  <style:font-face style:name="Mono" svg:font-family="'Liberation Mono'" style:font-family-generic="modern" style:font-pitch="fixed"/>
</office:font-face-decls>
<office:styles>
  <style:style style:name="Bold" style:family="text">
    <style:text-properties fo:font-weight="bold"/>
  </style:style>
  <style:style style:name="Italic" style:family="text">
    <style:text-properties fo:font-style="italic"/>
  </style:style>
  <style:style style:name="Strike" style:family="text">
    <style:text-properties style:text-line-through-style="solid"/>
  </style:style>
  <style:style style:name="Link" style:family="text">
    <style:text-properties fo:color="#145BA0" style:text-underline-style="solid"/>
  </style:style>
  <style:style style:name="Code" style:family="text">
    <style:text-properties style:font-name="Mono" fo:background-color="#F3F4F6"/>
  </style:style>
  <style:style style:name="CodeBlock" style:family="paragraph">
    <style:paragraph-properties fo:background-color="#F3F4F6" fo:padding="0.15cm" fo:margin-bottom="0.2cm"/>
    <style:text-properties style:font-name="Mono" fo:font-size="10pt"/>
  </style:style>
  <style:style style:name="Quote" style:family="paragraph">
    <style:paragraph-properties fo:margin-left="0.6cm" fo:border-left="2pt solid #B7C3CE" fo:padding-left="0.25cm"/>
  </style:style>
  <style:style style:name="Rule" style:family="paragraph">
    <style:paragraph-properties fo:border-bottom="0.75pt solid #B7C3CE"/>
  </style:style>
  <style:style style:name="TableHeading" style:family="paragraph">
    <style:text-properties fo:font-weight="bold"/>
  </style:style>
`)
	for i, size := range []int{22, 18, 16, 14, 12, 11} {
		fmt.Fprintf(&b, `<style:style style:name="H%d" style:family="paragraph" style:default-outline-level="%d">
  <style:paragraph-properties fo:margin-top="0.4cm" fo:margin-bottom="0.2cm" fo:keep-with-next="always"/>
  <style:text-properties fo:font-size="%dpt" fo:font-weight="bold"/>
</style:style>`, i+1, i+1, size)
	}
	b.WriteString(`<text:list-style style:name="Bullets">`)
	for level := 1; level <= 10; level++ {
		fmt.Fprintf(&b, `<text:list-level-style-bullet text:level="%d" text:bullet-char="•">
  <style:list-level-properties text:space-before="%dcm" text:min-label-width="0.6cm"/>
</text:list-level-style-bullet>`, level, level-1)
	}
	b.WriteString(`</text:list-style><text:list-style style:name="Numbers">`)
	for level := 1; level <= 10; level++ {
		fmt.Fprintf(&b, `<text:list-level-style-number text:level="%d" style:num-format="1" style:num-suffix=".">
  <style:list-level-properties text:space-before="%dcm" text:min-label-width="0.6cm"/>
</text:list-level-style-number>`, level, level-1)
	}
	b.WriteString(`</text:list-style></office:styles></office:document-styles>`)
	return b.String()
}
