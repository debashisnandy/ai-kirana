"""Check a saved Terraform plan of the GKE track (make gke-plan; execution-plan P16 exit gate).

Reads `terraform show -json <plan>` on stdin. The first GKE apply must only add resources:
  * no delete or replace anywhere (Cloud Run, data bucket, secrets and accounts stay as they are);
  * in-place updates only on Identity Platform and the browser CORS rules of the existing data bucket.
Prints a summary by module and exits 1 with the offending addresses otherwise. It prints
addresses and actions only, never attribute values.
"""
import collections
import json
import sys

UPDATABLE = ("module.identity_platform.",)


def main() -> int:
    plan = json.load(sys.stdin)
    counts = collections.Counter()
    problems = []
    for rc in plan.get("resource_changes", []):
        actions = rc.get("change", {}).get("actions", [])
        addr = rc.get("address", "?")
        if actions in (["no-op"], ["read"]):
            continue
        top = addr.split(".")[0] + "." + addr.split(".")[1] if addr.startswith("module.") else addr.split(".")[0]
        counts[(top.split("[")[0], "/".join(actions))] += 1
        if "delete" in actions:
            problems.append(f"{addr}: {'replace' if 'create' in actions else 'delete'}")
        elif actions == ["update"] and not addr.startswith(UPDATABLE):
            if addr == "module.storage.google_storage_bucket.data":
                change = rc["change"]
                before = {k: v for k, v in change["before"].items() if k != "cors"}
                after = {k: v for k, v in change["after"].items() if k != "cors"}
                if before == after:
                    continue
            problems.append(f"{addr}: update")
    for (mod, act), n in sorted(counts.items()):
        print(f"  {act:<7} {n:>4}  {mod}")
    if problems:
        print("gke-plan: refused, the plan must only add resources:")
        for p in problems:
            print("  " + p)
        return 1
    print(f"gke-plan: ok, {sum(n for (m, a), n in counts.items() if a == 'create')} to add, "
          f"{sum(n for (m, a), n in counts.items() if a == 'update')} sign-in or CORS updates, nothing removed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
