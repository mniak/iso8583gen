package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const schemaText = `package pay;
type Pan = fixed(8) numeric ascii { sensitive; };
message Request {
  mti = "0100";
  mti_encoding = ascii;
  bitmap = binary;
  2: pan Pan;
  3: details struct {
    1: code fixed(2) alpha ascii;
    2: secret fixed(6) numeric ascii { sensitive; };
  };
}`

const wire = "0100\x60\x00\x00\x00\x00\x00\x00\x0043218765OK938271"

func schemaFile(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pay.iso8583")
	require.NoError(t, os.WriteFile(path, []byte(src), 0600))
	return path
}

func invoke(input string, args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	status := run(args, strings.NewReader(input), &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

func TestDump(t *testing.T) {
	path := schemaFile(t, schemaText)
	raw := hex.EncodeToString([]byte(wire))
	status, out, diag := invoke(raw[:8]+" \n\t"+raw[8:]+"\n", "-schema", path, "-message", "Request")
	require.Zero(t, status, diag)
	require.Empty(t, diag)
	require.Equal(t, `Message: Request
MTI: 0100
2 pan: "***"
3 details: {"code":"OK","secret":"***"}
`, out)
	status, out, diag = invoke("ignored", "-schema", path, "-message", "Request", "-hex", raw, "-unsafe-show-sensitive")
	require.Zero(t, status, diag)
	require.Empty(t, diag)
	require.Contains(t, out, `2 pan: "43218765"`)
	require.Contains(t, out, `"secret":"938271"`)
}

func TestMalformedInputDoesNotLeak(t *testing.T) {
	path := schemaFile(t, schemaText)
	raw := hex.EncodeToString([]byte(wire))
	for _, tc := range []struct{ input, want string }{
		{"", "hexadecimal"}, {raw + "F", "hexadecimal"}, {raw + "43218765ZZ", "hexadecimal"},
		{raw[:len(raw)-2], "field 3"}, {raw + "00", "cannot decode message"},
	} {
		status, out, diag := invoke(raw, "-schema", path, "-message", "Request", "-hex", tc.input)
		require.Equal(t, 1, status)
		require.Empty(t, out)
		require.Contains(t, diag, tc.want)
		for _, secret := range []string{"43218765", "938271"} {
			require.NotContains(t, diag, secret)
			require.NotContains(t, diag, hex.EncodeToString([]byte(secret)))
		}
	}
}

func TestSchemaAndUsageErrors(t *testing.T) {
	status, out, diag := invoke("", "-message", "Request")
	require.Equal(t, 2, status)
	require.Empty(t, out)
	require.Contains(t, diag, "-schema")
	for _, src := range []string{`package ;`, `package pay; type A = Missing;`, schemaText} {
		path := schemaFile(t, src)
		status, out, diag := invoke("", "-schema", path, "-message", "Missing")
		require.Equal(t, 1, status)
		require.Empty(t, out)
		require.NotEmpty(t, diag)
		require.NotContains(t, diag, "hexadecimal message")
		if src == schemaText {
			require.Contains(t, diag, "unknown message")
		}
	}
}
