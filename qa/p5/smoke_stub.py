"""P5 QA stub server for deploy/smoke.sh (STK cases, stdlib only).

    python3 qa/p5/smoke_stub.py SCENARIO PORTFILE [LOGFILE]

Binds 127.0.0.1:<random>, writes the port to PORTFILE, answers by scenario, appends every request
body to LOGFILE (if given). Scenarios:
  ok            google healthz, GraphQL like the real API (login token QA-P5-TOKEN-needle-41d2)
  mock          healthz reports mock=true
  nonjson       healthz 200 with a non-JSON body
  h500          healthz 500
  notoken_data  GraphQL without a token answers with data
  other_data    another shop answered with data (no FORBIDDEN)
  dues_err      customerDues of the shop answers with errors
  dues_nonlist  customerDues of the shop is not a list
  slow          every answer after 5 s
  web_bad       web: / 200 without <html, /healthz 404 (used as WEB_URL next to an `ok` API stub)
  redirect      healthz 302 to another host
"""

import json
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SCENARIO, PORTFILE = sys.argv[1], sys.argv[2]
LOG = sys.argv[3] if len(sys.argv) > 3 else None
TOKEN = "QA-P5-TOKEN-needle-41d2"


class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def send(self, code, body, ctype="application/json", extra=None):
        data = body if isinstance(body, bytes) else (json.dumps(body) if not isinstance(body, str) else body).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if SCENARIO == "slow":
            time.sleep(5)
        if self.path == "/healthz":
            if SCENARIO == "web_bad":
                return self.send(404, "not found", "text/plain")
            if SCENARIO == "mock":
                return self.send(200, {"status": "ok", "gemini": "google", "mock": True})
            if SCENARIO == "nonjson":
                return self.send(200, "ok", "text/plain")
            if SCENARIO == "h500":
                return self.send(500, "boom", "text/plain")
            if SCENARIO == "redirect":
                return self.send(302, "", "text/plain", {"Location": "http://example.invalid/healthz"})
            return self.send(200, {"status": "ok", "gemini": "google", "mock": False})
        if self.path == "/":
            if SCENARIO == "web_bad":
                return self.send(200, "hello", "text/plain")
            return self.send(200, "<!doctype html><html><body>galla</body></html>", "text/html")
        return self.send(404, "not found", "text/plain")

    def do_POST(self):
        if SCENARIO == "slow":
            time.sleep(5)
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        auth = self.headers.get("Authorization", "")
        if LOG:
            with open(LOG, "a", encoding="utf-8") as f:
                f.write(json.dumps({"auth": auth, "body": raw.decode("utf-8", "replace")}) + "\n")
        try:
            req = json.loads(raw)
        except ValueError:
            return self.send(400, {"errors": [{"message": "bad json"}]})
        q, v = req.get("query", ""), req.get("variables", {})
        if "login" in q:
            return self.send(200, {"data": {"login": {"token": TOKEN}}})
        if not auth:
            if SCENARIO == "notoken_data":
                return self.send(200, {"data": {"customerDues": []}})
            return self.send(200, {"errors": [{"message": "no", "extensions": {"code": "UNAUTHENTICATED"}}], "data": None})
        shop = v.get("shopId")
        if shop == "smoke-other-shop" and SCENARIO != "other_data":
            return self.send(200, {"errors": [{"message": "no", "extensions": {"code": "FORBIDDEN"}}], "data": None})
        if SCENARIO == "dues_err" and shop != "smoke-other-shop":
            return self.send(200, {"errors": [{"message": "x", "extensions": {"code": "INTERNAL"}}], "data": None})
        if SCENARIO == "dues_nonlist" and shop != "smoke-other-shop":
            return self.send(200, {"data": {"customerDues": {"totalDue": 1}}})
        return self.send(200, {"data": {"customerDues": [{"totalDue": 100}]}})


srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
with open(PORTFILE, "w") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
