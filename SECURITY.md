# Security policy

claimtag is a security tool, so a weakness in it matters more than a bug elsewhere.

## Reporting a weakness

Please do not open a public issue for a security problem.

Use the "Report a vulnerability" button under the Security tab of the project's repository (GitHub private vulnerability reporting). Say what you found, how to reproduce it, and which version you used. Use fake secrets in your report.

You can expect an answer within 7 days. This is a one-person project, so a fix may take longer; you will be told the plan.

## What counts

- An original that leaves the vault for anything other than its bound destination or an explicit `reveal`.
- An original in a log, an error message, an environment variable, a command-line argument or a file other than the vault.
- A caller whose identity the vault records wrongly.
- A weakness in the vault file's encryption or in how the key is derived.
- A way for a web page to reach the vault through the browser extension.

## What is already known

The limits listed in [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md) and in the README under "What this does not stop" are known and are part of the design. A new way around a "partly stopped" route is still welcome as a normal issue.

## Checking a release

Every file of a release is listed in `SHA256SUMS`, GitHub holds a signed statement of where each was built, and the archives, the `.deb`, the npm package and the wheels can be rebuilt byte for byte from the tag. [docs/RELEASE.md](docs/RELEASE.md), "Checking a download", has the three commands.

## Supported versions

Only the latest release.
