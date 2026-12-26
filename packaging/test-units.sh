#!/bin/sh
# Starts the packaged services under a real systemd, in a throwaway container:
# the vault (claimtagd.service) and the file-open guard
# (claimtag-guard.service), each with every hardening line of its unit in
# force. Nothing is installed on this machine; the container is deleted.
#
#   packaging/test-units.sh [PACKAGE.deb]
#   CLAIMTAG_TEST_REAL_TPM=1 packaging/test-units.sh    also binds a vault to this machine's security chip
#
# Needs Docker, a user who may start privileged containers, Go (for a small
# helper, packaging/brokerprobe), and network access the first time, to
# build a small image with systemd in it.
#
# The container is privileged, because systemd needs to manage its own
# control groups and the guard needs to be asked by the kernel. So that
# nothing in it can change this machine's kernel settings, /proc/sys and /sys
# are made read-only before systemd starts, and the units that would touch
# devices, modules or consoles are masked in the image.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
deb=${1:-$(ls "$here"/../dist/claimtag_*_amd64.deb | head -1)}
IMAGE=claimtag-systemd:local

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "building $IMAGE"
  docker build -q -t "$IMAGE" - <<'DOCKERFILE'
FROM ubuntu:24.04
RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends systemd systemd-sysv \
 && rm -rf /var/lib/apt/lists/* \
 && rm -f /usr/lib/sysctl.d/* /etc/sysctl.d/* /usr/lib/modules-load.d/* /etc/modules-load.d/* /usr/lib/binfmt.d/* \
 && systemctl mask systemd-sysctl.service systemd-modules-load.service systemd-binfmt.service \
      systemd-udevd.service systemd-udev-trigger.service systemd-udevd-kernel.socket systemd-udevd-control.socket \
      systemd-logind.service getty.target console-getty.service systemd-firstboot.service \
      systemd-remount-fs.service systemd-random-seed.service systemd-journald-audit.socket \
      sys-kernel-debug.mount sys-kernel-tracing.mount sys-kernel-config.mount sys-fs-fuse-connections.mount dev-hugepages.mount \
      e2scrub_all.timer fstrim.timer apt-daily.timer apt-daily-upgrade.timer dpkg-db-backup.timer systemd-tmpfiles-clean.timer \
 && systemctl set-default multi-user.target \
 && printf '[Journal]\nReadKMsg=no\nAudit=no\nForwardToKMsg=no\n' > /etc/systemd/journald.conf \
 && printf '%s\n' '#!/bin/sh' \
      '# This machine'"'"'s kernel settings are not ours to change: read-only before anything else runs.' \
      'mount --bind /proc/sys /proc/sys && mount -o remount,ro,bind /proc/sys || exit 1' \
      'mount -o remount,ro,bind /sys || exit 1' \
      'exec /sbin/init --log-target=console --log-level=notice' > /usr/local/sbin/boot \
 && chmod 755 /usr/local/sbin/boot
STOPSIGNAL SIGRTMIN+3
DOCKERFILE
fi

# A stand-in API and a client for it: the container has neither curl nor a
# script language, and the broker is to be used through the packaged service.
probe=$(mktemp -d)
(cd "$here/.." && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$probe/brokerprobe" ./packaging/brokerprobe) \
  || { echo "the helper packaging/brokerprobe did not build (Go is needed)"; rm -r "$probe"; exit 1; }
chmod 755 "$probe"

name="claimtag-unittest-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -r "$probe"' EXIT
docker run -d -t --name "$name" --privileged --cgroupns=private --network=none -e container=docker \
    --tmpfs /run --tmpfs /run/lock --tmpfs /tmp \
    -v "$(realpath "$deb")":/pkg/claimtag.deb:ro \
    -v "$probe":/probe:ro \
    -v "$here/test-units-inner.sh":/test.sh:ro \
    "$IMAGE" /usr/local/sbin/boot >/dev/null

# Wait until systemd has started what it starts.
i=0
until state=$(docker exec "$name" systemctl is-system-running 2>/dev/null) && [ "$state" = running ] || [ "$state" = degraded ]; do
  i=$((i+1))
  if [ $i -gt 60 ]; then echo "systemd did not come up: ${state:-no answer}"; docker logs "$name" 2>&1 | tail -20; exit 1; fi
  sleep 1
done
echo "systemd is up ($state): $(docker exec "$name" systemctl --version | head -1)"
# Asked without writing: may root in there change a kernel setting?
if docker exec "$name" test -w /proc/sys/kernel/core_uses_pid || docker exec "$name" test -w /sys/kernel/mm; then
  echo "the container could write this machine's kernel settings: stopping"; exit 1
fi
# CLAIMTAG_TEST_REAL_TPM=1 lets the vault service in the container use this
# machine's own security chip for one run of what it does when everything is
# right: bind, unlock, release. Nothing is stored in the chip and no wrong
# authorization is offered. Without it the chip is not opened.
docker exec -e CLAIMTAG_TEST_REAL_TPM="${CLAIMTAG_TEST_REAL_TPM:-}" "$name" sh /test.sh
