#!/usr/bin/env python3
"""VoxMate development device client.

Simulates an ESP32-class device against a VoxMate server:
  1. POST /xiaozhi/ota/            -> bootstrap + activation code
  2. poll /xiaozhi/ota/activate    -> wait until bound in the console
  3. open /xiaozhi/v1/ WebSocket   -> hello, report MCP tools
  4. serve incoming tools/call     -> two fake device tools
  5. print every server message    -> stt/tts/notify/alert/system/...

Usage:
    pip install websockets requests
    python dev_client.py --server http://localhost:8080

Bind the printed 6-digit code in the console (设备 -> 绑定设备).
"""

import argparse
import asyncio
import json
import uuid

import requests
import websockets


def ota(server, device_id, client_id, board="dev-python"):
    headers = {
        "Content-Type": "application/json",
        "Device-Id": device_id,
        "Client-Id": client_id,
        "User-Agent": f"{board}/1.0.0",
        "Activation-Version": "1",
    }
    body = {
        "version": 2,
        "mac_address": device_id,
        "uuid": client_id,
        "application": {"name": "voxmate-dev", "version": "1.0.0"},
        "board": {"type": board, "name": board},
    }
    r = requests.post(f"{server}/xiaozhi/ota/", headers=headers, json=body, timeout=10)
    r.raise_for_status()
    return r.json()


def wait_activation(server, device_id, client_id):
    headers = {"Device-Id": device_id, "Client-Id": client_id}
    while True:
        r = requests.post(f"{server}/xiaozhi/ota/activate", headers=headers, json={}, timeout=10)
        if r.status_code == 200:
            print("[dev] activated!")
            return
        print("[dev] waiting for binding ... (enter the code in the console)")
        import time

        time.sleep(3)


TOOLS = [
    {
        "name": "self.led.set",
        "description": "Set the RGB LED color",
        "inputSchema": {
            "type": "object",
            "properties": {"r": {"type": "integer"}, "g": {"type": "integer"}, "b": {"type": "integer"}},
        },
    },
    {
        "name": "self.buzzer.beep",
        "description": "Beep the buzzer",
        "inputSchema": {"type": "object", "properties": {"ms": {"type": "integer"}}},
    },
]


async def run_ws(ws_url, token, device_id, client_id):
    headers = {
        "Authorization": f"Bearer {token}",
        "Device-Id": device_id,
        "Client-Id": client_id,
        "Protocol-Version": "1",
    }
    async with websockets.connect(ws_url, additional_headers=headers) as ws:
        session_id = ""
        await ws.send(json.dumps({
            "type": "hello",
            "version": 1,
            "features": {"mcp": True},
            "transport": "websocket",
            "audio_params": {"format": "opus", "sample_rate": 16000, "channels": 1, "frame_duration": 60},
        }))
        print("[dev] hello sent")

        async for raw in ws:
            if isinstance(raw, bytes):
                print(f"[server] audio frame: {len(raw)} bytes")
                continue
            msg = json.loads(raw)
            t = msg.get("type")
            if t == "hello":
                session_id = msg.get("session_id", "")
                print(f"[server] hello, session={session_id}")
            elif t == "mcp":
                payload = msg["payload"]
                method = payload.get("method")
                if method == "tools/list":
                    await ws.send(json.dumps({
                        "type": "mcp",
                        "session_id": session_id,
                        "payload": {
                            "jsonrpc": "2.0",
                            "id": payload["id"],
                            "result": {"tools": TOOLS},
                        },
                    }))
                    print("[dev] tools/list answered")
                elif method == "tools/call":
                    name = payload["params"]["name"]
                    args = payload["params"].get("arguments", {})
                    print(f"[dev] tools/call {name} {args}")
                    await ws.send(json.dumps({
                        "type": "mcp",
                        "session_id": session_id,
                        "payload": {
                            "jsonrpc": "2.0",
                            "id": payload["id"],
                            "result": {
                                "content": [{"type": "text", "text": "true"}],
                                "isError": False,
                            },
                        },
                    }))
            else:
                print(f"[server] {json.dumps(msg, ensure_ascii=False)}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--server", default="http://localhost:8080")
    ap.add_argument("--device-id", default="02:00:00:de:ad:01")
    ap.add_argument("--client-id", default=str(uuid.uuid4()))
    args = ap.parse_args()

    cfg = ota(args.server, args.device_id, args.client_id)
    act = cfg.get("activation")
    if act:
        print(f"[dev] activation code: {act['code']}  (bind it in the console)")
        wait_activation(args.server, args.device_id, args.client_id)
        cfg = ota(args.server, args.device_id, args.client_id)

    ws_cfg = cfg["websocket"]
    print(f"[dev] connecting {ws_cfg['url']}")
    asyncio.run(run_ws(ws_cfg["url"], ws_cfg["token"], args.device_id, args.client_id))


if __name__ == "__main__":
    main()
