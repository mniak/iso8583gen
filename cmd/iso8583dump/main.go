package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/schema/compile"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("iso8583dump", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("schema", "", "schema file path")
	name := flags.String("message", "", "message name")
	input := flags.String("hex", "", "hexadecimal message (default: stdin)")
	show := flags.Bool("unsafe-show-sensitive", false, "display sensitive field values")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *path == "" || *name == "" || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "hex" {
			stdin = strings.NewReader(*input)
		}
	})
	if err := dump(*path, *name, stdin, stdout, *show); err != nil {
		fmt.Fprintln(stderr, "iso8583dump:", err)
		return 1
	}
	return 0
}

func loadSpec(path, name string) (*iso8583.Spec, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseBytes(path, src)
	if err != nil {
		return nil, err
	}
	schema, err := model.Analyze(file)
	if err != nil {
		return nil, err
	}
	specs, err := compile.Specs(schema)
	if err != nil {
		return nil, err
	}
	spec := specs[name]
	if spec == nil {
		return nil, fmt.Errorf("unknown message %q", name)
	}
	return spec, nil
}

func dump(path, name string, input io.Reader, output io.Writer, show bool) error {
	spec, err := loadSpec(path, name)
	if err != nil {
		return err
	}
	text, err := io.ReadAll(input)
	if err != nil {
		return errors.New("cannot read hexadecimal message")
	}
	data, err := hex.DecodeString(strings.Join(strings.Fields(string(text)), ""))
	if err != nil || len(data) == 0 {
		return errors.New("expected a non-empty hexadecimal message")
	}
	msg := iso8583.NewGenericMessage(spec)
	if err := msg.UnmarshalBinary(data); err != nil {
		var field *iso8583.FieldError
		if errors.As(err, &field) {
			return fmt.Errorf("cannot decode field %d at byte %d", field.Number, field.Offset)
		}
		return errors.New("cannot decode message: check MTI, bitmap and message length")
	}
	fields := msg.Fields
	if !show {
		fields = iso8583.Redact(iso8583.Event{Spec: spec, Fields: fields}).Fields
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Message: %s\nMTI: %s\n", name, msg.MTI)
	for _, n := range slices.Sorted(maps.Keys(fields)) {
		value, err := json.Marshal(fields[n])
		if err != nil {
			return fmt.Errorf("cannot display field %d", n)
		}
		fmt.Fprintf(&out, "%d %s: %s\n", n, spec.Fields[n].Name, value)
	}
	_, err = io.WriteString(output, out.String())
	return err
}
