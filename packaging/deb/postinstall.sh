#!/bin/sh
# Runs as root after the files are in place.
set -e

# The vault runs as its own user, so that a program running as you cannot
# read its memory or its files.
if ! getent passwd claimtag >/dev/null; then
    useradd --system --user-group --home-dir /var/lib/claimtag --no-create-home \
        --shell /usr/sbin/nologin --comment "claimtag vault" claimtag
fi

# The owner: the person who ran the install with sudo, unless one is set.
if ! grep -qv -e '^[[:space:]]*#' -e '^[[:space:]]*$' /etc/claimtag/owner 2>/dev/null; then
    if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != "root" ] && getent passwd "$SUDO_USER" >/dev/null; then
        printf '%s\n' "$SUDO_USER" >> /etc/claimtag/owner
        echo "claimtag: the vault will answer the user $SUDO_USER (set in /etc/claimtag/owner)."
    else
        echo "claimtag: no owner is set. Write your login name into /etc/claimtag/owner,"
        echo "          then run: sudo systemctl restart claimtagd"
    fi
fi
chown root:root /etc/claimtag /etc/claimtag/owner
chmod 0755 /etc/claimtag
chmod 0644 /etc/claimtag/owner

if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
    systemctl enable claimtagd.service >/dev/null 2>&1 || true
    systemctl restart claimtagd.service || true
fi
