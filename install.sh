#!/bin/sh
# Installs or updates apish on Linux and macOS:
#
#   curl -fsSL https://raw.githubusercontent.com/PsydoV2/Apish/main/install.sh | sh
#
# Optional environment variables:
#   APISH_VERSION      version to install, e.g. 0.1.0 (default: latest)
#   APISH_INSTALL_DIR  target directory (default: ~/.local/bin)
set -eu

fail() {
  echo "error: $*" >&2
  exit 1
}

# Everything is in a function, so that a partial download does not run.
main() {
  releases="https://github.com/PsydoV2/Apish/releases"
  dir="${APISH_INSTALL_DIR:-$HOME/.local/bin}"

  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "unsupported system, see $releases" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "unsupported architecture $(uname -m)" ;;
  esac

  if [ -n "${APISH_VERSION:-}" ]; then
    base="$releases/download/v${APISH_VERSION#v}"
  else
    base="$releases/latest/download"
  fi

  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT

  # The checksum file also tells the name, and thereby the version, of the archive.
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || fail "release not found at $base"
  line="$(grep "_${os}_${arch}\.tar\.gz\$" "$tmp/checksums.txt")" || fail "no build for $os/$arch"
  want="${line%% *}"
  file="${line##* }"

  echo "Downloading $file ..."
  curl -fsSL "$base/$file" -o "$tmp/$file" || fail "download failed"
  if command -v sha256sum >/dev/null; then
    got="$(sha256sum "$tmp/$file")"
  else
    got="$(shasum -a 256 "$tmp/$file")"
  fi
  [ "${got%% *}" = "$want" ] || fail "checksum of $file does not match"

  tar -xzf "$tmp/$file" -C "$tmp" apish
  mkdir -p "$dir"
  # Moving instead of overwriting also works while apish is running.
  chmod 755 "$tmp/apish"
  mv "$tmp/apish" "$dir/apish.new"
  mv "$dir/apish.new" "$dir/apish"

  echo "Installed to $dir/apish"
  case ":$PATH:" in
    *":$dir:"*) echo "Run: apish" ;;
    *) echo "Add it to your PATH: export PATH=\"$dir:\$PATH\"" ;;
  esac
}

main
