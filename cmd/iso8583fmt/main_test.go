package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func invoke(input string, args ...string) (int, string, string) {
	var out, diag strings.Builder
	status := run(args, strings.NewReader(input), &out, &diag)
	return status, out.String(), diag.String()
}

func TestStdin(t *testing.T) {
	status, out, diag := invoke(`package   pay;message Request{bitmap=binary;mti="0100";}`)
	require.Zero(t, status, diag)
	require.Equal(t, "package pay;\n\nmessage Request {\n  mti    = \"0100\";\n  bitmap = binary;\n}\n", out)
	status, out, diag = invoke(out, "-d", "-")
	require.Zero(t, status, diag)
	require.Empty(t, out)
}

func TestCheckAndWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pay.iso8583")
	const input = "// header\npackage   pay; /* keep */ // end"
	require.NoError(t, os.WriteFile(path, []byte(input), 0600))
	require.NoError(t, os.Chmod(path, 0640))
	status, out, diag := invoke("", "-d", path)
	require.Equal(t, 1, status, diag)
	require.Contains(t, out, "--- "+path+".orig\n+++ "+path+"\n@@ -2,1 +2,1 @@\n-package   pay;")
	require.Contains(t, out, "+package pay; /* keep */ // end\n")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, input, string(data))
	status, out, diag = invoke("", "-w", path)
	require.Zero(t, status, diag)
	require.Empty(t, out)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0640), info.Mode().Perm())
	data, err = os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "// header\npackage pay; /* keep */ // end\n", string(data))
	status, out, diag = invoke("", "-d", path)
	require.Zero(t, status, diag)
	require.Empty(t, out)
}

func TestRefuseUnsafeWrites(t *testing.T) {
	dir := t.TempDir()
	bad, ambiguous := filepath.Join(dir, "bad"), filepath.Join(dir, "ambiguous")
	inputs := map[string]string{bad: "package ;", ambiguous: "package pay; type Foo = Bar // keep"}
	for path, src := range inputs {
		require.NoError(t, os.WriteFile(path, []byte(src), 0600))
	}
	status, out, diag := invoke("", "-w", bad, ambiguous)
	require.Equal(t, 2, status)
	require.Empty(t, out)
	require.Contains(t, diag, bad+":1:")
	require.Contains(t, diag, ambiguous+": cannot safely preserve comments")
	for path, src := range inputs {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, src, string(data))
	}
}

func TestInvalidFlags(t *testing.T) {
	for _, args := range [][]string{{"-w"}, {"-w", "-"}, {"-w", "-d", "file"}, {"-unknown"}} {
		status, out, diag := invoke("package pay;", args...)
		require.Equal(t, 2, status)
		require.Empty(t, out)
		require.NotEmpty(t, diag)
	}
}
