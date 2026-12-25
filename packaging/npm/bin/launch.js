'use strict';
// Starts the real program for this machine and gets out of the way.
// The package has no install script and no dependency.
const { spawn } = require('node:child_process');
const path = require('node:path');
const fs = require('node:fs');

const ARCH = { x64: 'amd64', arm64: 'arm64' };

module.exports = function launch(name) {
  const arch = ARCH[process.arch];
  if (process.platform !== 'linux' || !arch) {
    console.error(`claimtag: no program for ${process.platform} ${process.arch}. Linux on x64 or arm64 only.`);
    process.exit(1);
  }
  const program = path.join(__dirname, '..', 'vendor', `linux-${arch}`, name);
  if (!fs.existsSync(program)) {
    console.error(`claimtag: ${program} is missing. Install the package again.`);
    process.exit(1);
  }
  const args = process.argv.slice(2);

  // A passphrase is handed over on its own file descriptor
  // (--passphrase-fd N), so that it never appears in an argument. That
  // descriptor has to reach the real program under the same number.
  const stdio = ['inherit', 'inherit', 'inherit'];
  for (let i = 0; i < args.length; i++) {
    const m = /^--?passphrase-fd(?:=(\d+))?$/.exec(args[i]);
    if (!m) continue;
    const fd = Number(m[1] ?? args[i + 1]);
    if (Number.isInteger(fd) && fd > 2 && fd < 64) {
      while (stdio.length < fd) stdio.push('ignore');
      stdio[fd] = fd;
    }
  }

  const child = spawn(program, args, { stdio });
  for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(sig, () => child.kill(sig));
  child.on('error', (err) => {
    console.error(`claimtag: ${err.message}`);
    process.exit(1);
  });
  child.on('exit', (code, signal) => {
    if (signal) process.kill(process.pid, signal);
    else process.exit(code ?? 1);
  });
};
