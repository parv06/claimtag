#!/bin/sh
# Runs as root before the files are removed.
set -e
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
    # Hooks that "claimtag agents install --system" set up for every user
    # start the program that is about to go. Claude Code and Codex would stop
    # every prompt without it. What others put into those files stays.
    out=$(/usr/bin/claimtag agents remove all --system --yes 2>&1) || true
    case "$out" in
        "Nothing to take out"*) ;;
        *) echo "$out" ;;
    esac
    if [ -d /run/systemd/system ]; then
        systemctl stop claimtagd.service || true
        systemctl disable claimtagd.service >/dev/null 2>&1 || true
        systemctl stop claimtag-guard.service 2>/dev/null || true
        systemctl disable claimtag-guard.service >/dev/null 2>&1 || true
    fi
fi
