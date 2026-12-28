package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSession(t *testing.T) {
	var in, out bytes.Buffer
	send := func(raw string) {
		fmt.Fprintf(&in, "Content-Length: %d\r\nContent-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n%s", len(raw), raw)
	}
	send(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}`)
	send(`{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///a.iso8583","version":1,"text":"package p;\r\n/*💳*/ type Id=bytes(1);\r\nmessage M { 2: a Id; 2: a Missing; }"}}}`)
	send(`{"jsonrpc":"2.0","id":"def","method":"textDocument/definition","params":{"textDocument":{"uri":"file:///a.iso8583"},"position":{"line":2,"character":17}}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///a.iso8583","version":2},"contentChanges":[{"range":{"start":{"line":1,"character":12},"end":{"line":1,"character":14}},"text":""}]}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///a.iso8583","version":3},"contentChanges":[{"range":{"start":{"line":1,"character":12},"end":{"line":1,"character":12}},"text":"Id"},{"range":{"start":{"line":2,"character":20},"end":{"line":2,"character":34}},"text":""}]}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///a.iso8583","version":2},"contentChanges":[{"text":""}]}}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"textDocument/rename","params":{"textDocument":{"uri":"file:///a.iso8583"},"position":{"line":1,"character":12},"newName":"Trace"}}`)
	send(`{"jsonrpc":"2.0","id":3,"method":"textDocument/formatting","params":{"textDocument":{"uri":"file:///a.iso8583"}}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didClose","params":{"textDocument":{"uri":"file:///a.iso8583"}}}`)
	send(`{"jsonrpc":"2.0","id":4,"method":"shutdown"}`)
	send(`{"jsonrpc":"2.0","method":"exit"}`)
	require.NoError(t, Serve(&in, &out))
	r := bufio.NewReader(&out)
	next := func() string {
		b, err := readFrame(r)
		require.NoError(t, err)
		require.True(t, json.Valid(b))
		return string(b)
	}
	require.Contains(t, next(), `"prepareProvider":true`)
	problems := next()
	for _, msg := range []string{"duplicate field name", "duplicate field number", "unknown type", `"code":"semantic"`, `"relatedInformation"`} {
		require.Contains(t, problems, msg)
	}
	require.JSONEq(t, `{"jsonrpc":"2.0","id":"def","result":{"uri":"file:///a.iso8583","range":{"start":{"line":1,"character":12},"end":{"line":1,"character":14}}}}`, next())
	require.Contains(t, next(), `"code":"syntax"`)
	require.JSONEq(t, `{"jsonrpc":"2.0","method":"textDocument/publishDiagnostics","params":{"uri":"file:///a.iso8583","version":3,"diagnostics":[]}}`, next())
	require.Equal(t, 2, strings.Count(next(), `"newText":"Trace"`))
	formatted := next()
	require.Contains(t, formatted, "/*💳*/")
	require.Contains(t, formatted, `Id = bytes(1);\r\n`)
	require.Contains(t, next(), `"diagnostics":[]`)
	require.Contains(t, next(), `"result":null`)
	_, err := readFrame(r)
	require.ErrorIs(t, err, io.EOF)
}

func TestDuplicateLinks(t *testing.T) {
	for _, src := range []string{"type A=bytes(1); type A=bytes(2);", "option bitmap=hex; option bitmap=binary;", "type T=tlv {0x01: a bytes(1); 0x1: b bytes(2);}", "message M {2: a bytes(2); 02: b bytes(1);}"} {
		d := analyze("untitled:test", "package p; "+src)
		require.Len(t, d.diagnostics, 1, src)
		require.Contains(t, d.diagnostics[0], "relatedInformation", src)
	}
}

func FuzzDocument(f *testing.F) {
	f.Add("package a; type Foo = struct { 1: a bytes(2); }")
	f.Add("package a; message M { 2: f union(by: a[0:")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 4096 {
			return
		}
		d := analyze("untitled:test", text)
		d.completion(len(text))
		d.hover(len(text) / 2)
		_, _ = d.symbols("textDocument/documentSymbol", 0, "", false)
	})
}
