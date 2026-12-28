package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/internal/schemafmt"
)

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type change struct {
	Range *Range
	Text  string
}
type params struct {
	TextDocument struct {
		URI, Text string
		Version   int
	}
	ContentChanges []change
	Position       Position
	NewName        string
	Context        struct{ IncludeDeclaration bool }
}

type server struct {
	documents             map[string]*document
	initialized, shutdown bool
}

func readFrame(r *bufio.Reader) ([]byte, error) {
	n := -1
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return nil, err
		}
		header := strings.TrimSpace(string(line))
		if header == "" {
			break
		}
		key, value, ok := strings.Cut(header, ":")
		if !ok {
			return nil, errors.New("invalid LSP header")
		}
		if strings.EqualFold(key, "Content-Length") {
			n, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, err
			}
		}
	}
	if n < 0 || n > 32<<20 {
		return nil, errors.New("invalid LSP content length")
	}
	body := make([]byte, n)
	_, err := io.ReadFull(r, body)
	return body, err
}

func writeFrame(w io.Writer, message map[string]any) error {
	message["jsonrpc"] = "2.0"
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

func Serve(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	s := server{documents: make(map[string]*document)}
	for {
		body, err := readFrame(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var m request
		if json.Unmarshal(body, &m) != nil {
			if err := writeFrame(out, failure(nil, -32700, "Parse error")); err != nil {
				return err
			}
			continue
		}
		if m.Method == "exit" {
			if !s.shutdown {
				return errors.New("exit without shutdown")
			}
			return nil
		}
		if response := s.handle(m); response != nil {
			if err := writeFrame(out, response); err != nil {
				return err
			}
		}
	}
}

func failure(id json.RawMessage, code int, message string) map[string]any {
	return map[string]any{"id": id, "error": map[string]any{"code": code, "message": message}}
}

func (s *server) handle(m request) map[string]any {
	var p params
	if m.Method != "initialize" && len(m.Params) > 0 && json.Unmarshal(m.Params, &p) != nil {
		if m.ID == nil {
			return nil
		}
		return failure(m.ID, -32602, "Invalid parameters")
	}
	if m.ID == nil {
		if s.initialized && !s.shutdown {
			return s.notify(m.Method, p)
		}
		return nil
	}
	reply := func(v any) map[string]any { return map[string]any{"id": m.ID, "result": v} }
	if s.shutdown {
		return failure(m.ID, -32600, "Server shut down")
	}
	if m.Method == "initialize" {
		if s.initialized {
			return failure(m.ID, -32600, "Already initialized")
		}
		s.initialized = true
		return reply(map[string]any{"capabilities": map[string]any{
			"positionEncoding": "utf-16", "textDocumentSync": map[string]any{"openClose": true, "change": 2},
			"renameProvider": map[string]bool{"prepareProvider": true}, "referencesProvider": true, "definitionProvider": true,
			"documentHighlightProvider": true, "documentSymbolProvider": true, "hoverProvider": true, "documentFormattingProvider": true,
			"completionProvider": map[string]any{"triggerCharacters": []string{" ", "=", ":", "("}},
		}})
	}
	if !s.initialized {
		return failure(m.ID, -32002, "Server not initialized")
	}
	if m.Method == "shutdown" {
		s.shutdown = true
		return reply(nil)
	}
	d := s.documents[p.TextDocument.URI]
	if !strings.HasPrefix(m.Method, "textDocument/") {
		return failure(m.ID, -32601, "Method not found")
	}
	if d == nil {
		return failure(m.ID, -32602, "Document not open")
	}
	offset := d.offset(p.Position)
	if offset < 0 {
		return failure(m.ID, -32602, "Invalid document position")
	}
	switch m.Method {
	case "textDocument/completion":
		return reply(d.completion(offset))
	case "textDocument/hover":
		return reply(d.hover(offset))
	case "textDocument/formatting":
		formatted, err := schemafmt.Format(d.uri, d.text)
		if err != nil {
			return reply(nil)
		}
		if strings.Contains(d.text, "\r\n") {
			formatted = strings.ReplaceAll(strings.ReplaceAll(formatted, "\r\n", "\n"), "\n", "\r\n")
		}
		if formatted == d.text {
			return reply([]any{})
		}
		return reply([]any{map[string]any{"range": d.span(0, len(d.text)), "newText": formatted}})
	case "textDocument/definition", "textDocument/references", "textDocument/documentHighlight", "textDocument/documentSymbol", "textDocument/prepareRename", "textDocument/rename":
		result, err := d.symbols(m.Method, offset, p.NewName, p.Context.IncludeDeclaration)
		if err != nil {
			return failure(m.ID, -32803, err.Error())
		}
		return reply(result)
	default:
		return failure(m.ID, -32601, "Method not found")
	}
}

func (s *server) notify(method string, p params) map[string]any {
	td := p.TextDocument
	uri := td.URI
	data := map[string]any{"uri": uri, "diagnostics": []any{}}
	switch method {
	case "textDocument/didClose":
		delete(s.documents, uri)
	case "textDocument/didOpen", "textDocument/didChange":
		text := td.Text
		if method == "textDocument/didChange" {
			old := s.documents[uri]
			if old == nil || td.Version <= old.version {
				return nil
			}
			snapshot := *old
			for _, edit := range p.ContentChanges {
				if edit.Range == nil {
					snapshot.text = edit.Text
				} else {
					start, end := snapshot.offset(edit.Range.Start), snapshot.offset(edit.Range.End)
					if start < 0 || end < start {
						return nil
					}
					snapshot.text = snapshot.text[:start] + edit.Text + snapshot.text[end:]
				}
				snapshot.lines = lineStarts(snapshot.text)
			}
			text = snapshot.text
		}
		d := analyze(uri, text)
		d.version = td.Version
		s.documents[uri] = d
		data["version"] = td.Version
		data["diagnostics"] = d.diagnostics
	default:
		return nil
	}
	return map[string]any{"method": "textDocument/publishDiagnostics", "params": data}
}
