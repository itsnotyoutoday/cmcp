// Command svg2sprite converts an SVG drawing into a CMCP sprite (spec 7.10).
//
//	svg2sprite [flags] drawing.svg > sprite.json
//
// Exit codes: 0 ok; 1 usage or I/O error; 2 the SVG is invalid, unsupported or
// has bad CMCP markers; 3 a limit is exceeded; 4 --check found a problem;
// 5 --strict and there were warnings.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/svgconv"
)

const (
	exitOK       = 0
	exitUsage    = 1
	exitInvalid  = 2
	exitLimit    = 3
	exitCheck    = 4
	exitStrict   = 5
	defaultUsage = `usage: svg2sprite [flags] drawing.svg

Converts an SVG drawing (the subset of CMCP spec 7.10) to sprite JSON.
Output goes to stdout unless -o is given; warnings and the --check report go to stderr.

Exit codes: 0 ok | 1 usage/I-O | 2 invalid or unsupported SVG, bad markers |
            3 limit exceeded | 4 --check failed | 5 --strict and warnings
`
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("svg2sprite", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, defaultUsage)
		fmt.Fprintln(stderr, "\nflags:")
		fs.PrintDefaults()
	}
	var (
		outFile     = fs.String("o", "", "write the sprite JSON to this file instead of stdout")
		id          = fs.String("id", "", "sprite id (default: root data-id, root id, the file name, else \"sprite\")")
		kind        = fs.String("kind", "", "ship|station|planet|icon|backdrop (default: root data-kind, else ship)")
		view        = fs.String("view", "", "convert only this data-view into a single-view sprite")
		views       = fs.String("views", "", "comma-separated views to keep in a multi-view sprite (default: all, document order)")
		defView     = fs.String("default-view", "", "the sprite's default view (default: root data-default-view, else the first)")
		listViews   = fs.Bool("list-views", false, "print the views the file defines and exit")
		sizeM       = fs.Float64("size-m", 0, "size_m: real width of the viewBox in metres (default: root data-size-m)")
		check       = fs.Bool("check", false, "render the result with the rasteriser and report metrics and pixel/size problems")
		tokens      = fs.String("tokens", "", "JSON file {\"color.panel\":\"#0e1218\",...} of design tokens for --check/--png (default: the reference theme)")
		pngDir      = fs.String("png", "", "write PNG renders of every view to this directory")
		scale       = fs.Float64("scale", 4, "pixels per viewBox unit for --png")
		bg          = fs.String("bg", "#0e1218", "background colour behind --png renders")
		strict      = fs.Bool("strict", false, "treat warnings as failure (exit 5)")
		quiet       = fs.Bool("q", false, "do not print warnings")
		verbose     = fs.Bool("v", false, "also print informational notes")
		compact     = fs.Bool("compact", false, "write compact one-line JSON")
		maxInput    = fs.Int("max-input", 0, "maximum SVG size in bytes (default 8 MiB)")
		maxElements = fs.Int("max-elements", 0, "maximum XML elements (default 200000)")
	)
	// allow flags after the file name
	var files []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return exitOK
			}
			return exitUsage
		}
		if fs.NArg() == 0 {
			break
		}
		files = append(files, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(files) != 1 {
		fmt.Fprintln(stderr, "svg2sprite: exactly one input SVG file is required (use - for stdin)")
		fs.Usage()
		return exitUsage
	}
	in := files[0]
	lim := svgconv.DefaultLimits()
	if *maxInput > 0 {
		lim.MaxInputBytes = *maxInput
	}
	if *maxElements > 0 {
		lim.MaxElements = *maxElements
	}
	var data []byte
	var err error
	if in == "-" {
		data, err = io.ReadAll(io.LimitReader(os.Stdin, int64(lim.MaxInputBytes)+1))
	} else {
		var f *os.File
		if f, err = os.Open(in); err == nil {
			data, err = io.ReadAll(io.LimitReader(f, int64(lim.MaxInputBytes)+1))
			f.Close()
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "svg2sprite: %v\n", err)
		return exitUsage
	}
	name := in
	if in == "-" {
		name = "<stdin>"
	}
	stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	opts := svgconv.Options{FallbackID: strings.Map(func(r rune) rune {
		if r == ' ' {
			return '-'
		}
		return r
	}, stem), ID: *id, Kind: *kind, View: *view, DefaultView: *defView, SizeM: *sizeM, Limits: &lim}
	if *views != "" {
		for _, v := range strings.Split(*views, ",") {
			opts.Views = append(opts.Views, strings.TrimSpace(v))
		}
	}
	if *listViews {
		opts.View, opts.Views = "", nil
	}
	res, err := svgconv.Convert(data, opts)
	if err != nil {
		var ce *svgconv.Error
		if errors.As(err, &ce) {
			fmt.Fprintf(stderr, "%s: error: %s\n", locate(name, ce), ce.Msg)
			if ce.Kind == svgconv.KindLimit {
				return exitLimit
			}
			return exitInvalid
		}
		fmt.Fprintf(stderr, "%s: error: %v\n", name, err)
		return exitInvalid
	}
	if !*quiet {
		for _, w := range res.Warnings {
			fmt.Fprintf(stderr, "%s: warning: %s\n", locateW(name, w), w.Msg)
		}
	}
	if *verbose {
		for _, n := range res.Notes {
			fmt.Fprintf(stderr, "%s: note: %s\n", name, n)
		}
	}
	if *listViews {
		if len(res.Views) == 0 {
			fmt.Fprintln(stdout, "(no data-view groups: single-view sprite)")
		}
		for _, v := range res.Views {
			fmt.Fprintln(stdout, v)
		}
		return exitOK
	}
	js := res.JSON
	if *compact {
		js = append(svgconv.MarshalCompact(res.Sprite), '\n')
	}
	if *outFile != "" {
		if err := os.WriteFile(*outFile, js, 0o644); err != nil {
			fmt.Fprintf(stderr, "svg2sprite: %v\n", err)
			return exitUsage
		}
	} else {
		if _, err := stdout.Write(js); err != nil {
			fmt.Fprintf(stderr, "svg2sprite: %v\n", err)
			return exitUsage
		}
	}
	code := exitOK
	if *check || *pngDir != "" {
		tk, err := loadTokens(*tokens)
		if err != nil {
			fmt.Fprintf(stderr, "svg2sprite: %v\n", err)
			return exitUsage
		}
		if *check {
			if !runCheck(res, tk, stderr) {
				code = exitCheck
			}
		}
		if *pngDir != "" {
			base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
			if err := writePNGs(res, tk, *pngDir, base, *scale, *bg, stderr); err != nil {
				fmt.Fprintf(stderr, "svg2sprite: png: %v\n", err)
				return exitCheck
			}
		}
	}
	if code == exitOK && *strict && len(res.Warnings) > 0 {
		fmt.Fprintf(stderr, "svg2sprite: %d warning(s) and --strict given\n", len(res.Warnings))
		return exitStrict
	}
	return code
}

func locate(name string, e *svgconv.Error) string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d", name, e.Line)
	}
	return name
}

func locateW(name string, w svgconv.Warning) string {
	if w.Line > 0 {
		return fmt.Sprintf("%s:%d", name, w.Line)
	}
	return name
}
