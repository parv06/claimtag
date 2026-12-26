// Messages between the page script, the popup and the background worker.
import type { Edit } from './edits';

export type How = 'paste' | 'type' | 'drop' | 'send';

export interface CheckRequest {
  kind: 'check';
  text: string;
  how: How;
  name?: string; // the file's name, when the text is a file
}

// Checked says what to change in the text that was asked about. The places
// in both lists are places in that text.
export interface Checked {
  allowed: boolean; // the site is on the allow list: nothing was looked at
  known: Edit[]; // secrets in the vault: they are replaced
  guesses: Edit[]; // what looks like a secret: the user decides
  // Why the text could not be looked at in full. It is held back then, even
  // when nothing was found in it.
  unsure?: string;
  tell?: string; // something the user should know once, such as a locked vault
}

export interface StatusRequest {
  kind: 'status';
  site?: string;
}

export interface Status {
  vault: 'unlocked' | 'locked' | 'not-running' | 'no-bridge' | 'failed';
  secrets: number;
  search: boolean; // the search for unknown secrets runs in this browser
  everySite: boolean;
  allowed: boolean; // the asked site is on the allow list
  recent: Recent[];
}

export interface Recent {
  at: number;
  site: string;
  how: How;
  what: string; // a name and a mask or note, never an original
}

export interface SetAllowed {
  kind: 'set-allowed';
  site: string;
  allowed: boolean;
}

export interface SyncEverySite {
  kind: 'sync-every-site';
}

export type Message = CheckRequest | StatusRequest | SetAllowed | SyncEverySite;
