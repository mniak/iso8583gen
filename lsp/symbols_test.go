package lsp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSymbolIdentity(t *testing.T) {
	const src = `package p;
message Request {
  2: Code Code; // Code
  3: Data union(by: Code[0:1]) {
    "Code": Code;
    default: union { !(Code in ["A"]) && Code != "B": bytes(1); };
  };
}
type Code = bytes(2);`
	d := analyze("file:///test.iso", src)
	field := strings.Index(src, "Code")
	ref := strings.Index(src, "Code[")
	decl := strings.LastIndex(src, "Code")
	for pos, want := range map[int]int{field: field, ref + 1: field, decl: decl, field + 5: decl} {
		got, ok := d.declaration(pos)
		require.True(t, ok)
		require.Equal(t, want, got.Pos.Offset)
	}
	for _, pos := range []int{strings.Index(src, "// Code") + 3, strings.Index(src, `"Code"`) + 1} {
		_, ok := d.declaration(pos)
		require.False(t, ok)
	}
	result, err := d.symbols("textDocument/definition", ref, "", false)
	require.NoError(t, err)
	require.Equal(t, symbolLocation{d.uri, d.span(field, field+4)}, result)
	result, err = d.symbols("textDocument/prepareRename", ref, "", false)
	require.NoError(t, err)
	require.Equal(t, map[string]any{"range": d.span(ref, ref+4), "placeholder": "Code"}, result)
	for include, count := range map[bool]int{false: 3, true: 4} {
		result, err = d.symbols("textDocument/references", ref, "", include)
		require.NoError(t, err)
		require.Len(t, result, count)
	}
	result, err = d.symbols("textDocument/documentHighlight", field+5, "", false)
	require.NoError(t, err)
	highlights := result.([]symbolHighlight)
	require.Len(t, highlights, 3)
	require.Equal(t, symbolHighlight{d.span(decl, decl+4), 3}, highlights[2])
	result, err = d.symbols("textDocument/rename", ref, "Kind", false)
	require.NoError(t, err)
	var edits []symbolEdit
	for _, pos := range []int{field, ref, strings.Index(src, "Code in"), strings.Index(src, "Code !=")} {
		edits = append(edits, symbolEdit{d.span(pos, pos+4), "Kind"})
	}
	require.Equal(t, map[string]any{"changes": map[string][]symbolEdit{d.uri: edits}}, result)
}

func TestSymbolSharedSelector(t *testing.T) {
	const src = `package p;
type Choice = union(by: Kind) { default: bytes(1); };
type Alias = Choice;
message A { 2: Kind bytes(1); 3: First Alias; 4: Second Choice; }`
	selector := strings.Index(src, "Kind")
	field := strings.LastIndex(src, "Kind")
	d := analyze("test", src)
	result, err := d.symbols("textDocument/rename", selector, "Mode", false)
	require.NoError(t, err)
	require.Len(t, result.(map[string]any)["changes"].(map[string][]symbolEdit)[d.uri], 2)
	for _, other := range []string{"Kind", "Other"} {
		d = analyze("test", src+` message B { 2: `+other+` bytes(1); 3: Value Alias; }`)
		_, ok := d.declaration(selector)
		require.False(t, ok)
		for _, pos := range []int{selector, field} {
			result, err = d.symbols("textDocument/prepareRename", pos, "", false)
			require.NoError(t, err)
			require.Nil(t, result)
			_, err = d.symbols("textDocument/rename", pos, "Mode", false)
			require.Error(t, err)
		}
	}
}

func TestSymbolRenameConflicts(t *testing.T) {
	const src = `package p;
type Choice = union(by: Outer) { default: bytes(1); };
message Request {
  2: Outer bytes(1);
  3: Container struct { 1: Inner bytes(1); 2: Data Choice; };
}`
	d := analyze("test", src)
	for _, tc := range []struct{ old, next string }{
		{"Outer", "Inner"}, {"Inner", "Outer"}, {"Outer", "Container"},
		{"Request", "Choice"}, {"Choice", "Request"}, {"Inner", ""},
		{"Outer", "mti"}, {"Inner", "1x"}, {"Inner", "a b"}, {"Inner", "é"},
	} {
		_, err := d.symbols("textDocument/rename", strings.Index(src, tc.old), tc.next, false)
		require.Errorf(t, err, "%s -> %s", tc.old, tc.next)
	}
}

func TestSymbolPartialOutlineAndTLV(t *testing.T) {
	const src = `package p; message M {
  2: Kind bytes(1);
  3: Nested tlv { 0x01: Kind bytes(1); 0x02: Payload union(by: Kind) {
    default: struct { 1: Value bytes(1); 2: Broken`
	d := analyze("test", src)
	got, ok := d.declaration(strings.LastIndex(src, "Kind"))
	require.True(t, ok)
	require.Equal(t, strings.Index(src, "Kind"), got.Pos.Offset)
	result, err := d.symbols("textDocument/documentSymbol", 0, "", false)
	require.NoError(t, err)
	outline := result.([]symbolOutline)
	require.Len(t, outline, 2)
	require.Equal(t, "M", outline[1].Name)
	payload := outline[1].Children[1].Children[1]
	require.Equal(t, "Payload", payload.Name)
	require.Equal(t, "Broken", payload.Children[1].Name)
}
