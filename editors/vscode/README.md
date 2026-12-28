# ISO 8583 Schemas for VS Code

Open a `*.iso8583` file or select **ISO 8583** as the language mode (`iso8583`).
The TextMate grammar highlights unfinished schemas without waiting for a successful parse.
In trusted workspaces the extension starts `iso8583lsp` over standard input/output
and shows diagnostics in the editor and Problems panel. Restricted Mode keeps
highlighting, bracket matching and comment commands available without running the server.

Use **F2** to rename a symbol, **F12** to jump to its definition, and **Shift+F12**
to find references. Names are scoped to a schema. A selector in a shared union
that can refer to different fields cannot be renamed safely. Duplicate diagnostics
link back to the first occurrence. Fix syntax errors to see semantic diagnostics.

Use **Ctrl+Space** for contextual suggestions, hover for resolved field details,
and open Outline to explore messages and nested fields. To enable format on save:

```json
{
  "[iso8583]": {
    "editor.defaultFormatter": "mniak.iso8583gen",
    "editor.formatOnSave": true
  }
}
```

Formatting skips incomplete files and changes that cannot safely preserve comments.

## Install

Use VS Code 1.85 or newer. Choose **Extensions: Install from VSIX...** in the
Command Palette and select `iso8583gen.vsix`, or run:

```sh
code --install-extension iso8583gen.vsix
```

Use a VSIX built for the operating system and architecture of your extension host.
The package includes a native server, so no Go installation is needed to use it.

To select a different server, set `iso8583.server.path` to its absolute path in
User Settings on the host, then run **Developer: Reload Window**. This machine-scoped
setting cannot be supplied by a workspace. When it is empty, the extension checks
`bin/iso8583lsp` (`.exe` on Windows) inside the extension first, then `PATH`.

## Develop and package

From the repository root, with Node.js 22 LTS, npm and Go 1.26 installed:

```sh
cd editors/vscode
npm ci
npm test
npm run build
code --extensionDevelopmentPath="$PWD" ../../examples/pipe/network.iso8583
```

`npm test` compiles TypeScript and runs the grammar test without Go. `npm run build`
also builds `../../cmd/iso8583lsp` into `bin/`. The development window runs the
extension without installing it.

Run `npm run smoke` to rebuild and open an invalid schema in an isolated VS Code
test host. It checks language recognition and waits for diagnostics. This requires
a graphical session. Set `VSCODE_EXECUTABLE_PATH` to a local VS Code executable
to skip the test runner's VS Code download.

Run `npm run package` to rebuild and write `editors/vscode/iso8583gen.vsix`.
