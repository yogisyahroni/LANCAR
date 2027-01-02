#!/usr/bin/env python3
"""LOCAL STUB provider for local-only capacity profiling.

This server exists only to keep local k6 load runs away from real providers
(TomTom routing etc). It returns deterministic fake JSON and never makes
outbound network calls. Do not use it as production or provider-contract proof.
Bind address defaults to loopback only.
"""
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = os.environ.get("STUB_HOST", "127.0.0.1")
PORT = int(os.environ.get("STUB_PORT", "18096"))

ROUTE_RESPONSE = {
    "routes": [
        {
            "summary": {
                "lengthInMeters": 5200,
                "travelTimeInSeconds": 900,
                "trafficDelayInSeconds": 60,
            }
        }
    ]
}


class StubHandler(BaseHTTPRequestHandler):
    # HTTP/1.1 + Content-Length keeps connections alive so the load reflects
    # gateway/app work instead of a fresh TCP dial per request.
    protocol_version = "HTTP/1.1"

    def _send_json(self, status, payload):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path.startswith("/health"):
            self._send_json(200, {"status": "ok", "stub": True})
            return
        if self.path.startswith("/routing/") and "/calculateRoute/" in self.path:
            self._send_json(200, ROUTE_RESPONSE)
            return
        self._send_json(404, {"error": "stub route not found"})

    def log_message(self, fmt, *args):
        return


class StubServer(ThreadingHTTPServer):
    # Local load runs open many concurrent sockets; the stdlib default
    # backlog of 5 causes artificial connection refused errors.
    daemon_threads = True
    allow_reuse_address = True
    request_queue_size = 128


if __name__ == "__main__":
    server = StubServer((HOST, PORT), StubHandler)
    print(f"LOCAL STUB provider listening on http://{HOST}:{PORT}", flush=True)
    server.serve_forever()
