"""P5 QA: run every repo qa_p5_*.tftest.hcl file once and map run results to plan case ids.

    python3 qa/p5/fixtures/collect_tft.py OUT.tsv

A run belongs to the case named in the nearest `# P5-...` comment above it (or inside it).
Output rows: case id, run name, file, pass|fail|skip. Runs the safety scan (CHK-N07) first.
"""

import os
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
TF = ROOT / "deploy" / "terraform"
TOOLS = Path(__file__).with_name("qa_p5_tools.py")
env = {k: v for k, v in os.environ.items() if k not in ("BASH_ENV", "ENV")}

scan = subprocess.run([sys.executable, str(TOOLS), "scan", str(TF)], capture_output=True, text=True, env=env)
if scan.returncode != 0:
    sys.exit("unsafe test file:\n" + scan.stdout + scan.stderr)

rows = []
for f in sorted(TF.glob("**/tests/qa_p5_*.tftest.hcl")):
    if ".terraform" in f.parts:
        continue
    text = f.read_text()
    case_of = {}
    current = None
    for line in text.splitlines():
        m = re.search(r"#\s*(P5-[A-Z]+-[A-Z]?\d+[a-z]?)", line)
        if m:
            current = m.group(1)
        r = re.match(r'\s*run\s+"([^"]+)"', line)
        if r:
            case_of[r.group(1)] = current
    root = f.parent.parent
    out = subprocess.run(["terraform", f"-chdir={root}", "test", "-no-color", f"-filter=tests/{f.name}"],
                         capture_output=True, text=True, env=env).stdout
    for run, status in re.findall(r'run "([^"]+)"\.\.\. (pass|fail|skip)', out):
        rows.append((case_of.get(run) or "?", run, str(f.relative_to(ROOT)), status))
    for run in case_of:
        if not re.search(rf'run "{re.escape(run)}"\.\.\.', out):
            rows.append((case_of[run] or "?", run, str(f.relative_to(ROOT)), "missing"))

with open(sys.argv[1], "w") as o:
    for r in rows:
        o.write("\t".join(r) + "\n")
print(f"{len(rows)} runs from {len({r[2] for r in rows})} files")
