#!/usr/bin/env python3
"""Compile the firmware's portable payload code and contract-test it against
a live VoxMate server (default http://localhost:8080).

Requires clang++ (or CXX) and a running `voxmate` server.
"""
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
SERVER = os.environ.get("VOXMATE_TEST_URL", "http://localhost:8080").rstrip("/")


def find_cxx():
    if os.environ.get("CXX"):
        return os.environ["CXX"]
    for candidate in (shutil.which("clang++"),
                      r"C:\Program Files\LLVM\bin\clang++.exe",
                      "/usr/bin/clang++"):
        if candidate and (os.path.isabs(candidate) or shutil.which(candidate)):
            return candidate
    raise RuntimeError("clang++ not found")


def generate():
    with tempfile.TemporaryDirectory() as tmp:
        exe = pathlib.Path(tmp) / "contract"
        cmd = [
            find_cxx(), "-std=c++17", "-O0", "-DCONFIG_VOXMATE_ENABLE_MCP",
            "-I", str(ROOT / "host_stubs"),
            "-I", str(ROOT / "main"),
            str(ROOT / "tools" / "ota_contract_test.cc"),
            str(ROOT / "main" / "ota_payload.cc"),
            str(ROOT / "main" / "mcp_tools.cc"),
            "-o", str(exe),
        ]
        subprocess.run(cmd, check=True, capture_output=True, text=True)
        out = subprocess.run([str(exe)], check=True, capture_output=True, text=True).stdout
    return dict(line.split("\t", 1) for line in out.strip().splitlines() if "\t" in line)


def post_json(path, body, headers):
    req = urllib.request.Request(
        SERVER + path,
        data=json.dumps(body).encode("utf-8"),
        headers={**headers, "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read().decode("utf-8") or "{}")


def main():
    data = generate()
    body = json.loads(data["ota_request"])
    hello = json.loads(data["hello"])
    caps = json.loads(data["capabilities"])
    tools = json.loads(data["tools_list"])["result"]["tools"]
    headers = {
        "Device-Id": body["mac_address"],
        "Client-Id": body["uuid"],
        "User-Agent": f'{body["board"]["type"]}/{body["application"]["version"]}',
        "Accept-Language": body["language"],
        "Activation-Version": "1",
    }
    # Upstream v2 layout and capability bits.
    for key in ("version", "language", "flash_size", "minimum_free_heap_size",
                "mac_address", "uuid", "chip_model_name", "chip_info",
                "application", "partition_table", "ota", "board", "protocol"):
        assert key in body, f"OTA request missing {key}"
    assert body["version"] == 2
    assert body["application"]["elf_sha256"] == "a" * 64
    assert len(body["partition_table"]) == 6
    assert caps == body["protocol"]["features"]
    assert caps["mcp"] is True and caps["mcp_20260728"] is True
    assert caps["udp_probe"] is False
    assert hello["features"] == caps
    assert hello["audio_params"]["sample_rate"] == 16000
    assert json.loads(data["activation_v1"]) == {}
    v2 = json.loads(data["activation_v2"])
    assert v2["algorithm"] == "hmac-sha256" and len(v2["hmac"]) == 64
    assert len(tools) == 8 and tools[0]["name"] == "self.led.set_state"
    assert json.loads(data["call_volume"])["result"]["volume"] == 42
    assert json.loads(data["call_gpio_read"])["result"]["level"] is True
    assert "error" in json.loads(data["call_unknown"])
    assert data["version_2.0.0_1.0.0"] == "true"
    assert data["version_1.0.0_2.0.0"] == "false"
    # VoxMate server pads missing components with zero (server/internal/ota/ota.go).
    assert data["version_2.5.4.0_2.5.4"] == "false"

    status, resp = post_json("/xiaozhi/ota/", body, headers)
    assert status == 200, f"OTA query: HTTP {status} {resp}"
    assert "mqtt" not in resp, "VoxMate must omit mqtt"
    assert "websocket" in resp and resp["websocket"]["url"].startswith("ws://")
    assert resp["websocket"]["token"]
    assert "server_time" in resp and "timestamp" in resp["server_time"]
    assert "firmware" in resp
    print("OTA response:", json.dumps({k: resp[k] for k in ("websocket", "firmware", "server_time")},
                                      ensure_ascii=False)[:400])

    act_status, act_resp = post_json("/xiaozhi/ota/activate", {}, headers)
    assert act_status in (200, 202), f"activate: HTTP {act_status} {act_resp}"
    print("Activate:", act_status, act_resp)

    s, dev = post_json("/api/v1/firmware", {}, headers)  # unauthenticated -> 401
    assert s == 401, f"admin API must require JWT, got {s}"
    print("CONTRACT_OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
