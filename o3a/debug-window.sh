#!/bin/bash
# Start o3a under a headless Delve in a NEW Windows Terminal window, so VS Code
# can attach to it (launch config "o3a (new window)"). WSL only.
#
#   ./debug-window.sh [o3a args...]     open the window, return once Delve is listening
#   ./debug-window.sh --serve [args]    (internal) what runs inside the new window
set -euo pipefail

PORT="${O3A_DLV_PORT:-2345}"
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export PATH="$PATH:/snap/bin:/usr/local/go/bin:$HOME/go/bin"

if [[ "${1:-}" == "--serve" ]]; then
    shift
    cd "$DIR"
    echo "Building o3a and waiting for the VS Code debugger on 127.0.0.1:${PORT}..."
    dlv debug --headless --listen="127.0.0.1:${PORT}" --api-version=2 . -- "$@" || {
        echo
        read -r -p "dlv exited with an error - press enter to close"
    }
    exit 0
fi

command -v wt.exe >/dev/null || { echo "ERROR: wt.exe (Windows Terminal) not found" >&2; exit 1; }
if nc -z 127.0.0.1 "$PORT" 2>/dev/null; then
    echo "ERROR: port ${PORT} is already in use (an earlier debug session still running?)" >&2
    exit 1
fi

wt.exe -w new --title o3a wsl.exe -d "$WSL_DISTRO_NAME" -- "$DIR/debug-window.sh" --serve "$@"

for _ in $(seq 1 300); do   # up to 60s: includes the build
    if nc -z 127.0.0.1 "$PORT" 2>/dev/null; then
        echo "Delve is listening on 127.0.0.1:${PORT}"
        exit 0
    fi
    sleep 0.2
done
echo "ERROR: Delve did not start listening on port ${PORT}" >&2
exit 1
