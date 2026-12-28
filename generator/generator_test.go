package generator_test

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mniak/iso8583gen/generator"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "refresh generated source golden file")

func schema(t *testing.T, src string) *model.Schema {
	t.Helper()
	f, err := parser.Parse("bank.iso", src)
	require.NoError(t, err)
	s, err := model.Analyze(f)
	require.NoError(t, err)
	return s
}

func TestGolden(t *testing.T) {
	s := schema(t, `package bank; option go_package="example.org/network/cards";
 type Pan = llvar(19) numeric ascii { sensitive; };
 message Authorization { mti="0100"; 2: pan Pan; 3: proc fixed(6) numeric; }`)
	got, err := generator.Generate(s, generator.Options{})
	require.NoError(t, err)
	const path = "testdata/cards.go.golden"
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(want), string(got))
	again, err := generator.Generate(s, generator.Options{})
	require.NoError(t, err)
	require.Equal(t, got, again)
}

func TestIdentifiers(t *testing.T) {
	for _, src := range []string{
		`type Schema=bytes(1);`, `type foo=bytes(1); type Foo=bytes(1);`,
		`message A { 2: spec bytes(1); }`, `message A { 2: marshal_binary bytes(1); }`,
		`message A { 2: foo_bar bytes(1); 3: fooBar bytes(2); }`,
		`type FieldAPan=bytes(1); message A { 2: pan bytes(2); }`,
		`type Tags=tlv { 0x05: unknown bytes(1); }`,
		`type AData=bytes(1); message A { 2: data struct { 1: id bytes(1); }; }`,
	} {
		_, err := generator.Generate(schema(t, "package bank; "+src), generator.Options{})
		require.ErrorContains(t, err, "conflicting", src)
	}
	s := schema(t, `package bank; type A=bytes(1);`)
	for _, pkg := range []string{"_", "func", "x\nfunc init(){}\n//"} {
		_, err := generator.Generate(s, generator.Options{Package: pkg})
		require.Error(t, err)
	}
	s.Types[0].Name = "A string; func init(){}; type B"
	_, err := generator.Generate(s, generator.Options{})
	require.Error(t, err)
}

func TestGeneratedPackage(t *testing.T) {
	src, err := os.ReadFile("testdata/full.iso")
	require.NoError(t, err)
	got, err := generator.Generate(schema(t, string(src)), generator.Options{Package: "cards"})
	require.NoError(t, err)
	dir := t.TempDir()
	file := filepath.Join(dir, "bank.iso.go")
	test := filepath.Join(dir, "bank_test.go")
	require.NoError(t, os.WriteFile(file, got, 0600))
	checks, err := os.ReadFile("testdata/roundtrip_test.go")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(test, checks, 0600))
	out, err := exec.CommandContext(t.Context(), "go", "test", file, test).CombinedOutput()
	require.NoError(t, err, "%s", out)
}
