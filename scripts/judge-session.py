"""Exchange the configured judge's password for a Galla session. Capture stdout privately."""

import json
import os
import re
import sys
import urllib.error
import urllib.request

from api_samples import NoRedirect


def post(opener, url, payload, origin):
    request = urllib.request.Request(
        url, data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json", "Referer": f"{origin}/", "Origin": origin},
    )
    with opener.open(request, timeout=20) as response:
        return json.load(response)


def main():
    destination = os.environ["GALLA_API_URL"].rstrip("/")
    if destination == "https://api.galla-ai.in":
        origin = "https://galla-ai.in"
    elif re.fullmatch(r"https://api-staging\.[0-9.]+\.sslip\.io", destination):
        origin = destination.replace("api-staging.", "app-staging.", 1)
    else:
        raise ValueError("use the Galla production or staging gateway")
    key = os.environ["GALLA_FIREBASE_API_KEY"]
    if not re.fullmatch(r"[\w-]+", key, re.ASCII):
        raise ValueError("invalid Firebase browser key")
    opener = urllib.request.build_opener(NoRedirect())
    identity = post(
        opener, f"https://identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key={key}",
        {"email": os.environ["GALLA_JUDGE_EMAIL"], "password": os.environ["GALLA_JUDGE_PASSWORD"],
         "returnSecureToken": True},
        origin,
    )
    reply = post(
        opener, f"{destination}/graphql",
        {"query": "mutation($idToken:String!){signInWithPassword(idToken:$idToken){token shop{id}}}",
         "variables": {"idToken": identity["idToken"]}},
        origin,
    )
    session = reply.get("data", {}).get("signInWithPassword") if reply.get("data") else None
    if not session or not session.get("token") or not session.get("shop", {}).get("id"):
        raise RuntimeError("gateway refused the judge session")
    if destination == "https://api.galla-ai.in" and session["shop"]["id"] != "shop-c57d64faaf61":
        raise RuntimeError("gateway resolved the judge to a different shop")
    print(json.dumps({"token": session["token"], "shopId": session["shop"]["id"]}))


if __name__ == "__main__":
    try:
        main()
    except urllib.error.HTTPError as exc:
        sys.exit(f"judge session: HTTP {exc.code}")
    except (KeyError, ValueError, RuntimeError, OSError):
        sys.exit("judge session: required configuration missing or sign-in failed")
