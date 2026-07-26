// Command escpos-render interprets an ESC/POS byte stream and renders
// it as canonical JSON, plain text, or PNG.
//
// Usage:
//
//	escpos-render [--format json|text|png] [--profile 80mm|58mm|tm-u220b] [-o out] [input]
//
// Input is a file path or stdin. JSON and text write to stdout unless
// -o is given; PNG requires -o (or an explicit "-o -" to force binary
// on stdout).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nicholasrossi0530/escpos-render/parser"
	"github.com/nicholasrossi0530/escpos-render/profile"
	"github.com/nicholasrossi0530/escpos-render/render/pngrender"
	"github.com/nicholasrossi0530/escpos-render/render/textrender"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "escpos-render:", err)
		os.Exit(1)
	}
}

func run() error {
	format := flag.String("format", "json", "output format: json, text, png")
	profName := flag.String("profile", "80mm", "device profile: "+strings.Join(profile.Names(), ", "))
	out := flag.String("o", "", "output file (default stdout; required for png)")
	flag.Parse()

	prof, ok := profile.ByName(*profName)
	if !ok {
		return fmt.Errorf("unknown profile %q (have: %s)", *profName, strings.Join(profile.Names(), ", "))
	}

	var in io.Reader = os.Stdin
	switch flag.NArg() {
	case 0:
	case 1:
		f, err := os.Open(flag.Arg(0))
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	default:
		return fmt.Errorf("at most one input file, got %d", flag.NArg())
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}

	doc := parser.Parse(data, prof)

	var w io.Writer = os.Stdout
	if *out != "" && *out != "-" {
		f, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}

	switch *format {
	case "json":
		enc, err := doc.MarshalCanonical()
		if err != nil {
			return err
		}
		_, err = w.Write(enc)
		return err
	case "text":
		_, err := io.WriteString(w, textrender.Render(doc, prof))
		return err
	case "png":
		if *out == "" {
			return fmt.Errorf("png output requires -o (use \"-o -\" to force stdout)")
		}
		return pngrender.Encode(w, doc, prof)
	default:
		return fmt.Errorf("unknown format %q (have: json, text, png)", *format)
	}
}
