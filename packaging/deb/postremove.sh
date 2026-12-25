#!/bin/sh
# Runs as root after the files are removed.
set -e
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
fi
# "remove" keeps the vault, so that installing again finds the secrets.
# "purge" deletes the vault, the log, the settings and the user.
if [ "$1" = "purge" ]; then
    rm -rf /var/lib/claimtag /etc/claimtag /run/claimtag /var/log/claimtag /run/claimtag-guard
    if getent passwd claimtag >/dev/null; then
        userdel claimtag >/dev/null 2>&1 || true
    fi
    if getent group claimtag >/dev/null; then
        groupdel claimtag >/dev/null 2>&1 || true
    fi
fi
