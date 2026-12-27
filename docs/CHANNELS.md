# Every way out

A secret leaves a machine on more ways than one. This page goes through them, one after the other: what claimtag closes, how, and what stays open. [THREAT-MODEL.md](THREAT-MODEL.md) has the same picture by attacker and by route, with the known way around each protection.

**There is no "100 %" here.** Every row says what is left.

| Way out | What stands in it | More |
| --- | --- | --- |
| A file that a tool, a colleague or a backup reads | Masks in place of originals: there is nothing to read | [SPEC.md](SPEC.md) |
| Git and other version control | Hooks before a commit and before a push, and a check on a server of your own | [VCS.md](VCS.md) |
| What an AI coding tool sends to its model | Hooks in the tool, a gate in front of the model's service | [INTEGRATIONS.md](INTEGRATIONS.md), [GATE.md](GATE.md) |
| What an AI coding tool sends to anybody else | A container without a network | [ISOLATION.md](ISOLATION.md) |
| Text pasted, typed or attached in a chat page | The browser extension | [extension](../extension/README.md) |
| The clipboard | A guard on Linux | [CLIPBOARD.md](CLIPBOARD.md) |
| A program that opens a key file | A guard in the kernel's way on Linux, off until you turn it on | [GUARD.md](GUARD.md) |
| Your own app, using a key | The broker: the app never holds the original | [BROKER.md](BROKER.md) |
