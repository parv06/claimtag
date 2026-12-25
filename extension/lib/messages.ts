// Messages between the page script, the popup and the background worker.

export type How = 'paste' | 'type' | 'drop' | 'send';

export interface Found {
  name: string; // the secret's name in the vault, or the kind of key
  mask: string; // what was put in its place
}

export interface MaskRequest {
  kind: 'mask';
  text: string;
  how: How;
}

export interface MaskResult {
  // vault: the vault masked the text. rules: no vault, key formats only.
  // allowed: the site is on the allow list. off: nothing was checked.
  mode: 'vault' | 'rules' | 'allowed' | 'off';
  text: string; // the text to use
  found: Found[];
  // rules mode only: the text with the findings replaced, offered to the user
  offer?: string;
  note?: string; // why the vault was not used
}

export interface StatusRequest {
  kind: 'status';
  site?: string;
}

export interface Status {
  vault: 'unlocked' | 'locked' | 'not-running' | 'no-bridge';
  secrets: number;
  everySite: boolean;
  allowed: boolean; // the asked site is on the allow list
  recent: Recent[];
}

export interface Recent {
  at: number;
  site: string;
  how: How;
  what: string; // a name and a mask, never an original
}

export interface SetAllowed {
  kind: 'set-allowed';
  site: string;
  allowed: boolean;
}

export interface SyncEverySite {
  kind: 'sync-every-site';
}

export type Message = MaskRequest | StatusRequest | SetAllowed | SyncEverySite;
