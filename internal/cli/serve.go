package cli

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/rapatao/md2/internal/converter"
	"github.com/rapatao/md2/internal/merge"
)

// runServe validates and prepares the inputs, then serves them over HTTP on a
// loopback listener until interrupted.
func runServe(o *options, args []string) error {
	names, byName, landing, err := prepareServe(o, args)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	fmt.Printf("serving %d document(s) at %s/\n", len(names), base)

	target := base + "/"
	if landing != "" {
		target = base + landing
	}
	openBrowser(target)

	srv := &http.Server{Handler: newServeHandlerFor(names, byName)}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "md2: serve: %v\n", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	<-ctx.Done()
	return nil
}

// prepareServe validates the serve-only flag combinations, expands inputs,
// dedupes by served name, and resolves the optional landing path.
func prepareServe(o *options, args []string) (names []string, byName map[string]string, landing string, err error) {
	if o.output != "" {
		return nil, nil, "", fmt.Errorf("-serve cannot be combined with -o")
	}
	if o.stdout {
		return nil, nil, "", fmt.Errorf("-serve cannot be combined with -stdout")
	}
	if o.perFile {
		return nil, nil, "", fmt.Errorf("-serve cannot be combined with -per-file")
	}
	if strings.Contains(o.format, ",") {
		return nil, nil, "", fmt.Errorf("-serve accepts a single -f format, not a comma list")
	}
	format := strings.TrimSpace(o.format)
	if format != "" {
		if _, err := converter.Get(format); err != nil {
			return nil, nil, "", err
		}
	}
	for _, arg := range args {
		if arg == "-" {
			return nil, nil, "", fmt.Errorf("-serve does not read stdin (-)")
		}
	}

	var files []string
	for _, arg := range args {
		info, statErr := os.Stat(arg)
		if statErr != nil {
			return nil, nil, "", statErr
		}
		if info.IsDir() {
			expanded, err := markdownFiles(arg, o.recursive)
			if err != nil {
				return nil, nil, "", err
			}
			files = append(files, expanded...)
			continue
		}
		files = append(files, arg)
	}

	byName = make(map[string]string, len(files))
	for _, path := range files {
		name := serveName(path)
		if _, ok := byName[name]; ok {
			continue
		}
		byName[name] = path
		names = append(names, name)
	}

	if format != "" {
		if len(names) > 1 {
			return nil, nil, "", fmt.Errorf("-f with -serve requires a single input file")
		}
		if len(names) == 1 {
			landing = serveHref(format, names[0])
		}
	}
	return names, byName, landing, nil
}

func serveName(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "/")
}

func serveHref(format, name string) string {
	segs := strings.Split(name, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "/" + strings.Join(segs, "/") + "." + format
}

func contentType(format string) string {
	switch format {
	case "html":
		return "text/html; charset=utf-8"
	case "txt":
		return "text/plain; charset=utf-8"
	case "pdf":
		return "application/pdf"
	case "epub":
		return "application/epub+zip"
	case "docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case "odt":
		return "application/vnd.oasis.opendocument.text"
	default:
		return "application/octet-stream"
	}
}

const servePage = `{{define "group"}}<section class="group{{if .Depth}} nested{{end}}{{if .Structural}} structural{{end}}"><h2 class="group-title">{{.Label}}</h2>
{{range .Entries}}{{$name := .Name}}<section class="doc"><h2>{{base .Name}}</h2><div class="links">{{range .Links}}<a href="{{.Href}}" title="{{$name}}">{{.Format}}</a>{{end}}</div></section>
{{end}}{{range .Groups}}{{template "group" .}}{{end}}</section>
{{end}}<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>md2</title>
<style>
:root{--bg:#f5f6f8;--card:#fff;--fg:#1a1d21;--line:#dfe3e8;--accent:#2563eb;--accent-fg:#fff}
@media (prefers-color-scheme:dark){:root{--bg:#14171a;--card:#1e2328;--fg:#e6e9ed;--line:#2f363d;--accent:#6ea8fe;--accent-fg:#101418}}
*{box-sizing:border-box}
body{margin:0;padding:2rem;background:var(--bg);color:var(--fg);font:16px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif}
h1{font-size:1.6rem;margin:0 0 .25rem}
.group{margin-bottom:.9rem;padding-top:.75rem}
.group.nested{margin:.75rem 0 0;padding-left:.9rem;border-left:2px solid var(--line)}
.group-title{margin:0 0 .25rem;font:600 .8rem/1.4 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;opacity:.7;overflow-wrap:anywhere}
.group.structural>.group-title{font-weight:400}
.group-title::before{content:"\1F4C1\00a0"}
.doc{display:flex;align-items:center;justify-content:space-between;gap:1rem;padding:.4rem .6rem;border-radius:.35rem}
.doc+.doc,.doc+.group,.group+.doc,.group+.group{border-top:1px solid var(--line)}
.doc:hover{background:var(--card)}
.doc h2{margin:0;min-width:0;font:500 .9rem/1.4 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;overflow-wrap:anywhere}
.doc h2::before{content:"\1F4C4\00a0"}
.links{display:flex;flex-wrap:wrap;justify-content:flex-end;gap:.3rem;flex-shrink:0}
.links a{display:inline-block;padding:.2rem .6rem;border:1px solid var(--line);border-radius:999px;color:var(--accent);text-decoration:none;font-size:.8rem}
.links a:hover{background:var(--accent);border-color:var(--accent);color:var(--accent-fg)}
</style>
</head>
<body>
<main>
<h1>md2</h1>
{{range .}}{{template "group" .}}{{end}}</main>
</body>
</html>
`

type serveEntry struct {
	Name  string
	Links []serveLink
}

type serveGroup struct {
	Dir        string
	Label      string
	Depth      int
	Structural bool
	Entries    []serveEntry
	Groups     []*serveGroup
}

type serveLink struct {
	Format string
	Href   string
}

// newServeHandler builds a handler over a name map, listing names in sorted
// order for callers without the startup name list.
func newServeHandler(byName map[string]string) http.Handler {
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	return newServeHandlerFor(names, byName)
}

func groupServeEntries(entries []serveEntry) []*serveGroup {
	var roots []*serveGroup
	nodes := make(map[string]*serveGroup)
	var ensure func(dir string) *serveGroup
	ensure = func(dir string) *serveGroup {
		if g, ok := nodes[dir]; ok {
			return g
		}
		g := &serveGroup{Dir: dir}
		nodes[dir] = g
		if dir == "" {
			roots = append(roots, g)
			return g
		}
		parent := path.Dir(dir)
		if parent == "." {
			parent = ""
		}
		if parent == dir || parent == "" && isDriveSegment(dir) {
			roots = append(roots, g)
			return g
		}
		if p, ok := nodes[parent]; ok {
			p.Groups = append(p.Groups, g)
		} else if parent == "" {
			roots = append(roots, g)
		} else {
			p := ensure(parent)
			p.Groups = append(p.Groups, g)
		}
		return g
	}
	for _, entry := range entries {
		dir := path.Dir(entry.Name)
		if dir == "." {
			dir = ""
		}
		g := ensure(dir)
		g.Entries = append(g.Entries, entry)
	}
	var finalize func(g *serveGroup, parentDir string)
	finalize = func(g *serveGroup, parentDir string) {
		for len(g.Entries) == 0 && !isServeRootWrapper(g.Dir) &&
			len(g.Groups) == 1 && len(g.Groups[0].Entries) == 0 {
			child := g.Groups[0]
			g.Dir = child.Dir
			g.Groups = child.Groups
		}
		g.Structural = len(g.Entries) == 0
		g.Label, g.Depth = serveGroupDirMeta(g.Dir, parentDir, g.Structural)
		for _, child := range g.Groups {
			finalize(child, g.Dir)
		}
	}
	for _, r := range roots {
		finalize(r, "")
	}
	return roots
}

func isServeRootWrapper(dir string) bool {
	return dir == "/" || isDriveSegment(dir)
}

func serveDirSegments(dir string) []string {
	if dir == "" || dir == "/" || isDriveSegment(dir) {
		return nil
	}
	segs := strings.Split(dir, "/")
	if isDriveSegment(segs[0]) || segs[0] == "" {
		segs = segs[1:]
	}
	return segs
}

func serveGroupDirMeta(dir, parentDir string, structural bool) (string, int) {
	if dir == "/" {
		return "/", 0
	}
	if dir == "" || isDriveSegment(dir) {
		return "./", 0
	}
	segs := serveDirSegments(dir)
	last := segs[len(segs)-1]
	if structural {
		parentSegs := serveDirSegments(parentDir)
		rel := segs
		if len(parentSegs) <= len(segs) {
			rel = segs[len(parentSegs):]
		}
		return strings.Join(rel, "/") + "/", len(segs)
	}
	return last + "/", len(segs)
}

func isDriveSegment(s string) bool {
	if len(s) != 2 || s[1] != ':' {
		return false
	}
	return s[0] >= 'A' && s[0] <= 'Z' || s[0] >= 'a' && s[0] <= 'z'
}

func newServeHandlerFor(names []string, byName map[string]string) http.Handler {
	tmpl := template.Must(template.New("pick").Funcs(template.FuncMap{"base": path.Base}).Parse(servePage))
	formats := converter.Formats()
	var mu sync.Mutex

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		entries := make([]serveEntry, 0, len(names))
		for _, name := range names {
			entry := serveEntry{Name: name, Links: make([]serveLink, 0, len(formats))}
			for _, format := range formats {
				entry.Links = append(entry.Links, serveLink{Format: format, Href: serveHref(format, name)})
			}
			entries = append(entries, entry)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tmpl.Execute(w, groupServeEntries(entries))
	})
	// Last-dot split: a name ending in ".<format>" needs another format suffix
	// to be requested as that format (e.g. /x.md.pdf.html for file x.md.pdf).
	mux.HandleFunc("GET /{rest...}", func(w http.ResponseWriter, r *http.Request) {
		rest := r.PathValue("rest")
		dot := strings.LastIndexByte(rest, '.')
		if dot < 0 {
			http.NotFound(w, r)
			return
		}
		name, format := rest[:dot], rest[dot+1:]
		conv, err := converter.Get(format)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		path, ok := byName[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var buf bytes.Buffer
		mu.Lock()
		src, err := merge.Inputs([]string{path}, nil)
		if err == nil {
			err = convert(conv, src, path, &buf)
		}
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType(format))
		_, _ = w.Write(buf.Bytes())
	})
	return mux
}

// openBrowser opens u with the platform's URL handler, ignoring failures.
func openBrowser(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	_ = cmd.Start()
}
