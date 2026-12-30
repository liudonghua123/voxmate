#!/usr/bin/env bash
# Host-side syntax check of the ESP-IDF firmware sources.
# This does NOT replace `idf.py build` (which requires ESP-IDF + xtensa/riscv
# toolchains), but catches C++ syntax/type errors without hardware toolchains.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if command -v clang++ >/dev/null 2>&1; then
    CXX="$(command -v clang++)"
elif [ -x "/c/Program Files/LLVM/bin/clang++.exe" ]; then
    CXX="/c/Program Files/LLVM/bin/clang++.exe"
else
    echo "clang++ not found; install LLVM or set CXX" >&2
    exit 1
fi

python3 tools/gen_stubs.py >/dev/null

FLAGS=(
    -std=c++17 -fsyntax-only
    -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable -Wno-deprecated-declarations
    -I host_stubs -I main -I boards/voxmate-devkit
    -DCONFIG_VOXMATE_ENABLE_MCP
)
for src in main/*.cc; do
    echo "[check] $src"
    "$CXX" "${FLAGS[@]}" "$src"
done
echo "SYNTAX_OK"
