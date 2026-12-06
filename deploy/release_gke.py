"""Release the exact image digests that pass Artifact Analysis."""

import json
import subprocess
import sys
import time
import urllib.parse
import urllib.request


IMAGES = (
    "api-gateway", "voice-service", "transcript-service", "analysis-service",
    "record-service", "dlq-handler", "migrate", "web", "mobile-web",
)


def occurrences(project, region, image, kind, token):
    endpoint = (
        f"https://containeranalysis.{region}.rep.googleapis.com"
        f"/v1/projects/{project}/locations/{region}/occurrences"
    )
    params = {"filter": f'kind="{kind}" AND resourceUrl="https://{image}"', "pageSize": 100}
    while True:
        request = urllib.request.Request(
            f"{endpoint}?{urllib.parse.urlencode(params)}",
            headers={"Authorization": f"Bearer {token}"},
        )
        with urllib.request.urlopen(request, timeout=30) as response:
            page = json.load(response)
        yield from page.get("occurrences", ())
        if not page.get("nextPageToken"):
            return
        params["pageToken"] = page["nextPageToken"]


def scan(project, region, images):
    token = subprocess.check_output(["gcloud", "auth", "print-access-token"], text=True).strip()
    pending = dict(images)
    deadline = time.monotonic() + 20 * 60
    while pending and time.monotonic() < deadline:
        for name, image in list(pending.items()):
            statuses = {
                item["discovery"]["analysisStatus"]
                for item in occurrences(project, region, image, "DISCOVERY", token)
                if item.get("discovery", {}).get("analysisStatus")
            }
            if statuses & {"FINISHED_FAILED", "FINISHED_UNSUPPORTED"}:
                raise RuntimeError(f"{name}: Artifact Analysis failed ({', '.join(sorted(statuses))})")
            if "FINISHED_SUCCESS" not in statuses:
                continue
            critical = set()
            for item in occurrences(project, region, image, "VULNERABILITY", token):
                vulnerability = item.get("vulnerability", {})
                severity = vulnerability.get("effectiveSeverity")
                if severity in (None, "", "SEVERITY_UNSPECIFIED"):
                    severity = vulnerability.get("severity")
                if severity == "CRITICAL" or any(
                    issue.get("effectiveSeverity") == "CRITICAL"
                    for issue in vulnerability.get("packageIssue", ())
                ):
                    critical.add(item["noteName"].rsplit("/", 1)[-1])
            if critical:
                raise RuntimeError(f"{name}: CRITICAL vulnerabilities: {', '.join(sorted(critical))}")
            print(f"{name}: scan passed ({image})", flush=True)
            del pending[name]
        if pending:
            time.sleep(15)
    if pending:
        raise RuntimeError(f"Artifact Analysis scan timed out: {', '.join(pending)}")


def main(project, region, repository, pipeline, tag):
    prefix = f"{region}-docker.pkg.dev/{project}/{repository}"
    images = {}
    for name in IMAGES:
        images[name] = subprocess.check_output([
            "gcloud", "artifacts", "docker", "images", "describe", f"{prefix}/{name}:{tag}",
            f"--project={project}", "--format=value(image_summary.fully_qualified_digest)",
        ], text=True).strip()
        if not images[name].startswith(f"{prefix}/{name}@sha256:"):
            raise RuntimeError(f"{name}: could not resolve the pushed digest")
    scan(project, region, images)
    subprocess.run([
        "gcloud", "deploy", "releases", "create", f"rel-{tag}",
        f"--project={project}", f"--region={region}", f"--delivery-pipeline={pipeline}",
        "--source=.", f"--gcs-source-staging-dir=gs://{project}-galla-deploy-artifacts/source",
        "--skaffold-file=deploy/skaffold.yaml",
        "--images=" + ",".join(f"{name}={digest}" for name, digest in images.items()),
    ], check=True)


if __name__ == "__main__":
    try:
        main(*sys.argv[1:])
    except (RuntimeError, OSError, subprocess.CalledProcessError) as exc:
        sys.exit(f"release: {exc}")
