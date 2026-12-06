# Policy of the rendered Galla manifests (make k8s-check; conftest test --combine).
# Every rule names the object, so a failure points at what to fix.
package main

import rego.v1

# --combine: one entry per YAML document, {path, contents}. Checks that need the whole set (default
# deny, scaling) run per rendered file, so one environment cannot satisfy them for another.
docs := [f.contents | some f in input]

paths := {f.path | some f in input}

docs_in(p) := [f.contents | some f in input; f.path == p]

workloads := [d | some d in docs; d.kind in {"Deployment", "Job"}]

name(d) := sprintf("%s/%s", [d.kind, d.metadata.name])

pod(d) := d.spec.template.spec

all_containers(d) := array.concat(object.get(pod(d), "containers", []), object.get(pod(d), "initContainers", []))

# Cloud Deploy service networking defaults to the app selector on its canary target.
deny contains msg if {
	some d in docs
	d.metadata.name == "api-gateway"
	d.kind == "Deployment"
	not d.spec.selector.matchLabels.app == "api-gateway"
	msg := sprintf("%s: missing app selector for Cloud Deploy canary", [name(d)])
}

deny contains msg if {
	some d in docs
	d.metadata.name == "api-gateway"
	d.kind == "Service"
	not d.spec.selector.app == "api-gateway"
	msg := sprintf("%s: missing app selector for Cloud Deploy canary", [name(d)])
}

# Media containers reject database variables at startup. Catch leaks through envFrom.
deny contains msg if {
	some path in paths
	some d in docs_in(path)
	d.kind == "Deployment"
	d.metadata.name in {"voice-service", "transcript-service"}
	some c in pod(d).containers
	some source in c.envFrom
	some config in docs_in(path)
	config.kind == "ConfigMap"
	config.metadata.name == source.configMapRef.name
	some key in object.keys(config.data)
	startswith(key, "DB_")
	msg := sprintf("%s: %s receives %s from %s", [name(d), c.name, key, config.metadata.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not c.resources.requests.cpu
	msg := sprintf("%s: container %s has no CPU request", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not c.resources.requests.memory
	msg := sprintf("%s: container %s has no memory request", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not c.resources.limits.memory
	msg := sprintf("%s: container %s has no memory limit", [name(d), c.name])
}

# Long-running containers (Deployments, and sidecars anywhere) need health probes.
deny contains msg if {
	some d in workloads
	d.kind == "Deployment"
	some c in pod(d).containers
	not c.readinessProbe
	msg := sprintf("%s: container %s has no readiness probe", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	d.kind == "Deployment"
	some c in pod(d).containers
	not c.livenessProbe
	msg := sprintf("%s: container %s has no liveness probe", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in object.get(pod(d), "initContainers", [])
	c.restartPolicy == "Always"
	not c.livenessProbe
	msg := sprintf("%s: sidecar %s has no liveness probe", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	not pod(d).securityContext.runAsNonRoot
	msg := sprintf("%s: pod does not set runAsNonRoot", [name(d)])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	c.securityContext.privileged
	msg := sprintf("%s: container %s is privileged", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not c.securityContext.allowPrivilegeEscalation == false
	msg := sprintf("%s: container %s may escalate privileges", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not c.securityContext.readOnlyRootFilesystem
	msg := sprintf("%s: container %s has a writable root file system", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	not "ALL" in object.get(c.securityContext, ["capabilities", "drop"], [])
	msg := sprintf("%s: container %s keeps Linux capabilities", [name(d), c.name])
}

deny contains msg if {
	some d in workloads
	pod(d).hostNetwork
	msg := sprintf("%s: uses the host network", [name(d)])
}

deny contains msg if {
	some d in workloads
	some v in object.get(pod(d), "volumes", [])
	v.hostPath
	msg := sprintf("%s: mounts a host path", [name(d)])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	endswith(c.image, ":latest")
	msg := sprintf("%s: container %s uses a :latest image", [name(d), c.name])
}

# Secret values come from Secret Manager (mounted files), never from Kubernetes Secrets.
deny contains msg if {
	some d in docs
	d.kind == "Secret"
	msg := sprintf("Secret/%s: secrets belong in Secret Manager", [d.metadata.name])
}

deny contains msg if {
	some d in workloads
	some c in all_containers(d)
	some e in object.get(c, "env", [])
	e.valueFrom.secretKeyRef
	msg := sprintf("%s: container %s reads a Kubernetes Secret", [name(d), c.name])
}

default_deny_present(p) if {
	some d in docs_in(p)
	d.kind == "NetworkPolicy"
	d.spec.podSelector == {}
	{"Ingress", "Egress"} == {t | some t in d.spec.policyTypes}
	not d.spec.ingress
	not d.spec.egress
}

deny contains msg if {
	some p in paths
	not default_deny_present(p)
	msg := sprintf("%s: no default-deny NetworkPolicy (ingress and egress)", [p])
}

# Every Deployment is scaled by an HPA or a KEDA ScaledObject.
scaled(p) := {d.spec.scaleTargetRef.name |
	some d in docs_in(p)
	d.kind in {"HorizontalPodAutoscaler", "ScaledObject"}
}

deny contains msg if {
	some p in paths
	some d in docs_in(p)
	d.kind == "Deployment"
	not d.metadata.name in scaled(p)
	msg := sprintf("%s: %s has no HPA or ScaledObject", [p, name(d)])
}

# Workload Identity: each annotated service account names exactly one Google account.
deny contains msg if {
	some d in docs
	d.kind == "ServiceAccount"
	a := object.get(d.metadata, ["annotations", "iam.gke.io/gcp-service-account"], "")
	a != ""
	not regex.match(`^[a-z][a-z0-9-]+@[a-z0-9-]+\.iam\.gserviceaccount\.com$`, a)
	msg := sprintf("ServiceAccount/%s: bad Workload Identity annotation %q", [d.metadata.name, a])
}
