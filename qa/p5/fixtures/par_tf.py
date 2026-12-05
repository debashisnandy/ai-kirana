"""P5-PAR-D01 / P5-PAR-D02: which values does the *current* Terraform code accept?

    python3 qa/p5/fixtures/par_tf.py VALROOT d01 OUT.json   # agent env values + agent_password
    python3 qa/p5/fixtures/par_tf.py VALROOT d02 BACKEND_CONFIG_GO

VALROOT holds two scratch roots made by the harness: VALROOT/ae (a copy of
modules/agent_engine/variables.tf) and VALROOT/demo (a copy of envs/demo/variables.tf), both
`terraform init`-ed. Each value is tried with `terraform plan` on that variables-only root: no
resources, no providers, so no network; rc 0 means "Terraform accepts it". The rules are never
copied into this file (the run-1 version hard-coded them; review of the fix round).

d01 writes the accepted values as JSON for the config.load check in the agent image.
d02 reads modelRe / locationRe from the backend's config.go and prints every value Terraform
accepts that the backend refuses (exit 1 if any).
"""

import json
import re
import subprocess
import sys
from pathlib import Path

VAL, MODE = Path(sys.argv[1]), sys.argv[2]
ENV_BASE = {"GALLA_API_URL": "https://h", "GALLA_API_EMAIL": "a@b", "GALLA_SHOP_ID": "shop-1"}
AE_VARS = ["project_id=galla-demo-123", "region=asia-south1", "agent_dir=x", "archive_path=x",
           "service_account_email=a@b.c", "password_secret_id=s", "password_secret_version=1"]
DEMO_VARS = ["project_id=galla-demo-123", "agent_password=QA-P5-Needle-pw-7f3a9c"]


def accepts(root, extra):
    args = ["terraform", f"-chdir={VAL / root}", "plan", "-input=false", "-no-color", "-lock=false", "-refresh=false"]
    for v in (AE_VARS if root == "ae" else DEMO_VARS) + extra:
        args += ["-var", v]
    return subprocess.run(args, capture_output=True, text=True).returncode == 0


def hcl_map(m):
    return "{" + ",".join(f"{k}={json.dumps(v)}" for k, v in m.items()) + "}"


if MODE == "d01":
    table = {
        "GALLA_API_URL": ["https://h", "https://galla-api-123456789.asia-south1.run.app", "https://h:1", "https://h:65535", "https://h:0",
                          "https://h:99999", "http://h", "https://h/", "https://u:p@h", "HTTPS://h"],
        "GALLA_SHOP_ID": ["shop-1", "a" * 64, "a" * 65, "../shop", "shop 1"],
        "GALLA_AGENT_MODEL": ["gemini-3.5-flash", "a" * 128, "Gemini", "-x", "a/b"],
        "GALLA_API_EMAIL": ["a@b", "owner@mondal.store", "owner", "a b@c"],
    }
    # GALLA_API_URL is validated by the module (envs/demo passes the Cloud Run uri); the other
    # three come from envs/demo variables (shop_id, agent_email, agent_model).
    demo_var = {"GALLA_SHOP_ID": "shop_id", "GALLA_API_EMAIL": "agent_email", "GALLA_AGENT_MODEL": "agent_model"}
    acc = []
    for key, values in table.items():
        for v in values:
            ok = (accepts("ae", [f"env={hcl_map(dict(ENV_BASE, **{key: v}))}"]) if key == "GALLA_API_URL"
                  else accepts("demo", [f"{demo_var[key]}={v}"]))
            if ok:
                acc.append([key, v])
    for v in ["pass1234", "pässwörd", " pass12345", "short", "QA-P5-Needle-pw-7f3a9c"]:
        if accepts("demo", [f"agent_password={v}"]):
            acc.append(["GALLA_API_PASSWORD", v])
    if ["GALLA_API_URL", "https://h"] not in acc or ["GALLA_SHOP_ID", "shop-1"] not in acc:
        sys.exit("validation roots broken: known-good values refused")
    json.dump(acc, open(sys.argv[3], "w"))
    print(f"{len(acc)} values accepted by Terraform")
elif MODE == "d02":
    go = Path(sys.argv[3]).read_text()
    model_re = re.compile(re.search(r"modelRe\s*=\s*regexp\.MustCompile\(`([^`]+)`\)", go).group(1))
    loc_re = re.compile(re.search(r"locationRe\s*=\s*regexp\.MustCompile\(`([^`]+)`\)", go).group(1))
    if not (accepts("demo", ["gemini_audio_model=gemini-3.5-flash"]) and accepts("demo", ["gemini_location=asia-south1"])):
        sys.exit("validation root broken: known-good values refused")
    bad = []
    for var in ("gemini_audio_model", "gemini_text_model"):
        for v in ["gemini-3.5-flash", "gemini-2.0-flash-001", "a#b", "Gemini-X", "x y", "-x", "a" * 129]:
            if accepts("demo", [f"{var}={v}"]) and not model_re.fullmatch(v):
                bad.append(f"{var}={v!r}: accepted by Terraform, refused by the backend")
    for v in ["asia-south1", "us-central1", "europe-west4", "global", "Asia-South1", "a b", "x" * 70]:
        if accepts("demo", [f"gemini_location={v}"]) and not loc_re.fullmatch(v):
            bad.append(f"gemini_location={v!r}: accepted by Terraform, refused by the backend")
    print("\n".join(bad))
    sys.exit(1 if bad else 0)
