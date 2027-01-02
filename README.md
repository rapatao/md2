# md2

[![CI](https://github.com/rapatao/md2/actions/workflows/ci.yml/badge.svg)](https://github.com/rapatao/md2/actions/workflows/ci.yml)

Convert markdown files to other formats. Pure Go by default, extensible to new output formats.

Currently supported:

- **PDF** (`.pdf`) — syntax-highlighted code blocks
- **HTML** (`.html`) — self-contained; local images embedded as data URIs (and remote images too with `-flatten`); syntax-highlighted code blocks. Diagrams render via inlined mermaid.js (or as pre-drawn inline SVG with `-flatten`, no JS runtime needed), or as inline SVG for D2 (rendered in-process, no browser)
- **Plain text** (`.txt`)
- **EPUB** (`.epub`) — EPUB3 ebook (validates with epubcheck). Shares the HTML renderer, so syntax-highlighted code carries over, and the stylesheet has a `prefers-color-scheme: dark` variant for readers' dark mode. Diagrams (Mermaid, D2, PlantUML) are inlined as SVG in a **light and a dark theme**, toggled by the reader's color scheme, so they stay legible in both (Mermaid needs a browser at convert time, like the PDF diagram path). A navigation TOC is built from the document's headings; `dc:title`/`dc:creator` come from `-title`/`-author`. Local images are packaged into the archive
- **DOCX** (`.docx`) — Word document, hand-built Office Open XML (pure Go, no new dependency). Named heading styles drive Word's Navigation pane / auto-TOC; native list numbering; GFM tables, blockquotes, thematic breaks; bold/italic/inline-code and hyperlinks; local images embedded as sized inline drawings; syntax-highlighted code as a bordered, shaded paragraph (chroma github theme). Diagrams (`-render`) are rasterized to embedded PNGs via a headless browser, falling back to a code block without one. Title/author metadata comes from `-title`/`-author`
- **ODT** (`.odt`) — editable OpenDocument Text for LibreOffice Writer. Headings, lists, tables, code blocks, links and inline formatting use native document elements. Tables inside list items use tab-separated rows. Images use their alt text and diagram fences stay as code.

## Install

**Homebrew** (macOS):

```sh
brew install rapatao/tap/md2
```

**Nix** (flakes):

```sh
nix run github:rapatao/md2 -- input.md     # run without installing
nix profile install github:rapatao/md2     # install into your profile
```

**Arch Linux** (AUR):

```sh
yay -S md2-bin      # or: paru -S md2-bin
```

**Prebuilt binaries**: download the archive for your OS/arch from the
[latest release](https://github.com/rapatao/md2/releases/latest). Each release
is signed (keyless, via [cosign](https://github.com/sigstore/cosign)) — see
[Verifying a release](#verifying-a-release).

**Linux packages** (`.deb` / `.rpm` / `.apk`): download the package matching
your distro and arch from the
[latest release](https://github.com/rapatao/md2/releases/latest), then install
it:

```sh
sudo dpkg -i md2_*_amd64.deb                       # Debian/Ubuntu
sudo rpm -i md2-*.x86_64.rpm                        # Fedora/RHEL/openSUSE
sudo apk add --allow-untrusted md2_*_x86_64.apk    # Alpine
```

(`--allow-untrusted` because the `.apk` is not signed with an apk repo key.)

**Go**:

```sh
go install github.com/rapatao/md2@latest
```

Or build locally:

```sh
go build -o md2 .
```

**Docker** (multi-arch, `linux/amd64` + `linux/arm64`, published to GHCR):

md2 reads input from file paths and writes output next to the input (or to
`-stdout`), so mount your working directory and run from it:

```sh
docker run --rm -v "$PWD:/work" ghcr.io/rapatao/md2 input.md               # writes input.pdf
docker run --rm -v "$PWD:/work" ghcr.io/rapatao/md2 -f html -stdout input.md > out.html
docker run --rm -v "$PWD:/work" ghcr.io/rapatao/md2 -f html -render mermaid -flatten input.md
```

The default image bundles Chromium, so every feature works — including
browser-fallback PDF, mermaid rendering, and `-flatten`. A smaller `:slim`
variant omits the browser and covers HTML, txt, D2, PlantUML, and pure-Go PDF
only; mermaid, `-flatten`, and the browser PDF fallback are unavailable there:

```sh
docker run --rm -v "$PWD:/work" ghcr.io/rapatao/md2:slim -f html input.md
```

Tags: `latest` and `<version>` (full), `slim` and `<version>-slim` (minimal).

## Verifying a release

Each release publishes `checksums.txt` plus a keyless [cosign](https://github.com/sigstore/cosign)
signature (`checksums.txt.sig`) and certificate (`checksums.txt.pem`), proving
the checksums were produced by the `release.yml` workflow in this repo (not a
tampered fork or mirror).

```sh
cosign verify-blob checksums.txt \
  --certificate checksums.txt.pem \
  --signature checksums.txt.sig \
  --certificate-identity-regexp "https://github.com/rapatao/md2/.github/workflows/release.yml@.*" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Then confirm your downloaded archive matches a line in the verified `checksums.txt`:

```sh
sha256sum --ignore-missing -c checksums.txt
```

## Usage

```sh
md2 input.md                  # writes input.pdf (default format)
md2 -f html input.md          # writes input.html
md2 -f txt input.md           # writes input.txt (plain text)
md2 -f epub input.md          # writes input.epub (EPUB3 ebook)
md2 -f docx input.md          # writes input.docx (Word document)
md2 -f odt input.md           # writes input.odt (OpenDocument Text)
md2 -f epub -author "Jane Doe" -title "My Manual" input.md  # set title/author metadata (any format)
md2 -f pdf,html input.md      # writes input.pdf and input.html
md2 -f html -render mermaid -flatten input.md  # self-contained html, diagrams pre-drawn as svg
md2 -f html -render plantuml input.md          # render plantuml diagrams via a PlantUML server
md2 -f html -css extra.css input.md  # append custom CSS after the built-in stylesheet
md2 -o report.pdf input.md    # explicit output (format from extension)
md2 -f html -stdout input.md  # write html to stdout (no file), e.g. to pipe
md2 -f pdf -o book.pdf intro.md chapter1.md chapter2.md  # merge files, in order, into one document
md2 -f pdf -o manual.pdf docs/  # merge every docs/*.md, sorted, into one document
md2 -f html -per-file docs/     # convert each docs/*.md to its own .html
md2 -f pdf -o book.pdf -recursive docs/  # merge docs/ and its sub-folders
curl -s https://example.com/readme.md | md2 -f html -o out.html -  # read markdown from stdin
md2 -serve input.md            # serve input.md over HTTP
md2 -serve -f html input.md    # open the html view directly on launch
md2 -serve docs/               # serve every docs/*.md
md2 -serve -recursive docs/    # serve docs/ and its sub-folders
md2 -serve intro.md docs/      # serve files and directories mixed
```

Pass `-` as the input to read markdown from stdin (the symmetric complement to
`-stdout`). Because `flag` stops parsing at the first non-flag argument, put
`-o`/`-f` **before** the `-`. Stdin has no source directory, so an explicit
`-o` (or `-stdout`) is required, and relative image references resolve against
the working directory.

Flags:

- `-o` output file. Default: the input's name with the format extension. Cannot be combined with multiple formats. **Required when merging multiple inputs** (several files, or a directory) into one document.
- `-f` output format(s), comma-separated. Default: inferred from `-o` extension, else `pdf`. Duplicates are ignored.
- `-render` diagram renderer(s) to enable, comma-separated (`mermaid`, `d2`, `plantuml`), or `all`. Default: none — diagrams render as plain code unless enabled.
- `-flatten` (HTML only) draw diagrams once in a headless browser and keep the rendered inline SVG instead of inlining mermaid.js, **and** fetch remote `http(s)` images and embed them as data URIs, for a fully self-contained file with no JS runtime or external assets needed to view it (e.g. importing into Google Docs). Requires a browser for diagrams, and — new in this flag — **network access at convert time for any document that references remote images** (so a doc with remote images no longer converts in an airgapped/offline environment under `-flatten`). A remote image that can't be fetched is left as a live reference with a warning, not a hard failure.
- `-user-agent` `User-Agent` header sent when `-flatten` fetches remote images to embed. Default: a browser-like string, since some hosts reject the default Go client UA. Override for hosts with specific requirements.
- `-keep-diagram-source` keep the original diagram source in the output in addition to the rendered diagram: the rendered diagram is emitted first, immediately followed by the source as a code block. Default: off — a diagram replaces its source.
- `-plantuml-server` base URL of the PlantUML server used to render `plantuml` diagrams to SVG at build time. Default: the public `https://www.plantuml.com/plantuml`. PlantUML has no pure-Go renderer, so md2 encodes the diagram source and fetches the rendered SVG from this server (inlining it, so the output stays self-contained). This means the diagram source is sent to the server over the network — point it at a self-hosted server for offline or private use.
- `-css` (HTML output and the browser-rendered PDF fallback only — **not** the pure-Go PDF path) path to a CSS file whose contents are appended after the built-in stylesheet, so it can override or extend the defaults via normal CSS cascade rules. Local `@import`s inside it are resolved and inlined recursively (relative to the importing file's directory), so the output stays self-contained; remote `@import url(https://...)`s are left as-is for the browser to fetch. Since the pure-Go PDF renderer has no CSS support, passing `-css` with `-f pdf` forces the headless-browser engine, requiring a browser.
- `-per-file` with multiple inputs (several files, or a directory) convert each to its own output next to its source instead of merging into one document. Cannot be combined with `-o`/`-stdout` (which name a single destination).
- `-recursive` when the input is a directory, also pick up `.md` files in sub-directories, ordered folder by folder (a folder's own files first, then its sub-folders). Default: top-level `*.md` only.
- `-serve` serve the input documents over HTTP on a loopback port instead of writing files (cannot be combined with -o/-stdout/-per-file; -f takes a single format). See [Serve](#serve).
- `-author` sets the author metadata in EPUB, DOCX, ODT, HTML and PDF.
- `-title` sets the title in EPUB, DOCX, ODT, HTML and PDF. It defaults to the first heading.
- `-stdout` write the converted result to standard output instead of a file, for piping into other tools. Single format only. With `-o` it also writes the file.
- `-allow-download` authorize downloading Chromium for the browser renderer without prompting (useful in CI).
- `-version` print the version and exit.

## PDF engine

PDF uses a two-stage strategy:

1. **Pure Go** (`goldmark-pdf`) — fast, no external runtime. Handles most
   documents, but has no HTML/CSS layer, so `-css` has no effect on it.
2. **Headless browser fallback** — if the pure-Go renderer fails (e.g. complex
   tables, or glyphs like emoji it cannot lay out), or if `-css` is passed
   (custom CSS can only be applied to a rendered HTML document), md2 prints a
   styled HTML version to PDF with Chrome/Chromium for full fidelity.

The fallback prefers a browser already installed on the system. If none is
found it asks before downloading Chromium (~120MB, Chrome for Testing's `chrome-headless-shell`, cached for later runs):

```
No Chrome/Chromium found. Download Chromium (~120MB) to render the PDF? [y/N]:
```

On a non-interactive terminal it declines unless `-allow-download` is passed.
Simple documents never launch a browser.

## Syntax highlighting

Fenced code blocks with a language tag (e.g. ` ```go `, ` ```js `) are
syntax-highlighted automatically — no flag needed — using
[chroma](https://github.com/alecthomas/chroma) with the light `github` theme.
Highlighting is applied to **HTML** (colors inlined as a self-contained
stylesheet) and to **PDF** (both the pure-Go and browser-rendered engines).
Blocks with no language, or a language chroma does not recognize, are left as
plain code.

Because the HTML colors are emitted as CSS classes, `-css` can recolor tokens
via the cascade — e.g. `.chroma .k { color: #b00 }` restyles keywords.

## Diagrams

Diagram rendering is **off by default** and enabled per run with `-render`.
Without it, a diagram code block is rendered as plain code.

````markdown
```mermaid
graph TD; A-->B;
```

```d2
x -> y
```

```plantuml
Alice -> Bob: hello
```
````

```sh
md2 -f html -render mermaid input.md            # enable mermaid (interactive)
md2 -f html -render mermaid -flatten input.md   # diagrams pre-drawn as static svg
md2 -f html -render d2      input.md            # enable D2 (inline SVG)
md2 -f html -render plantuml input.md           # enable PlantUML (server-rendered SVG)
md2 -f pdf  -render all     input.md            # enable every supported renderer
md2 -f html -render mermaid -keep-diagram-source input.md  # rendered diagram + its source
```

Three renderers are supported, with different rendering models:

- **`mermaid`** renders *client-side*. In **HTML**, the
  [mermaid](https://mermaid.js.org) library is inlined into the output (no
  network access needed to view it) and the block renders to SVG in the browser
  — interactive, but needing a JS runtime to display. With `-flatten`, md2
  draws the document once in a headless browser and keeps each diagram as the
  rendered inline SVG (the same mechanism the PDF path uses), dropping the
  library: a static file that displays with no JavaScript, at any zoom. Note
  that a Google Docs import (upload the `.html` to Drive, then "Open with >
  Google Docs") does not render inline SVG — use `-f docx`, which embeds
  diagrams as PNGs, for that route. `-flatten` also fetches
  any remote `http(s)` images and embeds them as data URIs (needing network
  access at convert time), so the output has no external asset dependencies at
  all. In **PDF**, a mermaid
  block forces the headless-browser engine (the pure-Go renderer cannot run
  JavaScript), so the diagram is captured as vector graphics. Inlining the
  library adds ~3 MB to each HTML file that contains a mermaid diagram;
  `-flatten` avoids that.
- **`d2`** ([D2](https://d2lang.com)) renders *at conversion time*, in-process
  via the pure-Go D2 library — no JS runtime, no external binary. In **HTML** the
  resulting SVG is embedded inline, so the output is self-contained and needs no
  browser (no `-flatten`). In **PDF**, since the pure-Go PDF renderer cannot
  rasterize SVG, a d2 block routes through the headless-browser engine like
  mermaid. A d2 block whose source fails to compile is left as a plain code block
  (with a warning on stderr) rather than failing the conversion.
- **`plantuml`** ([PlantUML](https://plantuml.com)) renders *at conversion time*
  by sending the encoded diagram source to a PlantUML server (public by default,
  or a self-hosted one via `-plantuml-server`) and inlining the returned SVG, so
  the output stays self-contained. PlantUML has no pure-Go renderer, so this is
  the one renderer that reaches over the network — point `-plantuml-server` at a
  private instance for offline or confidential diagrams. In **HTML** the SVG is
  embedded inline (no browser); in **PDF** the block routes through the
  headless-browser engine, as with mermaid and d2, since the pure-Go PDF renderer
  cannot rasterize SVG.

By default a rendered diagram replaces its source. Pass `-keep-diagram-source`
to keep both: the rendered diagram is emitted first, immediately followed by the
original source as a code block.

In **plain text** output, diagrams are not rendered — the source is kept as code.
Files without a diagram are unaffected by any of the above.

The `-render` flag accepts any combination of the supported renderers, or `all`
to enable every one, and is designed to take additional renderers in the future.

### Output naming

When `-o` is omitted, each output keeps the input's path and base name, swapping the
extension for the format — `docs/report.md` with `-f pdf,html` produces
`docs/report.pdf` and `docs/report.html`.

### Multiple inputs

Pass more than one markdown file to merge them, in the order given, into a
single output document. Merging has no obvious output name, so `-o` (or
`-stdout`) is **required**:

```sh
md2 -f pdf -o book.pdf intro.md chapter1.md chapter2.md
```

Flags must come before the input files — Go's `flag` package stops parsing at
the first non-flag argument, so `-o`/`-f` cannot follow the file list. Files
are concatenated with a blank line between them (so the last line of one file
never merges into the first line of the next); heading levels are used as-is,
with no automatic page or section break inserted. Each file's relative image
references resolve against its own directory.

Pass `-per-file` instead to convert each input to its own output next to its
source, rather than merging:

```sh
md2 -f html -per-file intro.md chapter1.md   # writes intro.html and chapter1.html
```

### Directory input

Give a directory as the input to pick up the `.md` files inside it. The same
merge-vs-split rules apply: `-o` merges every file into one document,
`-per-file` converts each to its own output:

```sh
md2 -f pdf -o manual.pdf docs/   # merge all docs/*.md, sorted, into one PDF
md2 -f html -per-file docs/      # one .html per .md, next to each source
```

Files are picked up top-level only by default; add `-recursive` to descend into
sub-directories. They are ordered **folder by folder** — a folder's own files
first (sorted by name), then each sub-folder in turn, recursively — so naming
files `01-intro.md`, `02-setup.md` gives a predictable merge order. A directory
with no `.md` files is an error. The input must be *either* a single directory
*or* a list of files, not a mix.

### Serve

Pass `-serve` to serve the input documents over HTTP instead of writing files.
The server binds to the loopback address (`127.0.0.1`) on an OS-assigned port,
prints the URL on startup, and runs until interrupted (Ctrl-C).

The root page is a pick list grouped under directory headings, with one row
per input file and one link per registered format. Each link points at `/<name>.<format>`, where `<name>` is the
input path cleaned with any leading `/` removed: sub-directories are preserved
and the file extension is kept. A route converts its document on demand,
reading the source at request time, so refreshing the page picks up edits to
the markdown.

Unlike file output, serve mode accepts files and directories mixed in the same
command. Directories are expanded top-level only, or across the whole tree with
`-recursive`, and inputs that clean to the same name are served once. With
exactly one input and one `-f` format, md2 opens that format's route directly on
launch instead of the pick page.

Serve mode rejects combinations it cannot support: `-o`, `-stdout`,
`-per-file`, reading markdown from stdin (`-`), a comma-separated `-f` list,
and `-f` with more than one input.

## Supported formats

| Format | Extension | Engine |
|--------|-----------|--------|
| `pdf`  | `.pdf`    | goldmark-pdf (pure Go), browser fallback (chromedp) |
| `html` | `.html`   | goldmark (GFM), styled standalone document; local images embedded as data URIs; diagrams as mermaid.js (or, with `-flatten`, pre-drawn inline SVG via chromedp) or in-process D2 inline SVG |
| `txt`  | `.txt`    | goldmark AST walker, markup stripped, structure kept |
| `epub` | `.epub`   | stdlib `archive/zip` EPUB3 container (pure Go); chapter shares the HTML pipeline; per-heading nested TOC; local images packaged; light/dark diagram variants |
| `docx` | `.docx`   | stdlib `archive/zip` OOXML package (pure Go); goldmark AST → WordprocessingML; named heading styles (Navigation pane), native list numbering, tables, syntax-highlighted code in a bordered box (chroma `github` colors as run colors), local images embedded; enabled diagrams (`-render`) rasterized to embedded PNGs via headless browser |
| `odt`  | `.odt`    | goldmark AST → OpenDocument Text 1.2, packaged with `archive/zip` (pure Go) |

## Adding a format

Each format lives in its own package under `internal/converter/`. Create a new
one that implements `converter.Converter` and registers itself in an `init`:

```go
// internal/converter/rtf/rtf.go
package rtf

import "github.com/rapatao/md2/internal/converter"

type Converter struct{}

func (Converter) Convert(src []byte, w io.Writer) error { /* ... */ }

func init() { converter.Register("rtf", Converter{}) }
```

Then blank-import the package in `internal/cli/cli.go` so its `init` runs:

```go
_ "github.com/rapatao/md2/internal/converter/rtf"
```

The CLI picks it up automatically — no other changes. It then works standalone
(`-f rtf`) and in any comma list (`-f pdf,rtf`). See `internal/converter/docx`
for a worked example that hand-builds an OOXML zip with the standard library.

## Layout

```
main.go                       thin entry point: resolve version, call cli.Run
internal/cli/
  cli.go                      arg parsing, format/render resolution, I/O orchestration
  flags.go                    flag set definition
  serve.go                    HTTP serve mode: pick page, on-demand conversion, loopback listener
internal/converter/
  converter.go                Converter interface + format registry
  pdf/pdf.go                  markdown -> PDF: pure-Go first, browser fallback
  html/html.go                markdown -> styled HTML document (+ Render helper)
  html/d2.go                  D2 diagrams -> inline SVG (in-process, pure Go)
  html/plantuml.go            PlantUML diagrams -> inline SVG (via PlantUML server)
  html/assets/                bundled mermaid.min.js inlined into HTML output
  text/text.go                markdown -> plain text (AST walker)
  epub/epub.go                markdown -> EPUB3 ebook (stdlib archive/zip)
  docx/docx.go                markdown -> Word .docx (OOXML, stdlib archive/zip)
  odt/odt.go                  markdown -> OpenDocument Text (.odt)
  chrome/chrome.go            HTML -> PDF / diagram capture via headless browser (chromedp)
  chrome/browser.go           find an installed browser, or download chrome-headless-shell (with consent)
internal/css/                 -css load, @import inlining, append to stylesheet
internal/merge/               concatenate multiple input files into one document
internal/urlref/              classify image/link references as local paths vs URLs
internal/consent/             interactive prompt gating the Chromium download
```

Each package has a matching `*_test.go` alongside it.

## Test

```sh
go test ./...
```

## License

[MIT](LICENSE) © rapatao
