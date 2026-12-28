package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const echo = `package echo;
message Echo {
 mti = "0800";
 bitmap = hex;
 11: stan fixed(6) numeric ascii;
}`

func invoke(t *testing.T, want int, args ...string) {
	t.Helper()
	var stderr bytes.Buffer
	got := run(args, &stderr)
	require.Equal(t, want, got, stderr.String())
	if want != 0 {
		require.NotEmpty(t, stderr.String())
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func TestGenerateAndRegenerate(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("echo.iso8583", []byte(echo), 0600))
	args := []string{"-schema", "echo.iso8583", "-o", "custom.iso.go"}
	invoke(t, 0, args...)
	original := contents(t, "custom.iso.go")
	require.True(t, strings.HasPrefix(original, header))
	require.Contains(t, original, "package echo")
	require.NoError(t, os.Link("custom.iso.go", "old.go"))
	invoke(t, 0, append(args, "-package", "custom")...)
	require.Contains(t, contents(t, "custom.iso.go"), "package custom")
	require.Equal(t, original, contents(t, "old.go"))
}

func TestPositionalInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"one.iso8583", "two.iso8583"} {
		require.NoError(t, os.WriteFile(name, []byte(echo), 0600))
	}
	invoke(t, 2)
	invoke(t, 2, "-schema", "one.iso8583", "two.iso8583")
	invoke(t, 2, "-o", "both.iso.go", "one.iso8583", "two.iso8583")
	invoke(t, 0, "one.iso8583", "two.iso8583")
	require.Equal(t, contents(t, "one.iso.go"), contents(t, "two.iso.go"))
}

func TestRefuseUnsafeOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("echo.iso8583", []byte(echo), 0600))
	for path, text := range map[string]string{
		"other.go":      header + "package other\n",
		"manual.iso.go": "package manual\n",
		"almost.iso.go": strings.TrimSpace(header) + " extra\n",
		"empty.iso.go":  "",
	} {
		require.NoError(t, os.WriteFile(path, []byte(text), 0600))
		invoke(t, 1, "-o", path, "echo.iso8583")
		require.Equal(t, text, contents(t, path))
	}
	require.NoError(t, os.Symlink("other.go", "link.iso.go"))
	invoke(t, 1, "-o", "link.iso.go", "echo.iso8583")
	target, err := os.Readlink("link.iso.go")
	require.NoError(t, err)
	require.Equal(t, "other.go", target)
	require.Equal(t, header+"package other\n", contents(t, target))
}

func TestInvalidSchemaPreservesOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("echo.iso.go", []byte(header+"package old\n"), 0600))
	for _, src := range []string{"package ;", strings.Replace(echo, "0800", "invalid", 1)} {
		require.NoError(t, os.WriteFile("echo.iso8583", []byte(src), 0600))
		invoke(t, 1, "echo.iso8583")
		require.Equal(t, header+"package old\n", contents(t, "echo.iso.go"))
	}
}
