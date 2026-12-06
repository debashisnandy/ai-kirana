"""Upload audio and prepare the judge demo using the public v4 gateway."""
import argparse
import datetime as dt
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import unicodedata
import urllib.error
import urllib.parse
import urllib.request
import wave
from pathlib import Path
from zoneinfo import ZoneInfo

SAMPLES = Path(__file__).resolve().parents[1] / "audio-sample"
IST = ZoneInfo("Asia/Kolkata")
CODECS = {".mp3": "audio/mpeg", ".wav": "audio/wav", ".webm": "audio/webm", ".ogg": "audio/ogg"}
PROCESS_FIELDS = "id state stage processedChunks totalChunks message"
KHATA_FIELDS = (
    "id sessionId customer { id name } spokenName type amount dueHint excerpt "
    "confidence needsReview confirmed reviewReasons"
)


class ApiFailure(RuntimeError):
    """An operator-facing failure with the endpoint and response code only."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    """Keep the bearer header and signed URL confined to their original hosts."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Gateway:
    """One owner session. Tokens and signed URLs are kept inside this process."""

    def __init__(self, url, token, shop):
        if not re.fullmatch(r"https?://[A-Za-z0-9.-]+(?::[0-9]{1,5})?/?", url) or not token:
            raise ValueError("set GALLA_API_URL and GALLA_TOKEN")
        if not re.fullmatch(r"[A-Za-z0-9_-]{1,64}", shop):
            raise ValueError("set GALLA_SHOP_ID to the owner's shop ID")
        self.base = url.rstrip("/")
        self.auth = {"Authorization": f"Bearer {token}", "Content-Type": "application/json"}
        self.shop = shop
        self.opener = urllib.request.build_opener(NoRedirect())

    @staticmethod
    def from_env():
        return Gateway(*(os.environ.get(k, "") for k in ("GALLA_API_URL", "GALLA_TOKEN", "GALLA_SHOP_ID")))

    def request(self, step, method, url, body, headers, acceptable, retry=False):
        attempts = 3 if retry else 1
        for attempt in range(attempts):
            try:
                req = urllib.request.Request(url, data=body, headers=headers, method=method)
                with self.opener.open(req, timeout=45) as response:
                    if response.status not in acceptable:
                        raise ApiFailure(f"{step}: unexpected HTTP {response.status}")
                    return response.status, None if step == "PUT audio" else json.load(response)
            except urllib.error.HTTPError as error:
                if attempt == attempts - 1 or error.code not in (408, 429) and error.code < 500:
                    raise ApiFailure(f"{step}: HTTP {error.code}") from None
            except (OSError, TimeoutError, urllib.error.URLError):
                if attempt == attempts - 1:
                    raise ApiFailure(f"{step}: connection failed") from None
            except (ValueError, TypeError):
                raise ApiFailure(f"{step}: malformed response") from None
            time.sleep(2 ** attempt)
        raise AssertionError("request must return or raise")

    def call(self, field, query, variables):
        _, reply = self.request(field, "POST", f"{self.base}/graphql",
                                json.dumps({"query": query, "variables": variables}).encode(), self.auth, (200,))
        if isinstance(reply, dict) and isinstance(reply.get("data"), dict) and not reply.get("errors"):
            if field in reply["data"]:
                return reply["data"][field]
        errors = reply.get("errors") if isinstance(reply, dict) else None
        code = errors[0].get("extensions", {}).get("code") if errors else None
        code = code if isinstance(code, str) and re.fullmatch("[A-Z_]{3,40}", code) else "invalid response"
        raise ApiFailure(f"{field}: {code}")

    def device(self, label):
        args = {"shopId": self.shop}
        devices = self.call("devices", "query($shopId:ID!){devices(shopId:$shopId){id label}}", args)
        found = next((d for d in devices if d["id"] == label or d["label"] == label), None)
        if found:
            return found["id"]
        return self.call("registerDevice",
                         "mutation($shopId:ID!,$label:String!){registerDevice(shopId:$shopId,label:$label){id}}",
                         {**args, "label": label})["id"]

    def upload(self, path, device, seq, when):
        codec = CODECS.get(path.suffix.lower())
        if not codec or not path.is_file():
            raise ValueError(f"unsupported or missing audio file: {path.name}")
        data = path.read_bytes()
        checksum = hashlib.sha256(data).hexdigest()
        duration, rate = audio_metadata(path, len(data))
        payload = {
            "shopId": self.shop, "deviceId": device, "chunkSeq": seq,
            "clientChunkId": f"sample-{when:%Y%m%dT%H%M%S}-{seq}-{checksum[:12]}",
            "startedAt": when.isoformat(), "durationSec": duration, "sampleRate": rate,
            "codec": codec, "checksum": checksum, "sizeBytes": len(data),
        }
        status, intent = self.request("create upload", "POST", f"{self.base}/v1/uploads",
                                      json.dumps(payload).encode(), self.auth, (200, 201))
        if status == 200 and intent.get("duplicate") is True and intent.get("chunkId"):
            return intent["chunkId"]
        url = urllib.parse.urlsplit(intent.get("url", ""))
        if (status != 201 or intent.get("method") != "PUT" or not intent.get("uploadId")
                or url.scheme not in ("http", "https") or not url.hostname
                or url.username is not None or url.password is not None
                or not isinstance(intent.get("headers"), dict)):
            raise ApiFailure("create upload: invalid signed intent")
        self.request("PUT audio", "PUT", url.geturl(), data, intent["headers"], (200,), retry=True)
        upload_id = urllib.parse.quote(intent["uploadId"], safe="")
        _, ack = self.request("complete upload", "POST", f"{self.base}/v1/uploads/{upload_id}/complete",
                              b"", self.auth, (201,), retry=True)
        if ack.get("status") != "RECEIVED" or not ack.get("chunkId"):
            raise ApiFailure("complete upload: missing acknowledgement")
        return ack["chunkId"]

    def process(self, day, timeout=35 * 60):
        args = {"shopId": self.shop, "date": day.isoformat()}
        job = self.call("triggerProcessing",
                        "mutation($shopId:ID!,$date:Date!){triggerProcessing(shopId:$shopId,date:$date){"
                        + PROCESS_FIELDS + "}}", args)
        run = job["id"]
        previous = None
        started = time.monotonic()
        deadline = time.monotonic() + timeout
        while True:
            stage = job.get("stage") or job.get("state")
            if stage != previous:
                print(f"{day}: {stage} at +{time.monotonic() - started:.1f}s", file=sys.stderr)
                previous = stage
            if stage in ("DONE", "FAILED", "FAILED_WAITING") or job.get("state") in ("DONE", "FAILED"):
                return job
            if time.monotonic() >= deadline:
                raise ApiFailure(f"{day}: processing timed out")
            time.sleep(3)
            current = self.call("processingStatus",
                                "query($shopId:ID!,$date:Date!){processingStatus(shopId:$shopId,date:$date){"
                                + PROCESS_FIELDS + "}}", args)
            if current:
                if current["id"] != run:
                    raise ApiFailure(f"{day}: another run replaced {run}")
                job = current

    def records(self, day, job=None):
        dated = {"shopId": self.shop, "date": day.isoformat()}
        sessions = self.call("transcripts", "query($shopId:ID!,$date:Date!){"
                             "transcripts(shopId:$shopId,date:$date){id language status transcript "
                             "audioChunkIds lines { id text label redacted labeler }}}", dated)
        ids = {s["id"] for s in sessions}
        ledger = self.call("khataLedger", "query($shopId:ID!){khataLedger(shopId:$shopId){"
                           + KHATA_FIELDS + "}}", {"shopId": self.shop})
        output = {"date": day.isoformat(), "job": job, "sessions": sessions,
                  "khata": [row for row in ledger if row["sessionId"] in ids]}
        for key, field, fields in (
            ("demand", "demandBoard", "id sessionId itemName status excerpt confidence"),
            ("feedback", "feedbackBoard", "id sessionId category sentiment text excerpt confidence"),
        ):
            rows = self.call(field, "query($shopId:ID!,$date:Date!){" + field
                             + "(shopId:$shopId,period:DAILY,date:$date){" + fields + "}}", dated)
            output[key] = [row for row in rows if row["sessionId"] in ids]
        return output


def audio_metadata(path, size):
    """Use the actual media metadata where ffprobe is installed, with the sample MP3 defaults."""
    if path.suffix.lower() == ".wav":
        try:
            with wave.open(str(path), "rb") as wav:
                return wav.getnframes() / wav.getframerate(), wav.getframerate()
        except (wave.Error, EOFError):
            pass  # ffprobe also supports WAV encodings outside Python's PCM reader.
    try:
        probe = subprocess.run(
            ["ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries",
             "stream=sample_rate:format=duration", "-of", "json", str(path)],
            capture_output=True, check=True, text=True, timeout=10,
        )
        meta = json.loads(probe.stdout)
        return float(meta["format"]["duration"]), int(meta["streams"][0]["sample_rate"])
    except (OSError, KeyError, IndexError, ValueError, subprocess.SubprocessError):
        if path.suffix.lower() != ".mp3":
            raise ValueError("ffprobe is required to read metadata for this audio format") from None
        return round(max(size * 8 / 128000, 1), 2), 44100


def local_time(day, hour, minute):
    return dt.datetime.combine(day, dt.time(hour, minute), IST)


def samples(api, args, day):
    """Print the P11 JSON envelope after the gateway finishes processing."""
    files = args or sorted(SAMPLES.glob("*.mp3"))
    if not files:
        raise ValueError("no audio samples found")
    process = os.environ.get("GALLA_PROCESS", "1")
    if process not in ("0", "1"):
        raise ValueError("GALLA_PROCESS must be 0 or 1")
    device = api.device(os.environ.get("GALLA_DEVICE_ID", "sample-uploader"))
    for seq, path in enumerate(files):
        api.upload(path, device, seq, local_time(day, 10, 0) + dt.timedelta(minutes=2 * seq))
        print(f"uploaded {path.name} seq={seq}", file=sys.stderr)
    job = api.process(day) if process == "1" else None
    print(json.dumps(api.records(day, job), ensure_ascii=False, indent=2))
    return int(job is not None and job["state"] != "DONE")


def smoke(api, day):
    if not re.fullmatch(r"https://api-staging\.[0-9.]+\.sslip\.io", api.base):
        raise ValueError("pipeline smoke requires the staging gateway")
    if not os.environ.get("GALLA_DATE"):
        raise ValueError("set GALLA_DATE to an unused staging shop date for the silence check")
    project = os.environ.get("SMOKE_LOG_PROJECT", "")
    if not re.fullmatch(r"[a-z][a-z0-9-]{4,28}[a-z0-9]", project):
        raise ValueError("set SMOKE_LOG_PROJECT to the staging gateway's project")
    device = api.device(f"P22 staging smoke {day}")
    with tempfile.TemporaryDirectory() as tmp:
        silence = Path(tmp) / "silence.wav"
        with wave.open(str(silence), "wb") as file:
            file.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
            file.writeframes(b"\x00" * 64000)
        silent_chunk = api.upload(silence, device, 0, local_time(day, 9, 0))
    silent = api.records(day, api.process(day))
    sessions = [row for row in silent["sessions"] if silent_chunk in row["audioChunkIds"]]
    if (silent["job"]["state"] != "DONE" or len(sessions) != 1 or sessions[0]["lines"]
            or sessions[0]["transcript"] or any(silent[key] for key in ("khata", "demand", "feedback"))):
        raise ApiFailure("silence: expected one empty session and no extracted records")
    if not re.fullmatch(r"[a-zA-Z0-9_-]+", silent_chunk):
        raise ApiFailure("silence: invalid chunk identifier")
    log_filter = (
        'resource.type="k8s_container" AND resource.labels.namespace_name="galla-staging" AND '
        f'resource.labels.container_name="voice-service" AND textPayload:"chunk_id={silent_chunk} "'
    )
    deadline = time.monotonic() + 120
    while True:
        result = subprocess.run(
            ["gcloud", "logging", "read", log_filter, f"--project={project}", "--freshness=1h",
             "--format=value(textPayload)"],
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, timeout=15,
        )
        if result.returncode:
            raise ApiFailure("silence: Cloud Logging read failed")
        if result.stdout.strip():
            if any(not line.endswith("gemini_calls=0") for line in result.stdout.splitlines()):
                raise ApiFailure("silence: voice service reported a Gemini call")
            break
        if time.monotonic() >= deadline:
            raise ApiFailure("silence: no transcription call count arrived in Cloud Logging")
        time.sleep(5)
    print(f"silence: empty transcript and zero Gemini calls for {silent_chunk}")

    inventory_day = day + dt.timedelta(days=1)
    real_chunk = api.upload(SAMPLES / "hindi-sample-00.mp3", device, 0, local_time(inventory_day, 9, 0))
    real = api.records(inventory_day, api.process(inventory_day))
    if (real["job"]["state"] != "DONE" or not real["khata"]
            or not any(real_chunk in row["audioChunkIds"] and row["lines"] for row in real["sessions"])):
        raise ApiFailure("real clip: missing transcript or khata records")
    print(f"real clip: transcript and khata records for {real_chunk}")
    return 0


# Clip dates, times and the decisions explicitly requested in the P22 runbook.
CLIPS = (
    ("hindi-sample-00.mp3", 6, 9, 10, (("Mishra", "PAYMENT", 100), ("Chaudhary", "CREDIT", 100))),
    ("bengali-sample-00.mp3", 5, 18, 40, (("Ramesh", "CREDIT", 500), ("Montu", "CREDIT", 50), ("Rahul", "CREDIT", 30))),
    ("hindi-sample-01.mp3", 3, 10, 30, (("Mishra", "PAYMENT", 100), ("Gupta", "CREDIT", 300))),
    ("bengali-sample-01.mp3", 1, 19, 15, (("Mitra", "PAYMENT", 500),)),
)
ALIASES = {
    "Mishra": ("mishra", "misra", "मिश्रा", "मिश्र"),
    "Chaudhary": ("chaudhary", "choudhary", "chaudhuri", "chowdhury", "चौधरी", "चौधरीबाबू"),
    "Gupta": ("gupta", "गुप्ता", "गुप्त"),
    "Ramesh": ("ramesh", "রমেশ"),
    "Montu": ("montu", "montoo", "monṭu", "মন্টু"),
    "Rahul": ("rahul", "রাহুল"),
    "Mitra": ("mitra", "মিত্র"),
    "Shyam": ("shyam", "syam", "শ্যাম", "স্যাম", "श्याम"),
}


def normalized(value):
    return "".join(c for c in unicodedata.normalize("NFKC", value).casefold()
                   if c.isalnum() or unicodedata.category(c).startswith("M"))


def named(value, name):
    candidate = normalized(value)
    suffixes = ("", "ji", "babu", "kaku", "जी", "बाबू", "বাবু", "কাকু", "কাকা", "ের", "র")
    return any(candidate == normalized(alias) + normalized(suffix)
               for alias in ALIASES[name] for suffix in suffixes)


def row_name(row):
    return (row.get("customer") or {}).get("name") or row.get("spokenName") or ""


def one_record(rows, name, kind, amount):
    """Only act on a unique model record with the exact expected amount and evidence."""
    matches = [r for r in rows if named(row_name(r), name) and r["type"] == kind and
               r["amount"] == amount and r.get("excerpt", "").strip()]
    return matches[0] if len(matches) == 1 else None


def customers(api):
    return api.call("customers", "query($shopId:ID!){customers(shopId:$shopId){id name labels totalDue}}",
                    {"shopId": api.shop})


def prepare_customers(api):
    existing = customers(api)
    for label in ("Building 4", "Doodhwala"):
        if any(c["name"] == "শ্যাম" and label in (c.get("labels") or []) for c in existing):
            continue
        api.call("addCustomer", "mutation($shopId:ID!,$name:String!,$label:String){"
                 "addCustomer(shopId:$shopId,name:$name,label:$label){id}}",
                 {"shopId": api.shop, "name": "শ্যাম", "label": label})
        print(f"owner-entered customer: শ্যাম — {label}", file=sys.stderr)


def check_demo(api, outputs):
    # Fetch the approved balances once; check that each underlying decision was applied too.
    book = customers(api)
    expected = {"Ramesh": 500, "Gupta": 300, "Chaudhary": 100, "Montu": 50,
                "Rahul": 30, "Mishra": -200, "Mitra": -500, "Shyam": 0}
    balances = {name: round(sum(c["totalDue"] for c in book if named(c["name"], name)), 2) for name in expected}
    problems = [f"{name}: expected ₹{due}, got ₹{balances[name]}" for name, due in expected.items()
                if balances[name] != due]
    pending = api.call("needsReview",
                       "query($shopId:ID!){needsReview(shopId:$shopId){" + KHATA_FIELDS + "}}",
                       {"shopId": api.shop})
    if len(pending) != 3:
        problems.append(f"expected 3 shop entries in Needs review, found {len(pending)}")
    expectations = (
        ("hindi-sample-00.mp3", "Gupta", "CREDIT", None, "UNCLEAR_AMOUNT"),
        ("bengali-sample-00.mp3", "Shyam", "PAYMENT", 40, "SAME_NAME"),
        ("bengali-sample-01.mp3", "Shyam", "CREDIT", 300, "SAME_NAME"),
    )
    for file, name, kind, amount, reason in expectations:
        row = one_record(outputs[file]["khata"], name, kind, amount)
        if not row or not row["needsReview"] or reason not in (row.get("reviewReasons") or []):
            problems.append(f"{file}: {name} {kind} {amount} needs {reason}")
    for file, _, _, _, approvals in CLIPS:
        for name, kind, amount in approvals:
            row = one_record(outputs[file]["khata"], name, kind, amount)
            if not row or not row["confirmed"]:
                problems.append(f"{file}: missing approved {name} {kind} ₹{amount}")
    demand_day = outputs["bengali-sample-00.mp3"]
    heatmap = api.call(
        "heatmap",
        "query($shopId:ID!,$from:Date!,$to:Date!){heatmap(shopId:$shopId,from:$from,to:$to){dayOfWeek hour item refused}}",
        {"shopId": api.shop, "from": demand_day["date"], "to": demand_day["date"]},
    )
    weekday = (dt.date.fromisoformat(demand_day["date"]).weekday() + 1) % 7
    if not any(row["item"].casefold() == "pepsodent" and row["refused"] > 0
               and row["dayOfWeek"] == weekday and row["hour"] == 18 for row in heatmap):
        problems.append("missing out-of-stock Pepsodent demand at the scheduled demo hour")
    for file, words in (
        ("hindi-sample-00.mp3", ("methi", "fenugreek", "मेथी")),
        ("hindi-sample-01.mp3", ("toothpaste", "टूथपेस्ट")),
        ("bengali-sample-01.mp3", ("salt", "নুন", "লবণ")),
    ):
        if not any(r["category"] == "QUALITY" and r["sentiment"] == "NEGATIVE" and any(
            normalized(word) in normalized(f"{r['text']} {r['excerpt']}") for word in words
        ) for r in outputs[file]["feedback"]):
            problems.append(f"{file}: missing quality/negative feedback ({words[0]})")
    print(json.dumps({"balances": balances, "pending": len(pending), "problems": problems},
                     ensure_ascii=False, indent=2))
    return int(bool(problems))


def demo(api, day, check_only):
    """Load the dated P22 clips and audit the results. Missing model records remain missing."""
    me = api.call("me", "query{me{shopId role}}", {})
    if me.get("shopId") != api.shop or me.get("role") != "OWNER":
        raise ApiFailure("GALLA_TOKEN must belong to the configured shop's owner")
    if not check_only:
        prepare_customers(api)
        device = api.device("judge-demo-loader")
    outputs = {}
    for file, offset, hour, minute, approvals in CLIPS:
        date = day - dt.timedelta(days=offset)
        if not check_only:
            api.upload(SAMPLES / file, device, 0, local_time(date, hour, minute))
            if api.process(date)["state"] != "DONE":
                raise ApiFailure(f"{file}: processing did not finish")
            records = api.records(date)
            for name, kind, amount in approvals:
                row = one_record(records["khata"], name, kind, amount)
                if row and row["needsReview"] and not row["confirmed"] and not row.get("reviewReasons"):
                    api.call("confirmExtraction", "mutation($id:ID!){confirmExtraction(id:$id,kind:KHATA)}",
                             {"id": row["id"]})
        outputs[file] = api.records(date)
    return check_demo(api, outputs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("samples").add_argument("files", nargs="*", type=Path)
    commands.add_parser("smoke")
    commands.add_parser("demo").add_argument("--check", action="store_true",
                                             help="verify demo state without uploading or changing it")
    args = parser.parse_args()
    try:
        day = dt.date.fromisoformat(os.environ.get("GALLA_DATE") or dt.datetime.now(IST).date().isoformat())
        if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", os.environ.get("GALLA_DATE") or day.isoformat()):
            raise ValueError("GALLA_DATE must be YYYY-MM-DD")
        api = Gateway.from_env()
        if args.command == "samples":
            return samples(api, args.files, day)
        if args.command == "smoke":
            return smoke(api, day)
        return demo(api, day, args.check)
    except ValueError as error:
        print(f"{args.command}: {error}", file=sys.stderr)
        return 2
    except (ApiFailure, AttributeError, KeyError, OSError, subprocess.SubprocessError, TypeError) as error:
        print(f"{args.command}: {error if isinstance(error, ApiFailure) else 'malformed API response'}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
