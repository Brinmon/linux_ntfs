#!/usr/bin/env bash
# End-to-end demo: create a small NTFS image, mount with ntfs-3g,
# write files with HIDDEN+SYSTEM via the Go winattr tool, remount, verify.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORKDIR="${WORKDIR:-$ROOT/.demo-ntfs}"
IMG="$WORKDIR/disk.img"
MNT="$WORKDIR/mnt"
BIN="$ROOT/bin/winattr"

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing dependency: $1" >&2
    exit 1
  }
}

need ntfs-3g
need go
if ! command -v mkfs.ntfs >/dev/null 2>&1 && ! command -v mkntfs >/dev/null 2>&1; then
  echo "missing dependency: mkfs.ntfs/mkntfs" >&2
  exit 1
fi

echo "==> build winattr"
mkdir -p "$ROOT/bin"
(cd "$ROOT" && go build -o "$BIN" ./cmd/winattr)

echo "==> prepare NTFS image at $IMG"
rm -rf "$WORKDIR"
mkdir -p "$MNT"
dd if=/dev/zero of="$IMG" bs=1M count=32 status=none
if command -v mkfs.ntfs >/dev/null 2>&1; then
  mkfs.ntfs -F -L WINATTR "$IMG" >/dev/null
else
  mkntfs -F -L WINATTR "$IMG" >/dev/null
fi

cleanup() {
  if mountpoint -q "$MNT" 2>/dev/null; then
    umount "$MNT" 2>/dev/null || fusermount -u "$MNT" 2>/dev/null || true
  fi
}
trap cleanup EXIT

echo "==> mount with ntfs-3g"
ntfs-3g -o uid="$(id -u)",gid="$(id -g)",umask=022 "$IMG" "$MNT"

echo "==> create files"
"$BIN" create --hidden --system -c "hidden+system payload"$'\n' "$MNT/secret.dll"
"$BIN" create -c "normal payload"$'\n' "$MNT/normal.txt"
"$BIN" create --hidden -c "hidden only"$'\n' "$MNT/only_hidden.txt"

echo
echo "==> attributes while mounted"
for f in secret.dll normal.txt only_hidden.txt; do
  echo "--- $f"
  "$BIN" get "$MNT/$f"
done

echo
echo "==> remount read-only and re-check persistence"
cleanup
ntfs-3g -o uid="$(id -u)",gid="$(id -g)",umask=022,ro "$IMG" "$MNT"

fail=0
check() {
  local file="$1" expect="$2"
  local out flags
  out="$("$BIN" get "$MNT/$file")"
  flags="$(echo "$out" | awk '/^flags /{print $2}')"
  echo "check $file: flags=$flags (expect contains $expect)"
  case "$flags" in
    *$expect*) ;;
    *)
      echo "FAIL: $file flags=$flags missing $expect" >&2
      echo "$out" >&2
      fail=1
      ;;
  esac
}

check secret.dll H
check secret.dll S
check only_hidden.txt H
norm="$("$BIN" get "$MNT/normal.txt" | awk '/^flags /{print $2}')"
echo "check normal.txt: flags=$norm (expect no H/S)"
if [[ "$norm" == *H* || "$norm" == *S* ]]; then
  echo "FAIL: normal.txt unexpectedly hidden/system" >&2
  fail=1
fi

echo
if [[ "$fail" -eq 0 ]]; then
  echo "OK: NTFS DOS attributes persisted across remount."
  echo
  echo "Image left at: $IMG"
  echo "On Windows after attaching the volume:"
  echo "  attrib X:\\secret.dll   # expect H S A"
else
  echo "DEMO FAILED" >&2
  exit 1
fi
