// Messages between the page script, the popup and the background worker.
import type { Edit } from './edits';

export type How = 'paste' | 'type' | 'drop' | 'send';

export interface CheckRequest {
  kind: 'check';
  text: string;
  how: How;
  name?: string; // the file's name, when the text is a file
  left: string[]; // what in this text the user said to leave as it is
  // What is found twice in one group is one find, and is noted once: in the
  // forms of one paste, in the files of one drop, in a text that is looked at
  // again while the user goes on typing. The page script draws the number.
  group: number;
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

// A file that is not plain text. Nothing in it can be replaced, so it goes
// as it is or not at all.
export interface CheckFile {
  kind: 'check-file';
  name: string;
  data: string; // in base64: a message between the parts of an extension is JSON
  how: How;
  group: number;
}

export interface CheckedFile {
  allowed: boolean;
  found: string[]; // one line for each file in it that holds something
  left: string[]; // what in it was not looked through, and why
  unsure?: string;
  tell?: string;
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
  personal: boolean; // card, account and identity numbers are looked for, too
  recent: Recent[];
}

export interface Recent {
  at: number;
  site: string;
  how: How;
  what: string; // a name and a mask or note, never an original
  group: number;
}

export interface SetAllowed {
  kind: 'set-allowed';
  site: string;
  allowed: boolean;
}

export interface SetPersonal {
  kind: 'set-personal';
  on: boolean;
  site?: string; // the page the popup is open on, for the answer
}

// SyncSites is sent by the popup after the browser's permission question.
export interface SyncSites {
  kind: 'sync-sites';
  origins: string[]; // what was asked for or given back
}

export type Message = CheckRequest | CheckFile | StatusRequest | SetAllowed | SetPersonal | SyncSites;

// Leave goes the other way, to the page scripts: the user has taken away the
// permission for these sites.
export interface Leave {
  kind: 'leave';
  gone: string[];
  still: string[]; // what the browser grants now; one site can be in both
}
