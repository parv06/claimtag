#!/bin/sh
# Runs as root after the files are removed.
set -e
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
fi
# Hooks that "claimtag agents install --system" set up for every user name
# the program that is gone now. Claude Code would stop every prompt, so its
# file goes too. The file of Codex can hold hooks of others and does no harm.
hooks=/etc/claude-code/managed-settings.d/50-claimtag.json
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
    if [ -f "$hooks" ] && grep -q '"/usr/bin/claimtag"' "$hooks"; then
        rm -f "$hooks"
        echo "claimtag: removed $hooks (the hooks of Claude Code for every user)"
    fi
    if [ -f /etc/codex/hooks.json ] && grep -q '/usr/bin/claimtag hook' /etc/codex/hooks.json; then
        echo "claimtag: /etc/codex/hooks.json still names /usr/bin/claimtag. Take its entries out if you do not install claimtag again."
    fi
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
