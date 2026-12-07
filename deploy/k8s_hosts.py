#!/usr/bin/env python3
"""GKE hosts from Terraform (execution-plan P16, custom domain in P20). Used by deploy/Makefile.

Reads the demo root's outputs gke_hosts (sslip.io: api, app, mobile and their _staging twins) and
gke_domain_hosts (custom_domain: api, web, www, mobile; null without it).

  k8s_hosts.py <demo dir> write <deploy dir>   overlays' hosts.env and the Skaffold verify hosts
  k8s_hosts.py <demo dir> api-url              API URL baked into the web images (domain first)
  k8s_hosts.py <demo dir> staging-api-url      API URL for the staging browser hosts
  k8s_hosts.py <demo dir> smoke <prod|staging>  URLs make gke-smoke checks, one per line

Hosts are public, not secret: commit what `write` produces.
"""
import json
import re
import subprocess
import sys

SSLIP = re.compile(r"^(api|app|m)(-staging)?\.[0-9]{1,3}(\.[0-9]{1,3}){3}\.sslip\.io$")
DOMAIN = re.compile(r"^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$")
SSLIP_KEYS = ("api", "app", "mobile", "api_staging", "app_staging", "mobile_staging")
DOMAIN_KEYS = ("api", "web", "www", "mobile")


def output(demo, name):
    raw = subprocess.run(
        ["terraform", f"-chdir={demo}", "output", "-json", name],
        check=True, capture_output=True, text=True,
    ).stdout
    return json.loads(raw)


def load(demo):
    sslip = output(demo, "gke_hosts")
    if not sslip or set(sslip) != set(SSLIP_KEYS) or not all(SSLIP.match(v) for v in sslip.values()):
        sys.exit(f"gke_hosts missing or malformed (gke_enabled, then make gke-infra): {sslip!r}")
    domain = output(demo, "gke_domain_hosts")
    if domain is not None and (set(domain) != set(DOMAIN_KEYS) or not all(DOMAIN.match(v) for v in domain.values())):
        sys.exit(f"gke_domain_hosts malformed: {domain!r}")
    return sslip, domain


def write(sslip, domain, deploy):
    envs = {
        "prod": [("API_HOST", sslip["api"]), ("APP_HOST", sslip["app"]), ("MOBILE_HOST", sslip["mobile"])],
        "staging": [
            ("API_HOST", sslip["api_staging"]),
            ("APP_HOST", sslip["app_staging"]),
            ("MOBILE_HOST", sslip["mobile_staging"]),
        ],
    }
    if domain is None:
        # overlays/prod includes components/custom-domain, which needs these keys.
        sys.exit("gke_domain_hosts is null: set custom_domain in terraform.tfvars and apply first")
    envs["prod"] += [
        ("DOMAIN_API_HOST", domain["api"]),
        ("DOMAIN_WEB_HOST", domain["web"]),
        ("DOMAIN_WWW_HOST", domain["www"]),
        ("DOMAIN_MOBILE_HOST", domain["mobile"]),
    ]
    for env, pairs in envs.items():
        with open(f"{deploy}/k8s/overlays/{env}/hosts.env", "w") as f:
            f.write("# Written by make k8s-hosts from terraform outputs gke_hosts and gke_domain_hosts.\n")
            f.writelines(f"{k}={v}\n" for k, v in pairs)

    path = f"{deploy}/skaffold.yaml"
    s = open(path).read()
    for prefix, key in (("api-staging", "api_staging"), ("app-staging", "app_staging"), ("m-staging", "mobile_staging")):
        s = re.sub(rf"{prefix}\.[0-9.]+\.sslip\.io", sslip[key], s)
    for prefix, key in (("api", "api"), ("app", "app"), ("m", "mobile")):
        s = re.sub(rf"(?<![-\w]){prefix}\.[0-9.]+\.sslip\.io", sslip[key], s)
    open(path, "w").write(s)
    print("hosts:", ", ".join(sorted(list(sslip.values()) + list(domain.values()))))


def smoke(sslip, domain, env):
    sfx = "" if env == "prod" else "_staging"
    web = sslip["app" + sfx]
    urls = [
        f"https://{sslip['api' + sfx]}/health",
        f"https://{web}/",
        f"https://{web}/auth",
        f"https://{web}/dashboard",
        f"https://{sslip['mobile' + sfx]}/",
    ]
    if env == "prod" and domain is not None:
        urls += [f"https://{domain['api']}/health"]
        for k in ("web", "www"):
            urls += [
                f"https://{domain[k]}/",
                f"https://{domain[k]}/auth",
                f"https://{domain[k]}/dashboard",
            ]
        urls += [f"https://{domain['mobile']}/"]
    print("\n".join(urls))


def main(argv):
    if len(argv) < 3:
        sys.exit(__doc__)
    demo, cmd = argv[1], argv[2]
    sslip, domain = load(demo)
    if cmd == "write" and len(argv) == 4:
        write(sslip, domain, argv[3])
    elif cmd == "api-url" and len(argv) == 3:
        print(f"https://{(domain or sslip)['api']}")
    elif cmd == "staging-api-url" and len(argv) == 3:
        print(f"https://{sslip['api_staging']}")
    elif cmd == "smoke" and len(argv) == 4 and argv[3] in ("prod", "staging"):
        smoke(sslip, domain, argv[3])
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv)
