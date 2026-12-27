// The parts of the plugin that do not need the editor, so they can be tested.
import * as path from 'node:path';
import type { Status } from './server';

// findCommand returns the full path of the claimtag program, or null. A name
// without a folder is looked up on the PATH, and then where the installers put
// it: an editor that was started from a menu may have been given another PATH
// than a terminal. Folders that are not named in full are left out. One of them
// could lie in the project that is open.
export function findCommand(
  configured: string,
  env: NodeJS.ProcessEnv,
  exists: (file: string) => boolean,
  platform: string,
  arch: string,
  home: string,
): string | null {
  const windows = platform === 'win32';
  const p = windows ? path.win32 : path.posix;
  if (configured !== p.basename(configured)) return p.isAbsolute(configured) && exists(configured) ? configured : null;
  const onPath = (env.PATH ?? env.Path ?? '').split(windows ? ';' : ':').map((d) => d.replace(/^"(.*)"$/, '$1'));
  const usual = windows
    ? [p.join(env.LOCALAPPDATA || p.join(home, 'AppData', 'Local'), 'Programs', 'claimtag')]
    : [p.join(home, '.local', 'bin'), '/usr/local/bin', '/opt/homebrew/bin', '/usr/bin'];
  // On Windows npm puts a script there, which would need a shell to start. The
  // program itself lies in a folder next to it.
  const names = windows
    ? [`${configured}.exe`, p.join('node_modules', 'claimtag', 'vendor', arch === 'arm64' ? 'win32-arm64' : 'win32-amd64', `${configured}.exe`)]
    : [configured];
  for (const dir of [...onPath, ...usual]) {
    if (!p.isAbsolute(dir)) continue;
    for (const name of names) if (exists(p.join(dir, name))) return p.join(dir, name);
  }
  return null;
}

export type Shown = Status | 'missing' | 'ended';

export function statusText(status: Shown): { text: string; tooltip: string } {
  if (status === 'missing') {
    return { text: '$(shield) claimtag: not found', tooltip: 'The claimtag program was not found. Install it, or name its full path in the setting "claimtag.command". Open files are not checked.' };
  }
  if (status === 'ended') return { text: '$(shield) claimtag: stopped', tooltip: '"claimtag lsp" has ended. It is started again in a moment. Open files are not checked until then. An older claimtag does not know that command.' };
  switch (status.state) {
    case 'down':
      return { text: '$(shield) claimtag: not running', tooltip: 'The vault service (claimtagd) is not running. Only what looks like a secret is marked.' };
    case 'none':
      return { text: '$(shield) claimtag: no vault', tooltip: 'No vault yet. Run "claimtag init" in a terminal. Until then only what looks like a secret is marked.' };
    case 'locked':
      return { text: '$(lock) claimtag: locked', tooltip: 'The vault is locked. Run "claimtag unlock" in a terminal. Until then only what looks like a secret is marked.' };
    case 'open':
      return { text: `$(shield) claimtag: ${status.secrets}`, tooltip: `The vault is unlocked and holds ${status.secrets} secret(s). Open files are checked for them, and for what looks like one.` };
  }
}
