#!/bin/sh
# Runs as root after the files are removed.
set -e
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
fi
# The hooks for every user were taken out before the program went (see
# preremove.sh). This is for the case that it did not work: Claude Code and
# Codex stop every prompt while a hook names a program that is gone.
hooks=/etc/claude-code/managed-settings.d/50-claimtag.json
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
    if [ -f "$hooks" ] && grep -q '"/usr/bin/claimtag"' "$hooks"; then
        rm -f "$hooks"
        rm -rf /etc/claude-code/claimtag # the module that it names
        echo "claimtag: removed $hooks (the hooks of Claude Code for every user)"
    fi
    if [ -f /etc/codex/hooks.json ] && grep -q '/usr/bin/claimtag hook' /etc/codex/hooks.json; then
        echo "claimtag: /etc/codex/hooks.json still names /usr/bin/claimtag, and Codex will stop every prompt. Take its entries out of that file."
    fi
fi
if [ "$1" = "remove" ]; then
    echo "claimtag: hooks from 'claimtag agents install ... --user' are in the settings of each user and are still there. An AI tool that now stops every prompt has them: install claimtag again and run 'claimtag agents remove all --user'."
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
