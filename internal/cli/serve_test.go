package cli

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/rapatao/md2/internal/converter"
)

func writeServeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestServeRejectsBadCombinations(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "one.md")
	f2 := filepath.Join(dir, "two.md")
	writeServeFile(t, f1, "# One")
	writeServeFile(t, f2, "# Two")
	twoDir := filepath.Join(dir, "two")
	writeServeFile(t, filepath.Join(twoDir, "a.md"), "# A")
	writeServeFile(t, filepath.Join(twoDir, "b.md"), "# B")
	emptyDir := filepath.Join(dir, "empty")
	if err := os.Mkdir(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.md")

	tests := []struct {
		name string
		args []string
	}{
		{"with -o", []string{"-serve", "-o", filepath.Join(dir, "out.html"), f1}},
		{"with -stdout", []string{"-serve", "-stdout", f1}},
		{"with -per-file", []string{"-serve", "-per-file", f1}},
		{"stdin dash", []string{"-serve", "-"}},
		{"comma format", []string{"-serve", "-f", "html,pdf", f1}},
		{"format with two files", []string{"-serve", "-f", "html", f1, f2}},
		{"format with dir expanding to two", []string{"-serve", "-f", "html", twoDir}},
		{"unknown format", []string{"-serve", "-f", "bogus", f1}},
		{"missing file", []string{"-serve", missing}},
		{"empty dir", []string{"-serve", emptyDir}},
		{"no inputs", []string{"-serve"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := run(tt.args); err == nil {
				t.Fatalf("expected error for %v", tt.args)
			}
		})
	}
}

func TestServePrepareExpansion(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeServeFile(t, "doc.md", "# Doc")
	writeServeFile(t, "notes.md", "# Notes")
	writeServeFile(t, "sub/intro.md", "# Intro")
	writeServeFile(t, "sub/deep/leaf.md", "# Leaf")
	writeServeFile(t, "other/extra.md", "# Extra")

	tests := []struct {
		name      string
		recursive bool
		args      []string
		want      []string
	}{
		{
			name: "dir top-level only",
			args: []string{"."},
			want: []string{"doc.md", "notes.md"},
		},
		{
			name:      "dir recursive",
			recursive: true,
			args:      []string{"."},
			want:      []string{"doc.md", "notes.md", "other/extra.md", "sub/intro.md", "sub/deep/leaf.md"},
		},
		{
			name: "mixed file and dir",
			args: []string{"sub/intro.md", "other"},
			want: []string{"sub/intro.md", "other/extra.md"},
		},
		{
			name: "argument order preserved",
			args: []string{"other", "doc.md"},
			want: []string{"other/extra.md", "doc.md"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			names, _, _, err := prepareServe(&options{recursive: tt.recursive}, tt.args)
			if err != nil {
				t.Fatalf("prepareServe: %v", err)
			}
			if !reflect.DeepEqual(names, tt.want) {
				t.Errorf("names = %v, want %v", names, tt.want)
			}
		})
	}

	if got := serveName("./a/../b.md"); got != "b.md" {
		t.Errorf("serveName cleaning = %q, want b.md", got)
	}
	if got := serveName("/a/b.md"); got != "a/b.md" {
		t.Errorf("serveName leading slash = %q, want a/b.md", got)
	}
}

func TestServeDedupe(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeServeFile(t, "doc.md", "# Doc")
	writeServeFile(t, "sub/intro.md", "# Intro")

	names, byName, _, err := prepareServe(&options{}, []string{"doc.md", "doc.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"doc.md"}) || len(byName) != 1 {
		t.Errorf("same path twice: names=%v byName=%v", names, byName)
	}

	names, byName, _, err = prepareServe(&options{}, []string{"./doc.md", "doc.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"doc.md"}) || len(byName) != 1 {
		t.Errorf("two spellings: names=%v byName=%v", names, byName)
	}

	names, byName, _, err = prepareServe(&options{}, []string{"doc.md", "."})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"doc.md"}) || len(byName) != 1 {
		t.Errorf("file overlapping dir: names=%v byName=%v", names, byName)
	}
}

func TestServeLanding(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeServeFile(t, "doc.md", "# Doc")
	writeServeFile(t, "other.md", "# Other")
	writeServeFile(t, "sub/intro.md", "# Intro")

	_, _, landing, err := prepareServe(&options{format: "html"}, []string{"doc.md"})
	if err != nil {
		t.Fatal(err)
	}
	if landing != "/doc.md.html" {
		t.Errorf("landing = %q, want /doc.md.html", landing)
	}

	_, _, landing, err = prepareServe(&options{format: "pdf"}, []string{"sub/intro.md"})
	if err != nil {
		t.Fatal(err)
	}
	if landing != "/sub/intro.md.pdf" {
		t.Errorf("nested landing = %q, want /sub/intro.md.pdf", landing)
	}

	_, _, landing, err = prepareServe(&options{}, []string{"doc.md", "other.md"})
	if err != nil {
		t.Fatal(err)
	}
	if landing != "" {
		t.Errorf("two inputs landing = %q, want empty", landing)
	}

	_, _, landing, err = prepareServe(&options{}, []string{"doc.md"})
	if err != nil {
		t.Fatal(err)
	}
	if landing != "" {
		t.Errorf("no format landing = %q, want empty", landing)
	}
}

func TestServeHandler(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeServeFile(t, "one.md", "# One Doc")
	writeServeFile(t, "two.md", "# Two Doc")
	writeServeFile(t, "a&b.md", "# Amp Doc")
	writeServeFile(t, "my doc.md", "# Space Doc")
	writeServeFile(t, "sub/intro.md", "# Intro Doc")
	writeServeFile(t, "dupA/readme.md", "# Readme A")
	writeServeFile(t, "dupB/readme.md", "# Readme B")
	writeServeFile(t, "img/doc.md", "# Image Doc\n\n![pic](pic.png)\n")
	writeServeFile(t, "img/pic.png", "\x89PNG\r\n\x1a\n")
	writeServeFile(t, "x.md", "# X Markdown")
	writeServeFile(t, "x.md.txt", "# X Txt Name")

	extDir := t.TempDir()
	absPath := filepath.Join(extDir, "abs.md")
	writeServeFile(t, absPath, "# Abs Doc")

	args := []string{
		"one.md", "two.md", "a&b.md", "my doc.md", "sub/intro.md",
		"dupA/readme.md", "dupB/readme.md", "img/doc.md", "x.md", "x.md.txt", absPath,
	}
	names, byName, _, err := prepareServe(&options{}, args)
	if err != nil {
		t.Fatal(err)
	}
	h := newServeHandler(byName)

	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		return rec
	}

	rec := get("/")
	if rec.Code != 200 {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()
	formats := converter.Formats()
	if got := strings.Count(body, `<section class="doc">`); got != len(names) {
		t.Errorf("rows = %d, want %d\n%s", got, len(names), body)
	}
	for _, want := range []string{
		`<h2 class="group-title">./</h2>`,
		`<h2 class="group-title">sub/</h2>`,
		`<h2 class="group-title">dupA/</h2>`,
		`<h2 class="group-title">dupB/</h2>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("pick page missing group heading %s\n%s", want, body)
		}
	}
	if !strings.Contains(body, `<section class="group nested"><h2 class="group-title">sub/</h2>`) {
		t.Errorf("pick page missing nested group container:\n%s", body)
	}
	if strings.Contains(body, `<section class="group nested"><h2 class="group-title">./</h2>`) {
		t.Errorf("root group should not be nested:\n%s", body)
	}
	if !strings.Contains(body, `.group.nested{margin:.75rem 0 0;padding-left:.9rem;border-left:2px solid var(--line)}`) {
		t.Errorf("pick page missing nested guide styles:\n%s", body)
	}
	if got := strings.Count(body, "<a href="); got != len(names)*len(formats) {
		t.Errorf("links = %d, want %d\n%s", got, len(names)*len(formats), body)
	}
	for _, format := range formats {
		want := fmt.Sprintf(`href="/one.md.%s"`, format)
		if !strings.Contains(body, want) {
			t.Errorf("pick page missing %s", want)
		}
	}
	for _, want := range []string{
		`<h2>one.md</h2>`,
		`<h2>intro.md</h2>`,
		`title="sub/intro.md"`,
		`href="/sub/intro.md.html"`,
		`href="/dupA/readme.md.html"`,
		`href="/dupB/readme.md.html"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("pick page missing %s\n%s", want, body)
		}
	}
	if strings.Contains(body, `<h2>sub/intro.md</h2>`) {
		t.Errorf("pick page heading should show basename only:\n%s", body)
	}
	if got := strings.Count(body, `<h2>readme.md</h2>`); got != 2 {
		t.Errorf("duplicate basenames = %d, want 2\n%s", got, body)
	}
	if !strings.Contains(body, "<h2>a&amp;b.md</h2>") || !strings.Contains(body, "a&amp;b.md") || strings.Contains(body, "a&b.md") {
		t.Errorf("pick page name not HTML-escaped:\n%s", body)
	}
	if !strings.Contains(body, `href="/my%20doc.md.html"`) {
		t.Errorf("pick page missing space-escaped href:\n%s", body)
	}

	rec = get("/one.md.html")
	if rec.Code != 200 {
		t.Fatalf("GET /one.md.html status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("html content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "One Doc") || strings.Contains(rec.Body.String(), "Two Doc") {
		t.Errorf("html body isolation failed")
	}

	rec = get("/one.md.txt")
	if rec.Code != 200 {
		t.Fatalf("GET /one.md.txt status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("txt content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "One Doc") {
		t.Errorf("txt body missing content")
	}

	rec = get("/one.md.odt")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/vnd.oasis.opendocument.text" || !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Errorf("ODT response: status %d, content type %q, size %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}

	rec = get("/img/doc.md.html")
	if rec.Code != 200 {
		t.Fatalf("GET img doc status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `src="data:image/png;base64,iVBORw0KGgo="`) {
		t.Errorf("relative image not resolved against file directory:\n%s", rec.Body.String())
	}

	rec = get("/sub/intro.md.html")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Intro Doc") {
		t.Errorf("nested route failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	for _, c := range []struct{ path, want string }{
		{"/dupA/readme.md.html", "Readme A"},
		{"/dupB/readme.md.html", "Readme B"},
	} {
		rec = get(c.path)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: code=%d body=%q", c.path, rec.Code, rec.Body.String())
		}
	}
	if bodyA := get("/dupA/readme.md.html").Body.String(); strings.Contains(bodyA, "Readme B") {
		t.Errorf("duplicate basename route contents mixed")
	}

	rec = get("/x.md.txt.html")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "X Txt Name") {
		t.Errorf("format-suffixed name route: code=%d body=%q", rec.Code, rec.Body.String())
	}
	rec = get("/x.md.txt")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		!strings.Contains(rec.Body.String(), "X Markdown") || strings.Contains(rec.Body.String(), "X Txt Name") {
		t.Errorf("last-dot split route: code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	if target := serveHref("html", "my doc.md"); target != "/my%20doc.md.html" {
		t.Errorf("serveHref space = %q", target)
	}
	rec = get("/my%20doc.md.html")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Space Doc") {
		t.Errorf("space filename route: code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = get("/a&b.md.html")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Amp Doc") {
		t.Errorf("amp filename route: code=%d body=%q", rec.Code, rec.Body.String())
	}

	absName := serveName(absPath)
	if strings.HasPrefix(absName, "/") {
		t.Errorf("serveName kept leading slash: %q", absName)
	}
	rec = get(serveHref("html", absName))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Abs Doc") {
		t.Errorf("absolute path route: code=%d body=%q", rec.Code, rec.Body.String())
	}

	for _, c := range []struct {
		name   string
		path   string
		status int
	}{
		{"old route shape", "/html/one.md", 404},
		{"unknown format suffix", "/one.md.nope", 404},
		{"missing suffix", "/one.md", 404},
		{"empty suffix", "/one.md.", 404},
		{"unknown name", "/missing.md.html", 404},
		{"encoded traversal slash", "/..%2fone.md.html", 404},
		{"encoded traversal dots", "/%2e%2e/one.md.html", 404},
		{"nested encoded traversal", "/sub/..%2f..%2fone.md.html", 404},
	} {
		rec = get(c.path)
		if rec.Code != c.status {
			t.Errorf("%s (%s) status = %d, want %d", c.name, c.path, rec.Code, c.status)
		}
	}

	wantCT := map[string]string{
		"html": "text/html; charset=utf-8",
		"txt":  "text/plain; charset=utf-8",
		"pdf":  "application/pdf",
		"epub": "application/epub+zip",
		"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"odt":  "application/vnd.oasis.opendocument.text",
		"x":    "application/octet-stream",
	}
	for format, want := range wantCT {
		if got := contentType(format); got != want {
			t.Errorf("contentType(%q) = %q, want %q", format, got, want)
		}
	}

	if err := os.Remove(filepath.Join(dir, "one.md")); err != nil {
		t.Fatal(err)
	}
	rec = get("/one.md.html")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "one.md") {
		t.Errorf("conversion failure: code=%d body=%q", rec.Code, rec.Body.String())
	}
}

func serveEntries(names ...string) []serveEntry {
	entries := make([]serveEntry, len(names))
	for i, name := range names {
		entries[i] = serveEntry{Name: name}
	}
	return entries
}

func entryNames(g *serveGroup) []string {
	names := make([]string, len(g.Entries))
	for i, e := range g.Entries {
		names[i] = e.Name
	}
	return names
}

func TestServeGroupSingleFile(t *testing.T) {
	groups := groupServeEntries(serveEntries("doc.md"))
	if len(groups) != 1 || groups[0].Label != "./" || groups[0].Depth != 0 || len(groups[0].Groups) != 0 {
		t.Fatalf("groups = %+v", groups)
	}
	if got := entryNames(groups[0]); !reflect.DeepEqual(got, []string{"doc.md"}) {
		t.Errorf("entries = %v", got)
	}
}

func TestServeGroupNestedContainment(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"doc.md", "sub/intro.md", "sub/deep/leaf.md", "sub/deep/deeper/tip.md",
	))
	if len(groups) != 1 || groups[0].Label != "./" || groups[0].Depth != 0 {
		t.Fatalf("roots = %+v", groups)
	}
	sub := groups[0].Groups
	if len(sub) != 1 || sub[0].Label != "sub/" || sub[0].Depth != 1 {
		t.Fatalf("sub = %+v", sub)
	}
	if got := entryNames(sub[0]); !reflect.DeepEqual(got, []string{"sub/intro.md"}) {
		t.Errorf("sub entries = %v", got)
	}
	deep := sub[0].Groups
	if len(deep) != 1 || deep[0].Label != "deep/" || deep[0].Depth != 2 {
		t.Fatalf("deep = %+v", deep)
	}
	if got := entryNames(deep[0]); !reflect.DeepEqual(got, []string{"sub/deep/leaf.md"}) {
		t.Errorf("deep entries = %v", got)
	}
	deeper := deep[0].Groups
	if len(deeper) != 1 || deeper[0].Label != "deeper/" || deeper[0].Depth != 3 {
		t.Fatalf("deeper = %+v", deeper)
	}
	if got := entryNames(deeper[0]); !reflect.DeepEqual(got, []string{"sub/deep/deeper/tip.md"}) {
		t.Errorf("deeper entries = %v", got)
	}
	if len(deeper[0].Groups) != 0 {
		t.Errorf("deeper children = %+v", deeper[0].Groups)
	}
}

func TestServeGroupEntriesDistribution(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"doc.md", "sub/a.md", "other/b.md", "sub/c.md", "doc2.md",
	))
	if len(groups) != 1 || groups[0].Label != "./" {
		t.Fatalf("roots = %+v", groups)
	}
	if got := entryNames(groups[0]); !reflect.DeepEqual(got, []string{"doc.md", "doc2.md"}) {
		t.Errorf("root entries = %v", got)
	}
	if len(groups[0].Groups) != 2 {
		t.Fatalf("root children = %+v", groups[0].Groups)
	}
	sub, other := groups[0].Groups[0], groups[0].Groups[1]
	if sub.Label != "sub/" || other.Label != "other/" {
		t.Fatalf("children = %q, %q", sub.Label, other.Label)
	}
	if got := entryNames(sub); !reflect.DeepEqual(got, []string{"sub/a.md", "sub/c.md"}) {
		t.Errorf("sub entries = %v", got)
	}
	if got := entryNames(other); !reflect.DeepEqual(got, []string{"other/b.md"}) {
		t.Errorf("other entries = %v", got)
	}
}

func TestServeGroupInterleavedOrder(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"sub/deep/leaf.md", "doc.md", "other/extra.md",
	))
	if len(groups) != 2 {
		t.Fatalf("roots = %+v", groups)
	}
	sub := groups[0]
	if sub.Label != "sub/" || sub.Depth != 1 || !sub.Structural || len(sub.Entries) != 0 {
		t.Fatalf("structural group = %+v", sub)
	}
	if len(sub.Groups) != 1 || sub.Groups[0].Label != "deep/" || sub.Groups[0].Depth != 2 || sub.Groups[0].Structural {
		t.Fatalf("deep group = %+v", sub.Groups)
	}
	if got := entryNames(sub.Groups[0]); !reflect.DeepEqual(got, []string{"sub/deep/leaf.md"}) {
		t.Errorf("deep entries = %v", got)
	}
	root := groups[1]
	if root.Label != "./" || root.Depth != 0 || root.Structural {
		t.Fatalf("root = %+v", root)
	}
	if len(root.Groups) != 1 || root.Groups[0].Label != "other/" || root.Groups[0].Depth != 1 {
		t.Errorf("root children = %+v", root.Groups)
	}
}

func TestServeGroupFallbackDepth(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"a/one.md", "b/deep/two.md",
	))
	if len(groups) != 2 || groups[0].Label != "a/" || groups[1].Label != "b/" || groups[1].Depth != 1 || !groups[1].Structural {
		t.Fatalf("unrelated roots = %+v", groups)
	}
	if len(groups[0].Groups) != 0 {
		t.Errorf("a received children: %+v", groups[0].Groups)
	}
	if len(groups[1].Groups) != 1 || groups[1].Groups[0].Label != "deep/" || groups[1].Groups[0].Depth != 2 {
		t.Errorf("b children = %+v", groups[1].Groups)
	}
	if got := entryNames(groups[1].Groups[0]); !reflect.DeepEqual(got, []string{"b/deep/two.md"}) {
		t.Errorf("b/deep entries = %v", got)
	}

	groups = groupServeEntries(serveEntries(
		"a/one.md", "doc.md", "b/deep/two.md",
	))
	if len(groups) != 2 || groups[0].Label != "a/" || groups[1].Label != "./" || groups[1].Structural {
		t.Fatalf("closed parent roots = %+v", groups)
	}
	if len(groups[0].Groups) != 0 {
		t.Errorf("a received children: %+v", groups[0].Groups)
	}
	b := groups[1].Groups
	if len(b) != 1 || b[0].Label != "b/" || b[0].Depth != 1 || !b[0].Structural {
		t.Fatalf("root children = %+v", b)
	}
	if len(b[0].Groups) != 1 || b[0].Groups[0].Label != "deep/" || b[0].Groups[0].Depth != 2 {
		t.Errorf("b children = %+v", b[0].Groups)
	}

	groups = groupServeEntries(serveEntries(
		"doc.md", "C:/x/a.md",
	))
	if len(groups) != 2 || groups[0].Label != "./" || groups[0].Structural || groups[1].Label != "./" || groups[1].Depth != 0 || !groups[1].Structural {
		t.Fatalf("mixed roots = %+v", groups)
	}
	if len(groups[0].Groups) != 0 {
		t.Errorf("doc root received children: %+v", groups[0].Groups)
	}
	if len(groups[1].Groups) != 1 || groups[1].Groups[0].Label != "x/" || groups[1].Groups[0].Depth != 1 {
		t.Errorf("drive root children = %+v", groups[1].Groups)
	}
}

func TestServeGroupWindowsDrive(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		depth int
	}{
		{"C:/doc.md", "./", 0},
		{"C:/x/doc.md", "./", 0},
	} {
		groups := groupServeEntries(serveEntries(tc.name))
		if len(groups) != 1 || groups[0].Label != tc.label || groups[0].Depth != tc.depth {
			t.Errorf("%s: groups = %+v", tc.name, groups)
		}
	}

	groups := groupServeEntries(serveEntries("C:/x/doc.md"))
	if !groups[0].Structural || len(groups[0].Groups) != 1 || groups[0].Groups[0].Label != "x/" || groups[0].Groups[0].Depth != 1 {
		t.Errorf("C:/x/doc.md: groups = %+v", groups)
	}

	groups = groupServeEntries(serveEntries("C:/x/y/doc.md"))
	if !groups[0].Structural || len(groups[0].Groups) != 1 || groups[0].Groups[0].Label != "x/" || groups[0].Groups[0].Depth != 1 || !groups[0].Groups[0].Structural {
		t.Fatalf("C:/x/y/doc.md: groups = %+v", groups)
	}
	if len(groups[0].Groups[0].Groups) != 1 || groups[0].Groups[0].Groups[0].Label != "y/" || groups[0].Groups[0].Groups[0].Depth != 2 {
		t.Errorf("C:/x/y/doc.md: leaf = %+v", groups[0].Groups[0].Groups)
	}

	groups = groupServeEntries(serveEntries("C:/x/y/z/doc.md"))
	if len(groups) != 1 || groups[0].Label != "./" || !groups[0].Structural {
		t.Fatalf("C:/x/y/z/doc.md: root = %+v", groups)
	}
	chain := groups[0].Groups
	if len(chain) != 1 || chain[0].Label != "x/y/" || chain[0].Depth != 2 || !chain[0].Structural {
		t.Fatalf("C:/x/y/z/doc.md: chain = %+v", chain)
	}
	if len(chain[0].Groups) != 1 || chain[0].Groups[0].Label != "z/" || chain[0].Groups[0].Depth != 3 || chain[0].Groups[0].Structural {
		t.Errorf("C:/x/y/z/doc.md: leaf = %+v", chain[0].Groups)
	}
}

func TestServeGroupLeadingSlashName(t *testing.T) {
	groups := groupServeEntries(serveEntries("/nas/docs/plan.md"))
	if len(groups) != 1 || groups[0].Label != "/" || groups[0].Depth != 0 || !groups[0].Structural {
		t.Fatalf("root = %+v", groups)
	}
	if len(groups[0].Groups) != 1 || groups[0].Groups[0].Label != "nas/" || !groups[0].Groups[0].Structural {
		t.Fatalf("nas = %+v", groups[0].Groups)
	}
	docs := groups[0].Groups[0].Groups
	if len(docs) != 1 || docs[0].Label != "docs/" || docs[0].Structural {
		t.Fatalf("docs = %+v", docs)
	}
	if got := entryNames(docs[0]); !reflect.DeepEqual(got, []string{"/nas/docs/plan.md"}) {
		t.Errorf("docs entries = %v", got)
	}
	if len(docs[0].Groups) != 0 {
		t.Errorf("docs children = %+v", docs[0].Groups)
	}
}

func TestServeGroupDeepNesting(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"path/doc.md", "path/sub/sub1/one.md", "path/sub/sub2/two.md", "path/sub/sub2/leaf/deep.md",
	))
	if len(groups) != 1 || groups[0].Label != "path/" || groups[0].Depth != 1 || groups[0].Structural {
		t.Fatalf("roots = %+v", groups)
	}
	if got := entryNames(groups[0]); !reflect.DeepEqual(got, []string{"path/doc.md"}) {
		t.Errorf("path entries = %v", got)
	}
	sub := groups[0].Groups
	if len(sub) != 1 || sub[0].Label != "sub/" || sub[0].Depth != 2 || !sub[0].Structural || len(sub[0].Entries) != 0 {
		t.Fatalf("structural sub = %+v", sub)
	}
	leaves := sub[0].Groups
	if len(leaves) != 2 {
		t.Fatalf("sub children = %+v", leaves)
	}
	if leaves[0].Label != "sub1/" || leaves[0].Depth != 3 || leaves[0].Structural {
		t.Errorf("sub1 = %+v", leaves[0])
	}
	if got := entryNames(leaves[0]); !reflect.DeepEqual(got, []string{"path/sub/sub1/one.md"}) {
		t.Errorf("sub1 entries = %v", got)
	}
	if leaves[1].Label != "sub2/" || leaves[1].Depth != 3 || leaves[1].Structural {
		t.Errorf("sub2 = %+v", leaves[1])
	}
	if got := entryNames(leaves[1]); !reflect.DeepEqual(got, []string{"path/sub/sub2/two.md"}) {
		t.Errorf("sub2 entries = %v", got)
	}
	if len(leaves[1].Groups) != 1 || leaves[1].Groups[0].Label != "leaf/" || leaves[1].Groups[0].Depth != 4 {
		t.Errorf("leaf = %+v", leaves[1].Groups)
	}

	chain := groupServeEntries(serveEntries("one/two/three/leaf.md"))
	if len(chain) != 1 || chain[0].Label != "one/two/" || chain[0].Depth != 2 || !chain[0].Structural {
		t.Fatalf("chain = %+v", chain)
	}
	leaf := chain[0].Groups
	if len(leaf) != 1 || leaf[0].Label != "three/" || leaf[0].Depth != 3 || leaf[0].Structural {
		t.Fatalf("three = %+v", leaf)
	}
	if got := entryNames(leaf[0]); !reflect.DeepEqual(got, []string{"one/two/three/leaf.md"}) {
		t.Errorf("three entries = %v", got)
	}
}

func TestServeGroupCollapsedFilelessChains(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"path/doc.md", "path/other-path/sub/one.md", "path/b/c/d/two.md",
	))
	if len(groups) != 1 || groups[0].Label != "path/" || groups[0].Structural {
		t.Fatalf("path = %+v", groups)
	}
	children := groups[0].Groups
	if len(children) != 2 {
		t.Fatalf("path children = %+v", children)
	}
	if children[0].Label != "other-path/" || children[0].Depth != 2 || !children[0].Structural {
		t.Errorf("single fileless level = %+v", children[0])
	}
	if len(children[0].Groups) != 1 || children[0].Groups[0].Label != "sub/" || children[0].Groups[0].Depth != 3 {
		t.Errorf("sub = %+v", children[0].Groups)
	}
	if children[1].Label != "b/c/" || children[1].Depth != 3 || !children[1].Structural {
		t.Errorf("two fileless levels = %+v", children[1])
	}
	if len(children[1].Groups) != 1 || children[1].Groups[0].Label != "d/" || children[1].Groups[0].Depth != 4 {
		t.Errorf("d = %+v", children[1].Groups)
	}
	if got := entryNames(children[1].Groups[0]); !reflect.DeepEqual(got, []string{"path/b/c/d/two.md"}) {
		t.Errorf("d entries = %v", got)
	}

	three := groupServeEntries(serveEntries("a/b/c/d/one.md"))
	if len(three) != 1 || three[0].Label != "a/b/c/" || three[0].Depth != 3 || !three[0].Structural {
		t.Fatalf("three-level chain = %+v", three)
	}
	if len(three[0].Groups) != 1 || three[0].Groups[0].Label != "d/" || three[0].Groups[0].Depth != 4 {
		t.Errorf("d = %+v", three[0].Groups)
	}
	if got := entryNames(three[0].Groups[0]); !reflect.DeepEqual(got, []string{"a/b/c/d/one.md"}) {
		t.Errorf("leaf entries = %v", got)
	}
}

func TestServeGroupBranchingPreservesContainment(t *testing.T) {
	groups := groupServeEntries(serveEntries(
		"a/x/one.md", "a/y/two.md", "a/b/c/three.md",
	))
	if len(groups) != 1 || groups[0].Label != "a/" || !groups[0].Structural {
		t.Fatalf("a = %+v", groups)
	}
	if len(groups[0].Groups) != 3 {
		t.Fatalf("a children = %+v", groups[0].Groups)
	}
	x, y, b := groups[0].Groups[0], groups[0].Groups[1], groups[0].Groups[2]
	if x.Label != "x/" || y.Label != "y/" || x.Structural || y.Structural {
		t.Errorf("served siblings = %+v, %+v", x, y)
	}
	if b.Label != "b/" || !b.Structural || len(b.Groups) != 1 || b.Groups[0].Label != "c/" {
		t.Errorf("branch = %+v", b)
	}
	if got := entryNames(b.Groups[0]); !reflect.DeepEqual(got, []string{"a/b/c/three.md"}) {
		t.Errorf("branch leaf entries = %v", got)
	}
}

func TestServeStructuralRender(t *testing.T) {
	names := []string{"path/doc.md", "path/sub/sub1/one.md"}
	h := newServeHandlerFor(names, map[string]string{"path/doc.md": "path/doc.md", "path/sub/sub1/one.md": "path/sub/sub1/one.md"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `<section class="group nested structural"><h2 class="group-title">sub/</h2>`) {
		t.Errorf("structural folder heading missing:\n%s", body)
	}
	if strings.Contains(body, `>path/sub`) {
		t.Errorf("structural heading should show relative segment only:\n%s", body)
	}

	h = newServeHandlerFor(
		[]string{"path/doc.md", "path/b/c/d/one.md"},
		map[string]string{"path/doc.md": "path/doc.md", "path/b/c/d/one.md": "path/b/c/d/one.md"},
	)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body = rec.Body.String()
	if !strings.Contains(body, `<section class="group nested structural"><h2 class="group-title">b/c/</h2>`) {
		t.Errorf("collapsed structural heading missing:\n%s", body)
	}
	if got := strings.Count(body, `class="group-title"`); got != 3 {
		t.Errorf("group headings = %d, want 3\n%s", got, body)
	}
	if got := strings.Count(body, "<a href="); got != 2*len(converter.Formats()) {
		t.Errorf("links = %d, want %d\n%s", got, 2*len(converter.Formats()), body)
	}
	if got := strings.Count(body, "<a href="); got != len(names)*len(converter.Formats()) {
		t.Errorf("links = %d, want %d\n%s", got, len(names)*len(converter.Formats()), body)
	}
}

func TestServeConcurrentRequests(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeServeFile(t, "a.md", "# Alpha Doc")
	writeServeFile(t, "b.md", "# Beta Doc")

	_, byName, _, err := prepareServe(&options{}, []string{"a.md", "b.md"})
	if err != nil {
		t.Fatal(err)
	}
	h := newServeHandler(byName)

	var wg sync.WaitGroup
	for _, req := range []struct{ target, want string }{
		{"/a.md.html", "Alpha Doc"},
		{"/b.md.txt", "Beta Doc"},
	} {
		wg.Add(1)
		go func(target, want string) {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
				if rec.Code != 200 {
					t.Errorf("%s status = %d", target, rec.Code)
					return
				}
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("%s missing %q", target, want)
					return
				}
			}
		}(req.target, req.want)
	}
	wg.Wait()
}
