#!/usr/bin/env python3
"""Validate the VoxMate firmware's four configuration layers.

Checks Kconfig.projbuild, sdkconfig.defaults*, partitions/v2/*.csv and
boards/*/config.{h,json} for consistency with the upstream xiaozhi-esp32
layout and with VoxMate's OTA compatibility matcher.
"""
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
ERRORS = []


def fail(msg):
    ERRORS.append(msg)


def parse_size(s):
    s = s.strip()
    m = re.fullmatch(r"(0x[0-9a-fA-F]+|\d+)([MK])?", s)
    if not m:
        return None
    n = int(m.group(1), 16) if m.group(1).lower().startswith("0x") else int(m.group(1))
    return n * {"M": 1024 * 1024, "K": 1024, None: 1}[m.group(2)]


def check_partition_table(path, flash_mb):
    lines = [l.strip() for l in path.read_text(encoding="utf-8").splitlines()
             if l.strip() and not l.lstrip().startswith("#")]
    parts = []
    for line in lines[1:]:  # skip header
        cols = [c.strip() for c in line.split(",")]
        if len(cols) < 5:
            fail(f"{path.name}: bad row '{line}'")
            continue
        name, typ, subtype, offset, size = cols[:5]
        off = parse_size(offset) if offset else None
        sz = parse_size(size)
        if sz is None:
            fail(f"{path.name}: invalid size '{size}' for {name}")
            continue
        parts.append((name, typ, subtype, off, sz))

    ota = [p for p in parts if p[1] == "app" and p[2] in ("ota_0", "ota_1")]
    if len(ota) != 2 or {p[2] for p in ota} != {"ota_0", "ota_1"}:
        fail(f"{path.name}: needs exactly ota_0 and ota_1 app slots")
    if len({p[4] for p in ota}) != 1:
        fail(f"{path.name}: OTA slots must have equal size")
    for name, typ, subtype, off, sz in parts:
        if off is not None and off % 0x10000 != 0 and name not in ("nvs", "otadata", "phy_init"):
            fail(f"{path.name}: {name} offset 0x{off:x} not 64K aligned")
    # Resolve implied offsets and check for overlap / flash bounds.
    cursor = 0
    limit = flash_mb * 1024 * 1024
    for name, typ, subtype, off, sz in parts:
        start = off if off is not None else cursor
        if start < cursor:
            fail(f"{path.name}: {name} overlaps previous partition")
        if start + sz > limit:
            fail(f"{path.name}: {name} exceeds {flash_mb}MB flash")
        cursor = start + sz
    return ota[0][4] if len(ota) == 2 else 0


def check_kernel():
    kconfig = (ROOT / "main/Kconfig.projbuild").read_text(encoding="utf-8")
    m = re.search(r'config OTA_URL\s+string[^\n]*\n\s+default "([^"]+)"', kconfig)
    if not m:
        fail("Kconfig.projbuild: missing CONFIG_OTA_URL default")
    elif not m.group(1).endswith("/xiaozhi/ota/"):
        fail(f"Kconfig.projbuild: OTA_URL must point at /xiaozhi/ota/, got {m.group(1)}")
    for key in ("LANGUAGE_CODE", "BOARD_TYPE", "BOARD_NAME",
                "VOXMATE_ENABLE_MCP", "VOXMATE_USE_SERVER_AEC"):
        if f"config {key}" not in kconfig:
            fail(f"Kconfig.projbuild: missing {key}")


def check_sdkconfig():
    defaults = (ROOT / "sdkconfig.defaults").read_text(encoding="utf-8")
    for line in defaults.splitlines():
        m = re.match(r'CONFIG_PARTITION_TABLE_CUSTOM_FILENAME="([^"]+)"', line)
        if m and not (ROOT / m.group(1)).is_file():
            fail(f"sdkconfig.defaults: missing partition table {m.group(1)}")
    for path in sorted((ROOT).glob("sdkconfig.defaults.*")):
        text = path.read_text(encoding="utf-8")
        m = re.search(r'CONFIG_PARTITION_TABLE_CUSTOM_FILENAME="([^"]+)"', text)
        if m and not (ROOT / m.group(1)).is_file():
            fail(f"{path.name}: missing partition table {m.group(1)}")


def check_boards():
    for cfg in sorted((ROOT / "boards").glob("*/config.json")):
        try:
            data = json.loads(cfg.read_text(encoding="utf-8"))
        except json.JSONDecodeError as exc:
            fail(f"{cfg}: invalid JSON: {exc}")
            continue
        for key in ("manufacturer", "type", "target", "builds"):
            if key not in data:
                fail(f"{cfg}: missing board field '{key}'")
        for build in data.get("builds", []):
            for item in build.get("sdkconfig_append", []):
                m = re.match(r'CONFIG_PARTITION_TABLE_CUSTOM_FILENAME="([^"]+)"', item)
                if m and not (ROOT / m.group(1)).is_file():
                    fail(f"{cfg}: missing partition table {m.group(1)}")
        hdr = cfg.parent / "config.h"
        if not hdr.is_file():
            fail(f"{cfg}: missing config.h")
            continue
        pins = re.findall(r"#define\s+(\w+)\s+GPIO_NUM_(\d+)", hdr.read_text(encoding="utf-8"))
        seen = {}
        for macro, pin in pins:
            if pin in seen:
                fail(f"{hdr.name}: GPIO_NUM_{pin} used by both {seen[pin]} and {macro}")
            seen[pin] = macro


def main():
    check_kernel()
    check_sdkconfig()
    check_boards()
    sizes = {}
    for flash_mb, csv in [(16, "16m.csv"), (8, "8m.csv"), (4, "4m.csv")]:
        p = ROOT / "partitions" / "v2" / csv
        if not p.is_file():
            fail(f"missing {p}")
        else:
            sizes[csv] = check_partition_table(p, flash_mb)
    if sizes.get("16m.csv") != 4128768:
        fail("16m.csv OTA slot size should be 4128768 bytes (0x3f0000)")
    cmake = (ROOT / "main" / "CMakeLists.txt").read_text(encoding="utf-8")
    for src in sorted((ROOT / "main").glob("*.cc")):
        if f'"{src.name}"' not in cmake:
            fail(f"main/CMakeLists.txt: missing source {src.name}")
    if ERRORS:
        for e in ERRORS:
            print("FAIL:", e)
        return 1
    print(f"CONFIG_OK (OTA slots: {sizes})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
