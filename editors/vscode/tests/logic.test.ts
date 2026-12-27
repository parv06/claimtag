import { describe, expect, it } from 'vitest';
import { findCommand, statusText } from '../src/logic';

describe('findCommand', () => {
  const only = (...files: string[]) => (f: string) => files.includes(f);

  it('looks along the PATH first, then where the installers put it', () => {
    const env = { PATH: '/usr/bin:/opt/x' };
    expect(findCommand('claimtag', env, only('/opt/x/claimtag', '/home/x/.local/bin/claimtag'), 'linux', 'x64', '/home/x')).toBe('/opt/x/claimtag');
    expect(findCommand('claimtag', env, only('/home/x/.local/bin/claimtag'), 'linux', 'x64', '/home/x')).toBe('/home/x/.local/bin/claimtag');
    expect(findCommand('claimtag', {}, only('/opt/homebrew/bin/claimtag'), 'darwin', 'arm64', '/Users/x')).toBe('/opt/homebrew/bin/claimtag');
    expect(findCommand('claimtag', env, only(), 'linux', 'x64', '/home/x')).toBeNull();
  });

  it('never takes a program from a folder that is not named in full', () => {
    const everywhere = () => true;
    const seen: string[] = [];
    findCommand('claimtag', { PATH: '.:bin::/usr/bin' }, (f) => (seen.push(f), false), 'linux', 'x64', '/home/x');
    expect(seen.every((f) => f.startsWith('/'))).toBe(true);
    expect(findCommand('./claimtag', {}, everywhere, 'linux', 'x64', '/home/x')).toBeNull();
    expect(findCommand('tools/claimtag', {}, everywhere, 'linux', 'x64', '/home/x')).toBeNull();
    expect(findCommand('.\\claimtag.exe', {}, everywhere, 'win32', 'x64', 'C:\\Users\\x')).toBeNull();
  });

  it('takes a full path as it is', () => {
    expect(findCommand('/opt/claimtag', {}, only('/opt/claimtag'), 'linux', 'x64', '/home/x')).toBe('/opt/claimtag');
    expect(findCommand('/opt/claimtag', {}, only(), 'linux', 'x64', '/home/x')).toBeNull();
  });

  it('finds the program itself on Windows, and not the script of npm', () => {
    const env = { Path: '"C:\\Program Files\\nodejs";C:\\Users\\x\\AppData\\Roaming\\npm', LOCALAPPDATA: 'C:\\Users\\x\\AppData\\Local' };
    const installed = 'C:\\Users\\x\\AppData\\Local\\Programs\\claimtag\\claimtag.exe';
    const npm = 'C:\\Users\\x\\AppData\\Roaming\\npm\\node_modules\\claimtag\\vendor\\win32-amd64\\claimtag.exe';
    const script = 'C:\\Users\\x\\AppData\\Roaming\\npm\\claimtag.cmd';
    expect(findCommand('claimtag', env, only(installed), 'win32', 'x64', 'C:\\Users\\x')).toBe(installed);
    expect(findCommand('claimtag', env, only(script, npm), 'win32', 'x64', 'C:\\Users\\x')).toBe(npm);
    expect(findCommand('claimtag', env, only(script), 'win32', 'x64', 'C:\\Users\\x')).toBeNull();
  });
});

describe('statusText', () => {
  it('tells the states apart', () => {
    expect(statusText('missing').text).toContain('not found');
    expect(statusText('ended').text).toContain('stopped');
    expect(statusText({ state: 'down', secrets: 0 }).text).toContain('not running');
    expect(statusText({ state: 'none', secrets: 0 }).text).toContain('no vault');
    expect(statusText({ state: 'locked', secrets: 3 }).text).toContain('locked');
    expect(statusText({ state: 'open', secrets: 3 }).text).toContain('3');
  });

  it('does not say that files are checked for the vault when it is closed', () => {
    for (const state of ['down', 'none', 'locked'] as const) {
      expect(statusText({ state, secrets: 0 }).tooltip).toContain('nly what looks like a secret is marked');
    }
  });
});
