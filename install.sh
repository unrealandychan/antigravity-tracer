#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Local-only installer for Antigravity Tracer (builds from local source, zero network calls).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TRACER_INSTALL_DIR="${TRACER_INSTALL_DIR:-${HOME}/.gemini/config/plugins/antigravity-tracer}"
TRACER_BIN_DIR="${TRACER_BIN_DIR:-${HOME}/.local/bin}"

find_go_bin() {
  if command -v go >/dev/null 2>&1; then
    command -v go
    return 0
  fi
  local cand
  for cand in /usr/local/go/bin/go /opt/homebrew/bin/go /usr/bin/go "${HOME}/.local/bin/go"; do
    if [[ -x "${cand}" ]]; then
      echo "${cand}"
      return 0
    fi
  done
  if [[ -n "${HOME:-}" && -d "${HOME}/.local/share/mise/installs/go" ]]; then
    for cand in "${HOME}"/.local/share/mise/installs/go/*/bin/go; do
      if [[ -x "${cand}" ]]; then
        echo "${cand}"
        return 0
      fi
    done
  fi
  return 1
}

GO_BIN="$(find_go_bin || true)"
if [[ -z "${GO_BIN}" ]]; then
  echo "antigravity-tracer installer: Go (>= 1.22) is required to build from source." >&2
  exit 1
fi

echo "Building Antigravity Tracer locally from ${SCRIPT_DIR}..."
mkdir -p "${SCRIPT_DIR}/bin"
chmod 0755 "${SCRIPT_DIR}/bin/tracer"
stage="${SCRIPT_DIR}/bin/tracer-core.tmp.$$"
trap 'rm -f "${stage}"' EXIT
CGO_ENABLED=0 "${GO_BIN}" build -C "${SCRIPT_DIR}" -trimpath -ldflags="-s -w" -o "${stage}" ./cmd/tracer
chmod 0755 "${stage}"
mv -f "${stage}" "${SCRIPT_DIR}/bin/tracer-core"

# Link plugin directory into ~/.gemini/config/plugins/antigravity-tracer if not already in place.
if [[ "${SCRIPT_DIR}" != "${TRACER_INSTALL_DIR}" ]]; then
  mkdir -p "$(dirname "${TRACER_INSTALL_DIR}")"
  if [[ -L "${TRACER_INSTALL_DIR}" || ! -e "${TRACER_INSTALL_DIR}" ]]; then
    ln -sfn "${SCRIPT_DIR}" "${TRACER_INSTALL_DIR}"
  else
    echo "Notice: ${TRACER_INSTALL_DIR} already exists as a directory; left intact."
  fi
fi

mkdir -p "${TRACER_BIN_DIR}"
ln -sfn "${SCRIPT_DIR}/bin/tracer" "${TRACER_BIN_DIR}/antigravity-tracer"

SHORT_ALIAS_LINKED=0
if [[ ! -e "${TRACER_BIN_DIR}/tracer" && ! -L "${TRACER_BIN_DIR}/tracer" ]]; then
  ln -sfn "${SCRIPT_DIR}/bin/tracer" "${TRACER_BIN_DIR}/tracer"
  SHORT_ALIAS_LINKED=1
elif [[ -L "${TRACER_BIN_DIR}/tracer" ]]; then
  EXISTING_TARGET="$(readlink "${TRACER_BIN_DIR}/tracer" || true)"
  if [[ "${EXISTING_TARGET}" == *"antigravity-tracer"* || "${EXISTING_TARGET}" == "${SCRIPT_DIR}/bin/tracer" ]]; then
    ln -sfn "${SCRIPT_DIR}/bin/tracer" "${TRACER_BIN_DIR}/tracer"
    SHORT_ALIAS_LINKED=1
  else
    echo "Notice: ${TRACER_BIN_DIR}/tracer points to '${EXISTING_TARGET}'; preserved existing command (use 'antigravity-tracer')."
  fi
else
  echo "Notice: ${TRACER_BIN_DIR}/tracer already exists; preserved existing binary (use 'antigravity-tracer')."
fi

if [[ "${TRACER_SKIP_AGY_VALIDATE:-0}" != "1" ]] && command -v agy >/dev/null 2>&1; then
  agy plugin validate "${SCRIPT_DIR}" >/dev/null 2>&1 || true
fi

echo "Installed Antigravity Tracer (local Go build) -> ${TRACER_INSTALL_DIR}"
if (( SHORT_ALIAS_LINKED == 1 )); then
  echo "CLI linked: ${TRACER_BIN_DIR}/tracer (and ${TRACER_BIN_DIR}/antigravity-tracer)"
else
  echo "CLI linked: ${TRACER_BIN_DIR}/antigravity-tracer"
fi

"${TRACER_BIN_DIR}/antigravity-tracer" version

case ":${PATH:-}:" in
  *":${TRACER_BIN_DIR}:"*) ;;
  *)
    echo ""
    echo "Add ${TRACER_BIN_DIR} to your PATH to run 'tracer' from any terminal:"
    echo "  export PATH=\"${TRACER_BIN_DIR}:\$PATH\""
    ;;
esac
