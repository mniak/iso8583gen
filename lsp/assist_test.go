package lsp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestAssistIncompleteCompletion(t *testing.T) {
	for _, tc := range []struct{ src, want, exclude string }{
		{"option bit", "bitmap length_encoding", "sensitive"},
		{"option bitmap = e", "binary hex ebcdic_hex", "ebcdic bcd"},
		{"message M { mti_encoding = ", "ascii ebcdic bcd", "binary"},
		{"type T = tlv(tag: 1, length: ", "ber binary bcd ascii", "ebcdic"},
		{"type T = fixed(8) ", "numeric alpha binary signed_numeric track", "ascii bcd"},
		{"type T = fixed(8) alpha ", "ascii ebcdic", "binary bcd hex"},
		{"type T = llvar(19) numeric b", "ascii ebcdic bcd", "binary hex"},
		{"type T = bytes(8) ", "binary hex", "ascii bcd"},
		{"type T = llvar(8) numeric { length ", "ascii ebcdic binary bcd", "ber"},
		{"type T = fixed(8) numeric { pad ", "left right", "sensitive"},
		{"type T = fixed(8) numeric { ", "pad sensitive", "length"},
		{"type T = llvar(8) numeric; message M { 2: foo T { ", "length sensitive", "pad"},
		{"type T = bytes(1); message M { 2: foo T", "T fixed bytes llvar custom union", "M bitmap"},
		{"message Old { 2: old bytes(1); } message M { 8: late bytes(2); 2: code fixed(2) alpha; 3: data union(by: co", "code mti", "late old data"},
		{`message M { 2: code fixed(1) alpha; 3: data struct { 1: flag bytes(1); 2: sub union { flag == "a" && (`, "code flag mti", "data sub"},
	} {
		t.Run(tc.src, func(t *testing.T) {
			src := "package p; " + tc.src
			d := analyze("test.iso8583", src)
			items, _ := d.completion(len(src)).([]assistItem)
			var got []string
			for _, item := range items {
				got = append(got, item.Label)
			}
			for _, label := range strings.Fields(tc.want) {
				if !slices.Contains(got, label) {
					t.Errorf("missing %q in %v", label, got)
				}
			}
			for _, label := range strings.Fields(tc.exclude) {
				if slices.Contains(got, label) {
					t.Errorf("unexpected %q in %v", label, got)
				}
			}
		})
	}
}

func TestAssistHoverEffectiveSettings(t *testing.T) {
	src := `package p;
 option length_encoding = ebcdic;
 type Base = llvar(19) numeric bcd;
 type Alias = Base { sensitive; };
 message M {
  2: account Alias { length binary; pad right "F"; };
  3: choice union(by: account) { default: fixed(4) alpha; };
 }`
	d := analyze("test.iso8583", src)
	if d.schema == nil {
		t.Fatal(d.diagnostics)
	}
	for _, tc := range []struct {
		at   string
		want []string
	}{
		{"Base =", []string{"length encoding: ebcdic", "sensitive: false"}},
		{"Alias =", []string{"numeric", "llvar(19)", "sensitive: true"}},
		{"account Alias", []string{"Alias", "encoding: bcd", "length encoding: binary", `padding: right "F"`, "sensitive: true"}},
		{"Alias {", []string{"length encoding: binary", `padding: right "F"`}},
		{"account)", []string{"llvar(19)", "sensitive: true", "length encoding: binary"}},
	} {
		off := strings.Index(src, tc.at)
		data, err := json.Marshal(d.hover(off))
		if err != nil {
			t.Fatal(err)
		}
		var h struct {
			Contents struct{ Value string }
			Range    Range
		}
		if err := json.Unmarshal(data, &h); err != nil {
			t.Fatal(err)
		}
		if h.Range.Start != d.position(off) {
			t.Errorf("%s: wrong hover range: %+v", tc.at, h.Range)
		}
		for _, part := range tc.want {
			if !strings.Contains(h.Contents.Value, part) {
				t.Errorf("%s: missing %q in %q", tc.at, part, h.Contents.Value)
			}
		}
	}
}
