# The part of windows.sh that runs in the container, as the user "dev" on the
# host "laptop":  windows-inside.sh browser|editor
#
# It starts a screen that nobody sees and a vault with two made-up secrets,
# and then the script that plays the person.
set -eu
export DISPLAY=:7 PATH="$HOME/.local/bin:$PATH" XDG_RUNTIME_DIR=/run/user/dev
mkdir -p "$HOME/shop" /tmp/screen
cd "$HOME/shop"

# Two fonts for everything, whatever this machine would choose.
cat >/tmp/fonts.conf <<'FONTS'
<fontconfig>
  <dir>/usr/share/fonts</dir>
  <cachedir>/tmp/fonts</cachedir>
  <alias><family>sans-serif</family><prefer><family>Noto Sans</family></prefer></alias>
  <alias><family>sans</family><prefer><family>Noto Sans</family></prefer></alias>
  <alias><family>system-ui</family><prefer><family>Noto Sans</family></prefer></alias>
  <alias><family>monospace</family><prefer><family>DejaVu Sans Mono</family></prefer></alias>
</fontconfig>
FONTS
export FONTCONFIG_FILE=/tmp/fonts.conf

# The screen's picture lies in /tmp/screen as well, and can be copied.
Xvfb "$DISPLAY" -screen 0 "$SCREEN" -dpi 96 -nocursor -fbdir /tmp/screen >/tmp/xvfb.log 2>&1 &
claimtagd --broker off >/tmp/claimtagd.log 2>&1 &
i=0
until claimtag status >/dev/null 2>&1; do
    i=$((i + 1))
    [ $i -lt 100 ] || { cat /tmp/claimtagd.log /tmp/xvfb.log; exit 1; }
    sleep 0.1
done
printf 'FAKE demo passphrase, not a real one\n' >/tmp/pass
claimtag init --passphrase-fd 3 3</tmp/pass >/dev/null
rm /tmp/pass
printf 'FAKE-payment-key-of-the-demo-shop\n' | claimtag add PAYMENT_API_KEY >/dev/null
printf 'FAKE-demo-db-password-77e1\n' | claimtag add DB_PASSWORD >/dev/null

exec node "/media/windows-$1.mjs"
