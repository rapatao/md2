// Package merge concatenates multiple markdown files, in order, into a
// single source document.
package merge

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rapatao/md2/internal/urlref"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Inputs reads and concatenates the given files, in order, into a single
// markdown source separated by blank lines (forcing a fresh block boundary so
// the last line of one file never merges into the first line of the next).
// An input of "-" reads from stdin instead of a file; its relative image
// references (when merged) resolve against the working directory.
// For multiple inputs, converters resolve the merged document against
// the first file's directory. Rebase inline images from other directories
// on that directory, even when an input path is absolute.
func Inputs(inputs []string, stdin io.Reader) ([]byte, error) {
	parts := make([][]byte, len(inputs))
	var baseDir string
	for i, in := range inputs {
		src, err := readInput(in, stdin)
		if err != nil {
			return nil, err
		}
		if len(inputs) > 1 {
			dir, err := filepath.Abs(filepath.Dir(in))
			if err != nil {
				return nil, err
			}
			if i == 0 {
				baseDir = dir
			}
			// Keep the absolute path if the files are on different volumes.
			if rel, err := filepath.Rel(baseDir, dir); err == nil {
				dir = rel
			}
			if dir != "." {
				src = RewriteRelativeImagePaths(src, dir)
			}
		}
		parts[i] = bytes.TrimRight(src, "\n")
	}
	return bytes.Join(parts, []byte("\n\n")), nil
}

// readInput returns the bytes of one input: stdin when in is "-", otherwise
// the named file.
func readInput(in string, stdin io.Reader) ([]byte, error) {
	if in == "-" {
		src, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return src, nil
	}
	src, err := os.ReadFile(in)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", in, err)
	}
	return src, nil
}

// RewriteRelativeImagePaths resolves relative markdown image destinations
// against baseDir, leaving URLs and absolute paths untouched.
func RewriteRelativeImagePaths(src []byte, baseDir string) []byte {
	if !bytes.Contains(src, []byte("![")) {
		return src
	}
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).
		Parser().Parse(text.NewReader(src))
	var out bytes.Buffer
	last := 0
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !entering || !ok || img.Reference != nil || img.Pos() < last {
			return ast.WalkContinue, nil
		}
		dest := string(img.Destination)
		if dest == "" || filepath.IsAbs(dest) || urlref.HasScheme(dest) {
			return ast.WalkContinue, nil
		}
		// Goldmark slices inline destinations directly from the source.
		// Match that exact slice, since the label or title can repeat the path.
		start := img.Pos()
		for start < len(src) && &src[start] != &img.Destination[0] {
			start++
		}
		if start == len(src) {
			return ast.WalkContinue, nil
		}
		quoted := start > 0 && src[start-1] == '<'
		path := filepath.ToSlash(filepath.Join(baseDir, filepath.FromSlash(dest)))
		if !quoted && strings.ContainsAny(baseDir, " \t()") {
			path = "<" + path + ">"
		}
		out.Write(src[last:start])
		out.WriteString(path)
		last = start + len(dest)
		return ast.WalkContinue, nil
	})
	out.Write(src[last:])
	return out.Bytes()
}
