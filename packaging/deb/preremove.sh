#!/bin/sh
# Runs as root before the files are removed.
set -e
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
    if [ -d /run/systemd/system ]; then
        systemctl stop claimtagd.service || true
        systemctl disable claimtagd.service >/dev/null 2>&1 || true
        systemctl stop claimtag-guard.service 2>/dev/null || true
        systemctl disable claimtag-guard.service >/dev/null 2>&1 || true
    fi
fi
