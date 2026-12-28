package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/schema/token"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("iso8583fmt", flag.ContinueOnError)
	flags.SetOutput(stderr)
	write := flags.Bool("w", false, "write formatted files in place")
	check := flags.Bool("d", false, "print differences and exit 1 if formatting is needed")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: iso8583fmt [-w | -d] [file ...] (default: stdin)")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	paths := flags.Args()
	if len(paths) == 0 {
		paths = []string{"-"}
	}
	if *write && (*check || slices.Contains(paths, "-")) {
		fmt.Fprintln(stderr, "iso8583fmt: -w requires files and cannot be combined with -d")
		return 2
	}
	status := 0
	for _, path := range paths {
		var data []byte
		var err error
		if path == "-" {
			path = "<stdin>"
			data, err = io.ReadAll(stdin)
		} else {
			data, err = os.ReadFile(path)
		}
		if err == nil {
			src := string(data)
			var formatted string
			formatted, err = format(path, src)
			if err == nil {
				switch {
				case *check:
					if src != formatted {
						status = max(status, 1)
						_, err = io.WriteString(stdout, diff(path, src, formatted))
					}
				case *write:
					if src != formatted {
						err = replace(path, formatted)
					}
				default:
					_, err = io.WriteString(stdout, formatted)
				}
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "iso8583fmt:", err)
			status = 2
		}
	}
	return status
}

func format(path, src string) (string, error) {
	file, err := parser.Parse(path, src)
	if err != nil {
		return "", err
	}
	canonical := ast.Format(file)
	if !strings.Contains(src, "//") && !strings.Contains(src, "/*") {
		return canonical, nil
	}
	orig := lexer.New(path, src)
	orig.SetMode(lexer.ScanComments)
	printed := lexer.New(path, canonical)
	var out strings.Builder
	var prev, last int
	mismatch, hasComments := false, false
	for {
		a, b := orig.Next(), printed.Next()
		if a.Kind == token.COMMENT {
			hasComments = true
			for a.Kind == token.COMMENT {
				a = orig.Next()
			}
			gap := src[prev:a.Pos.Offset]
			if a.Kind == token.EOF {
				gap = strings.TrimRight(gap, "\r\n") + "\n"
			}
			out.WriteString(gap)
		} else {
			out.WriteString(canonical[last:b.Pos.Offset])
		}
		if a.Kind != b.Kind || a.Literal != b.Literal {
			mismatch = true
		}
		if a.Kind == token.EOF {
			break
		}
		out.WriteString(canonical[b.Pos.Offset:b.End.Offset])
		prev, last = a.End.Offset, b.End.Offset
	}
	if !hasComments {
		return canonical, nil
	}
	if mismatch {
		return "", fmt.Errorf("%s: cannot safely preserve comments across token changes", path)
	}
	return out.String(), nil
}

func replace(path, formatted string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: refusing to replace a non-regular file", path)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".iso8583fmt-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(formatted); err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func diff(path, src, formatted string) string {
	old, newLines := slices.Collect(strings.Lines(src)), slices.Collect(strings.Lines(formatted))
	start := 1
	for len(old) > 1 && len(newLines) > 1 && old[0] == newLines[0] {
		old, newLines = old[1:], newLines[1:]
		start++
	}
	for len(old) > 1 && len(newLines) > 1 && old[len(old)-1] == newLines[len(newLines)-1] {
		old, newLines = old[:len(old)-1], newLines[:len(newLines)-1]
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s.orig\n+++ %s\n@@ -%d,%d +%d,%d @@\n", path, path, start, len(old), start, len(newLines))
	for _, line := range old {
		out.WriteString("-" + line)
	}
	if !strings.HasSuffix(src, "\n") {
		out.WriteString("\n\\ No newline at end of file\n")
	}
	for _, line := range newLines {
		out.WriteString("+" + line)
	}
	return out.String()
}
