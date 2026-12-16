// Command md2 converts markdown files to other formats (currently PDF).
//
// Usage:
//
//	md2 [-o output] [-f format] input.md [input2.md ...]
//
// With more than one input file, they are concatenated in the order given
// into a single document before conversion. Each file's relative image
// references are resolved against its own directory.
//
// An input of "-" reads markdown from stdin (flags must precede it); this
// requires -o or -stdout, since there is no input name to derive one from.
//
// If -o is omitted, the output filename is the (first) input with its
// extension replaced by the format. If -f is omitted, the format is inferred
// from the output extension, defaulting to pdf.
//
// With -stdout the converted result is written to standard output instead of a
// file (single format only); pass -o as well to also write the file.
//
// With -serve the inputs are served over HTTP on the loopback address at an
// OS-assigned port instead of being written to files; the server runs until
// interrupted (Ctrl-C). The root page groups inputs under their directory
// headings, with one row per input and a link per registered format at
// /<name>.<format>, where name is the cleaned input path with sub-directories
// and the extension preserved; a route converts its
// document on demand at request time, so a browser refresh picks up edits.
// Files and directories may be mixed. With exactly one input and one -f format
// that route opens on launch instead of the pick page. -serve cannot be
// combined with -o, -stdout, or -per-file, cannot read stdin (-), rejects a
// comma-separated -f list, and allows -f only with a single input.
package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/rapatao/md2/internal/cli"
)

// version is the build version, overridden at release time via -ldflags.
var version = "dev"

// resolveVersion returns version, falling back to the module version embedded
// by `go install pkg@version` when ldflags didn't set one (e.g. dev builds).
func resolveVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

func main() {
	if err := cli.Run(os.Args[1:], resolveVersion(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "md2:", err)
		os.Exit(1)
	}
}
