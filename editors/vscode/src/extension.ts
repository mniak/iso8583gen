import { existsSync } from 'node:fs';
import { isAbsolute } from 'node:path';
import { ExtensionContext, window, workspace } from 'vscode';
import { LanguageClient, TransportKind } from 'vscode-languageclient/node';

let client: LanguageClient | undefined;

function serverCommand(context: ExtensionContext): string {
  const configured = workspace.getConfiguration('iso8583').get<string>('server.path', '').trim();
  if (configured) {
    if (!isAbsolute(configured)) {
      throw new Error('iso8583.server.path must be an absolute path.');
    }
    return configured;
  }

  const name = process.platform === 'win32' ? 'iso8583lsp.exe' : 'iso8583lsp';
  const bundled = context.asAbsolutePath(`bin/${name}`);
  return existsSync(bundled) ? bundled : name;
}

async function start(context: ExtensionContext): Promise<void> {
  try {
    client = new LanguageClient(
      'iso8583', 'ISO 8583',
      { command: serverCommand(context), transport: TransportKind.stdio },
      { documentSelector: [
        { language: 'iso8583', scheme: 'file' },
        { language: 'iso8583', scheme: 'untitled' }
      ] }
    );
    await client.start();
  } catch (error) {
    void window.showErrorMessage(`Could not start iso8583lsp: ${error}. Check iso8583.server.path and reload the window.`);
  }
}

export function activate(context: ExtensionContext): Promise<void> | void {
  if (workspace.isTrusted) {
    return start(context);
  }
  context.subscriptions.push(workspace.onDidGrantWorkspaceTrust(() => start(context)));
}

export function deactivate(): Promise<void> | undefined {
  return client?.stop();
}
