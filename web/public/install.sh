#!/bin/sh
# Installs the `tunnel` CLI on Linux, macOS, FreeBSD and Android (Termux).
#
#   curl -fsSL https://mytunnel.vercel.app/install.sh | sh
#
# Optional environment:
#   TUNNEL_VERSION      release tag to install (default: latest)
#   TUNNEL_INSTALL_DIR  where to put the binary
#   TUNNEL_REPO         GitHub repo to download from (default: humairaambreen/tunnel)

set -eu

REPO="${TUNNEL_REPO:-humairaambreen/tunnel}"
VERSION="${TUNNEL_VERSION:-latest}"

say()  { printf '  %s\n' "$*"; }
die()  { printf '  error: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

detect_os() {
  case "$(uname -s)" in
    Linux)   echo linux ;;
    Darwin)  echo darwin ;;
    FreeBSD) echo freebsd ;;
    MINGW*|MSYS*|CYGWIN*) die "on Windows use PowerShell instead: irm ${SITE:-https://mytunnel.vercel.app}/install.ps1 | iex" ;;
    *) die "unsupported OS: $(uname -s)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    armv7*|armv6*|arm) echo arm ;;
    i386|i686)     echo 386 ;;
    *) die "unsupported CPU: $(uname -m)" ;;
  esac
}

fetch() { # fetch <url> <file>
  if have curl; then curl -fsSL "$1" -o "$2"
  elif have wget; then wget -qO "$2" "$1"
  else die "need curl or wget"; fi
}

sha256_of() {
  if have sha256sum; then sha256sum "$1" | cut -d' ' -f1
  elif have shasum; then shasum -a 256 "$1" | cut -d' ' -f1
  else echo ""; fi
}

pick_dir() {
  if [ -n "${TUNNEL_INSTALL_DIR:-}" ]; then echo "$TUNNEL_INSTALL_DIR"; return; fi
  if [ -n "${PREFIX:-}" ] && [ -d "$PREFIX/bin" ] && [ -w "$PREFIX/bin" ]; then echo "$PREFIX/bin"; return; fi # Termux
  if [ -w /usr/local/bin ]; then echo /usr/local/bin; return; fi
  echo "$HOME/.local/bin"
}

add_to_path() { # add_to_path <dir>
  case ":$PATH:" in *":$1:"*) return ;; esac
  line="export PATH=\"$1:\$PATH\""
  for rc in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.profile"; do
    [ -f "$rc" ] || continue
    grep -qsF "$1" "$rc" || printf '\n# added by tunnel installer\n%s\n' "$line" >> "$rc"
  done
  [ -f "$HOME/.profile" ] || printf '%s\n' "$line" >> "$HOME/.profile"
  say "added $1 to your PATH. Open a new terminal (or run: $line)"
}

main() {
  os=$(detect_os); arch=$(detect_arch)
  asset="tunnel_${os}_${arch}.tar.gz"
  if [ "$VERSION" = latest ]; then base="https://github.com/$REPO/releases/latest/download"
  else base="https://github.com/$REPO/releases/download/$VERSION"; fi

  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  say "downloading $asset"
  fetch "$base/$asset" "$tmp/$asset" || die "download failed. Is there a release for $os/$arch at github.com/$REPO?"

  if fetch "$base/checksums.txt" "$tmp/checksums.txt" 2>/dev/null; then
    want=$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)
    got=$(sha256_of "$tmp/$asset")
    if [ -n "$want" ] && [ -n "$got" ] && [ "$want" != "$got" ]; then die "checksum mismatch, refusing to install"; fi
  fi

  tar -xzf "$tmp/$asset" -C "$tmp"
  dir=$(pick_dir); mkdir -p "$dir"
  install -m 755 "$tmp/tunnel" "$dir/tunnel" 2>/dev/null || { cp "$tmp/tunnel" "$dir/tunnel" && chmod 755 "$dir/tunnel"; }

  say "installed $dir/tunnel"
  add_to_path "$dir"
  say "done. Try:  tunnel 3000"
}

main "$@"
