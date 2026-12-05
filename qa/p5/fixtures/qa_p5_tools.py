#!/usr/bin/env python3
"""Helpers of qa/p5/harness_test.sh (P5 QA). Each subcommand prints findings; exit 0 = ok, 1 = finding."""
import json
import re
import sys
from pathlib import Path

APP_KEYS = ("app_id", "gemini_enterprise_app_id")


def blocks(text, kind):
    """Yield (name, body) of top-level `kind "name" { ... }` blocks (brace matching, strings respected)."""
    for m in re.finditer(rf'^\s*{kind}\s+"([^"]+)"\s*\{{', text, re.M):
        i, depth, in_str = m.end(), 1, False
        while i < len(text) and depth:
            c = text[i]
            if in_str:
                if c == "\\":
                    i += 1
                elif c == '"':
                    in_str = False
            elif c == '"':
                in_str = True
            elif c == "{":
                depth += 1
            elif c == "}":
                depth -= 1
            i += 1
        yield m.group(1), text[m.end():i - 1], (m.start(), i)


def app_value(body):
    m = re.search(r'^\s*(?:%s)\s*=\s*"([^"]*)"' % "|".join(APP_KEYS), body, re.M)
    return None if m is None else m.group(1)


def scan(paths):
    """P5-CHK-N07 (R13, C-3): no run with a non-empty GE app id unless command = plan."""
    bad, n = [], 0
    files = []
    for p in paths:
        p = Path(p)
        files += [p] if p.is_file() else sorted(p.rglob("*.tftest.hcl"))
    for f in files:
        text = f.read_text(encoding="utf-8")
        runs = list(blocks(text, "run"))
        outside, last = "", 0
        for _, _, (a, b) in runs:
            outside, last = outside + text[last:a], b
        file_app = app_value(outside + text[last:])
        for name, body, _ in runs:
            n += 1
            app = app_value(body)
            effective = app if app is not None else file_app
            cmd = re.search(r'^\s*command\s*=\s*(\w+)', body, re.M)
            if effective and (cmd is None or cmd.group(1) != "plan"):
                bad.append(f"{f}: run {name} sets app id {effective!r} without command = plan")
    print(f"scanned {len(files)} files, {n} runs")
    print("\n".join(bad))
    return 1 if bad else 0


def tfvars(variables_tf, example):
    names = set(re.findall(r'^variable\s+"([^"]+)"', Path(variables_tf).read_text(), re.M))
    keys = set(re.findall(r'^#?\s*([a-z_]+)\s*=', Path(example).read_text(), re.M))
    missing, extra = names - keys, keys - names
    print(f"variables={sorted(names)}\nmissing={sorted(missing)} extra={sorted(extra)}")
    return 1 if missing or extra else 0


def cb_structure(path):
    import yaml
    doc = yaml.safe_load(open(path, encoding="utf-8"))
    steps = doc["steps"]
    ids = [s["id"] for s in steps]
    p = []
    if ids != ["check-substitutions", "test-backend", "test-agent", "test-frontend", "build-api", "build-web"]:
        p.append(f"step order {ids}")
    by = {s["id"]: s for s in steps}
    for t in ("test-backend", "test-agent", "test-frontend"):
        if by[t].get("waitFor") != ["check-substitutions"]:
            p.append(f"{t} waitFor {by[t].get('waitFor')}")
        if "--target test" not in " ".join(map(str, by[t].get("args", []))):
            p.append(f"{t} without --target test")
    for b in ("build-api", "build-web"):
        if set(by[b].get("waitFor", [])) != {"test-backend", "test-agent", "test-frontend"}:
            p.append(f"{b} waitFor")
    want = ["${_REGION}-docker.pkg.dev/$PROJECT_ID/${_REPO}/galla-api:${_TAG}", "${_REGION}-docker.pkg.dev/$PROJECT_ID/${_REPO}/galla-web:${_TAG}"]
    if doc.get("images") != want:
        p.append(f"images {doc.get('images')}")
    flat = json.dumps(doc)
    if "latest" in flat.replace('"latest\\"', ""):
        # the only allowed occurrence is the check that refuses it
        if flat.count("latest") != flat.count('!= \\"latest\\"') + flat.count("not latest"):
            p.append("latest used")
    if "docker push" in flat:
        p.append("docker push in a step")
    if doc.get("options", {}).get("logging") != "CLOUD_LOGGING_ONLY":
        p.append("logging")
    if doc.get("timeout") != "1800s":
        p.append("timeout")
    print("\n".join(p) or "structure ok")
    return 1 if p else 0


def cb_script(path, tag, api_url, region):
    """Prints the check-substitutions script with Cloud Build substitution applied ($$ -> $)."""
    import yaml
    doc = yaml.safe_load(open(path, encoding="utf-8"))
    step = next(s for s in doc["steps"] if s["id"] == "check-substitutions")
    script = step["args"][1]
    script = script.replace("${_TAG}", tag).replace("${_API_URL}", api_url).replace("${_REGION}", region).replace("$$", "$")
    sys.stdout.write(script)
    return 0


def cb_run(path, tag, api_url, region):
    """Runs the check-substitutions step as Cloud Build would (fix round 2, D-119).

    Cloud Build applies the user substitutions to every string of the step: the script in args
    *and* the env entries. Values are pasted literally (data); `$$` becomes `$`. The step then
    runs `bash -c <script>` with exactly the step env (plus PATH/HOME). Exit 3 if a `${_...}`
    substitution is still spliced into the script text (the D-119 design rule)."""
    import subprocess
    import yaml
    doc = yaml.safe_load(open(path, encoding="utf-8"))
    step = next(s for s in doc["steps"] if s["id"] == "check-substitutions")
    subs = {"${_TAG}": tag, "${_API_URL}": api_url, "${_REGION}": region}

    def apply(text):
        out, i = [], 0
        while i < len(text):  # one left-to-right pass: a pasted value is never re-scanned
            if text.startswith("$$", i):
                out.append("$"); i += 2; continue
            for k, v in subs.items():
                if text.startswith(k, i):
                    out.append(v); i += len(k); break
            else:
                out.append(text[i]); i += 1
        return "".join(out)

    raw = step["args"][-1]
    if "${_" in raw:
        print("SPLICED: a ${_...} substitution is pasted into the script text")
        return 3
    env = {"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": "/tmp"}
    for e in step.get("env", []):
        k, v = e.split("=", 1)
        env[k] = apply(v)
    r = subprocess.run(["bash"] + [apply(a) for a in step["args"]], env=env, capture_output=True, text=True)
    sys.stdout.write(r.stdout + r.stderr)
    return r.returncode


def leak_docs(files):
    """P5-LEAK-N07a (C-2): no text tells the operator to use the seeded/demo password in the cloud."""
    bad = []
    for f in files:
        lines = Path(f).read_text(encoding="utf-8").splitlines()
        local = False
        for no, line in enumerate(lines, 1):
            low = line.lower()
            # README local-stack smoke example is allowed to show demo1234
            if "local stack" in low or "localhost" in low or "smoke_password=demo1234" in low:
                local = True
            if "demo1234" in line and not ("localhost" in low or "smoke_password=demo1234" in low or (local and "smoke" in low)):
                bad.append(f"{f}:{no}: {line.strip()}")
            if any(k in low for k in ("seeded owner password", "seeded owner", "demo seed")) and ("password" in low):
                bad.append(f"{f}:{no}: {line.strip()}")
    print("\n".join(bad))
    return 1 if bad else 0


def par_d02():
    """P5-PAR-D02: every Terraform-accepted backend value passes the backend rule."""
    backend_model = re.compile(r"^[a-z0-9][a-z0-9._-]{0,127}$")
    backend_loc = re.compile(r"^[a-z][a-z0-9-]{0,62}$")
    tf_loc = re.compile(r"^[a-z]+-[a-z]+[0-9]+$")
    bad = []
    for v in ["gemini-3.5-flash", "a#b", "Gemini-X", "x y"]:  # TF has no rule for the model ids: all accepted
        if not backend_model.match(v):
            bad.append(f"model {v!r}: accepted by Terraform, refused by the backend")
    for v in ["asia-south1", "us-central1", "europe-west4", "Asia-South1", "global", "a-b1"]:
        if tf_loc.match(v) and v != "global" and not backend_loc.match(v):
            bad.append(f"location {v!r}")
    print("\n".join(bad))
    return 1 if bad else 0


def doc_record(tfroot):
    """P5-DOC-D01 (record): variable descriptions without an example; blocks without a comment above."""
    no_eg, no_comment = [], []
    for f in sorted(Path(tfroot).rglob("*.tf")):
        if ".terraform" in f.parts:
            continue
        text = f.read_text(encoding="utf-8")
        for name, body, _ in blocks(text, "variable"):
            d = re.search(r'description\s*=\s*"(.*)"', body)
            if d and "e.g." not in d.group(1) and ":" not in d.group(1) and " or " not in d.group(1):
                no_eg.append(f"{f.relative_to(tfroot)}:{name}")
        lines = text.splitlines()
        for i, line in enumerate(lines):
            if re.match(r'^(resource|data)\s+"', line) and (i == 0 or not lines[i - 1].lstrip().startswith("#")):
                no_comment.append(f"{f.relative_to(tfroot)}:{line.strip()[:70]}")
    print(f"descriptions without an example ({len(no_eg)}): {', '.join(no_eg)}")
    print(f"blocks without a comment directly above ({len(no_comment)}): {', '.join(no_comment)}")
    return 0


if __name__ == "__main__":
    cmd, args = sys.argv[1], sys.argv[2:]
    fn = {"scan": lambda: scan(args), "tfvars": lambda: tfvars(*args), "cb-structure": lambda: cb_structure(*args),
          "cb-script": lambda: cb_script(*args), "cb-run": lambda: cb_run(*args), "leak-docs": lambda: leak_docs(args), "par-d02": par_d02,
          "doc-record": lambda: doc_record(*args)}[cmd]
    sys.exit(fn())
