// Package generator renders analyzed ISO 8583 schemas as typed Go source.
package generator

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"go/token"
	"path"
	"strconv"
	"strings"
	"text/template"

	"github.com/mniak/iso8583gen/schema/model"
	wire "github.com/mniak/iso8583gen/wire/format"
)

// Options controls Go source generation.
type Options struct {
	// Package overrides the last component of go_package or, if absent, the schema package.
	Package string
}

//go:embed source.tmpl
var source string

var fileTemplate = template.Must(template.New("source").Parse(source))

type file struct {
	Package         string
	Types, Messages []decl
	Format, TLV     bool
	names           map[string]bool
	codepage        string
	err             error
}

type decl struct {
	Name, Original, Base, Kind, MTI, Encoding, Bitmap, Codec string
	Fields                                                   []field
}

type field struct {
	Name, Type, Key, Encode, Decode, Spec, When string
	Number                                      int
}

// Generate returns a formatted Go file for an analyzed schema. Message and TLV
// fields use nil for absence; positional members are values. Inline composites
// take their enclosing type's name followed by the exported field name.
func Generate(s *model.Schema, opts Options) ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("generator: missing schema")
	}
	pkg := opts.Package
	if pkg == "" {
		pkg = s.Package
		if s.Options.GoPackage != "" {
			pkg = path.Base(s.Options.GoPackage)
		}
	}
	if !token.IsIdentifier(pkg) || pkg == "_" {
		return nil, fmt.Errorf("generator: invalid Go package %q", pkg)
	}
	g := &file{Package: pkg, names: map[string]bool{"Schema": true}, codepage: s.Options.EBCDICCodepage}
	for _, t := range s.Types {
		g.declare(export(t.Name), t.Type)
	}
	for _, m := range s.Messages {
		name := export(m.Name)
		g.reserve(name)
		g.reserve("MTI" + name)
		d := decl{Name: name, Original: m.Name, Kind: "message", MTI: m.MTI, Encoding: g.encoding(m.MTIEncoding), Bitmap: map[string]string{"binary": "Binary", "hex": "Hex", "ebcdic_hex": "EBCDICHex"}[m.Bitmap]}
		if d.Bitmap == "" {
			g.fail("invalid bitmap %q", m.Bitmap)
		}
		d.Fields = g.fields(d, m.Fields)
		g.Messages = append(g.Messages, d)
	}
	if g.err != nil {
		return nil, g.err
	}
	var buf bytes.Buffer
	if err := fileTemplate.Execute(&buf, g); err != nil {
		return nil, err
	}
	return format.Source(buf.Bytes())
}

func export(s string) string {
	var b strings.Builder
	for _, p := range strings.Split(s, "_") {
		if p != "" {
			b.WriteString(strings.ToUpper(p[:1]))
			b.WriteString(p[1:])
		}
	}
	return b.String()
}

func (g *file) fail(msg string, args ...any) {
	if g.err == nil {
		g.err = fmt.Errorf("generator: "+msg, args...)
	}
}

func (g *file) reserve(name string) {
	if !token.IsIdentifier(name) || !token.IsExported(name) || g.names[name] {
		g.fail("invalid or conflicting Go identifier %q", name)
	}
	g.names[name] = true
}

func scalar(t *model.Type) string {
	if t.Class == wire.ClassBinary {
		return "[]byte"
	}
	return "string"
}

func (g *file) declare(name string, t *model.Type) {
	g.reserve(name)
	d := decl{Name: name, Kind: string(t.Kind)}
	switch {
	case t.Kind == model.Scalar:
		d.Base = scalar(t)
	case t.Kind == model.Custom:
		d.Base = "= any"
	case t.Ref != "":
		d.Base = "= " + export(t.Ref)
		d.Codec = export(t.Ref)
		if !token.IsIdentifier(d.Codec) || !token.IsExported(d.Codec) {
			g.fail("invalid reference %q", t.Ref)
		}
	case t.Kind == model.Union:
		d.Codec = g.expr(t.Selector)
		used := map[string]bool{"Default": true, "GetDefault": true}
		for i, a := range t.Arms {
			variant := export(a.Type.Ref)
			if a.Predicate == nil && len(a.Cases) == 0 {
				variant = "Default"
			} else {
				if variant == "" || used[variant] || used["Get"+variant] {
					variant = "Arm" + strconv.Itoa(i+1)
				}
				if used[variant] || used["Get"+variant] {
					g.fail("conflicting union variant %s.%s", name, variant)
				}
				used[variant], used["Get"+variant] = true, true
			}
			f := g.member(d, variant, a.Type)
			f.Number = i
			f.When = g.conditions(a)
			d.Fields = append(d.Fields, f)
		}
	case t.Kind == model.Struct || t.Kind == model.TLV:
		if t.Kind == model.TLV {
			g.TLV = true
			d.Codec = g.tlvCodec(t)
		}
		d.Fields = g.fields(d, t.Fields)
	default:
		g.fail("invalid type %q", t.Kind)
	}
	g.Types = append(g.Types, d)
}

func (g *file) fields(d decl, fields []model.Field) []field {
	used := map[string]bool{}
	switch d.Kind {
	case "message":
		for _, s := range []string{"MTI", "Spec", "MarshalBinary", "UnmarshalBinary", "MarshalWithOptions", "UnmarshalWithOptions"} {
			used[s] = true
		}
	case "tlv":
		used["Unknown"] = true
	}
	var out []field
	for _, m := range fields {
		n := export(m.Name)
		if !token.IsIdentifier(n) || !token.IsExported(n) || used[n] {
			g.fail("invalid or conflicting Go identifier %s.%s", d.Name, n)
		}
		used[n] = true
		f := g.member(d, n, m.Type)
		f.Number = m.Number
		f.Key = strconv.Quote(m.Name)
		if d.Kind == "message" {
			g.reserve("Field" + d.Name + n)
		}
		out = append(out, f)
	}
	return out
}

func (g *file) member(d decl, n string, t *model.Type) field {
	typ := export(t.Ref)
	if t.Ref != "" && (!token.IsIdentifier(typ) || !token.IsExported(typ)) {
		g.fail("invalid Go reference %q", t.Ref)
	}
	if t.Ref == "" {
		switch t.Kind {
		case model.Scalar:
			typ = scalar(t)
		case model.Custom:
			typ = "any"
		default:
			typ = d.Name + n
			g.declare(typ, t)
		}
	}
	ptr := d.Kind != "struct" && (t.Kind != model.Custom || d.Kind == "union")
	value := "x." + n
	if ptr {
		value = "*" + value
	}
	f := field{Name: n, Type: typ, Spec: g.spec(t, typ)}
	switch t.Kind {
	case model.Scalar:
		base := scalar(t)
		f.Encode = base + "(" + value + ")"
		f.Decode = typ + "(v.(" + base + "))"
	case model.Custom:
		f.Encode = value
		f.Decode = "v"
	default:
		f.Encode = "x." + n + ".generic()"
		f.Decode = "decode" + typ + "(v)"
	}
	if ptr {
		f.Type = "*" + typ
		f.Decode = "new(" + f.Decode + ")"
	}
	return f
}
