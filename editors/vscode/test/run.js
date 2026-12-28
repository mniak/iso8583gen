const path = require('node:path');
const { runTests } = require('@vscode/test-electron');

runTests({
  vscodeExecutablePath: process.env.VSCODE_EXECUTABLE_PATH,
  extensionDevelopmentPath: path.resolve(__dirname, '..'),
  extensionTestsPath: require.resolve('./smoke'),
  launchArgs: ['--disable-extensions', '--disable-workspace-trust']
}).catch(error => {
  console.error(error);
  process.exitCode = 1;
});
