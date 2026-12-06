# Galla AI cloud orchestration (execution-plan P5/P7). Run from the repo root:
#
#   export TF_VAR_agent_password='...'        # the agent's API password: a strong value (D-108)
#   make -C deploy cloud-up PROJECT=galla-demo-123
#
# Steps of cloud-up (each is also its own target):
#   1 bootstrap  APIs + Terraform state bucket (local state, once per project)
#   2 infra      service accounts, image repository, build source bucket, data bucket, secrets,
#                Identity Platform (Google sign-in; OAuth client from TF_VAR_google_oauth_client_secret)
#   3 images     Cloud Build: tests -> galla-api, galla-web tagged with the commit
#   4 deploy     Cloud Run services, Agent Engine, Gemini Enterprise registration
#   5 smoke      deploy/smoke.sh against the deployed URLs, with the agent's login
#
# GKE track (execution-plan v4, P16-P22; set gke_enabled = true in envs/demo/terraform.tfvars):
#   gke-plan       saved plan of envs/demo, refused unless it only adds resources (review it: U10)
#   gke-infra      apply that saved plan, then KEDA (envs/demo-k8s)
#   decisions-key  add the Decisions API key from the Keychain to Secret Manager (U9)
#   gke-creds      kubectl credentials through the cluster's DNS endpoint
#   k8s-check      render + kubeconform + conftest of deploy/k8s (also part of check)
#   k8s-hosts      write the sslip.io hosts from Terraform into the overlays and skaffold.yaml
#   release        Cloud Build: tests, images, Cloud Deploy release (lands in staging)
#   promote        promote that release to prod (approval in Cloud Deploy, then canary)
#   gke-smoke      KEDA ready + HTTPS health of GKE_ENV=staging|prod
#   cloudrun-retire  show what removing Cloud Run would change (P22 applies it)
# AUTO_APPROVE is refused by every GKE target.
#
# Terraform asks before every apply. AUTO_APPROVE=1 skips the questions (unattended runs).
# Other variables of envs/demo come from deploy/terraform/envs/demo/terraform.tfvars
# (copy terraform.tfvars.example). Offline checks: make -C deploy check.

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

# ---------------------------------------------------------------- inputs (checked, QA D-91)
# Every value below can come from the command line. It is taken literally (copied with
# $(value) into a simple variable, which make never expands again), then accepted only if it is one word made of allowed characters.
# Only such values are passed to a shell (for the regex check and in the recipes), so a quote,
# ';', '$', a space or a newline can never run a command. A recipe that would use an invalid
# value stops with $(error), even under make -n.

# Values from the command line or the environment, taken literally.
LITERAL_VARS := PROJECT REGION AUTO_APPROVE ALLOW_DIRTY ALLOW_DATA_LOSS ROOT STATE_BUCKET PYTHON DIRTY TAG GKE_ENV
TAG_FROM_USER := $(filter command environment,$(firstword $(origin TAG)))
$(foreach v,$(LITERAL_VARS),$(if $(filter command environment,$(firstword $(origin $v))),$(eval override $v := $$(value $v))))

# Defaults (used only when the variable was not given).
PROJECT         ?=
REGION          ?= asia-south1
AUTO_APPROVE    ?=
ALLOW_DIRTY     ?=
ALLOW_DATA_LOSS ?=
ROOT            ?= $(abspath ..)
GKE_ENV         ?= staging

LOWER  := a b c d e f g h i j k l m n o p q r s t u v w x y z
UPPER  := A B C D E F G H I J K L M N O P Q R S T U V W X Y Z
DIGITS := 0 1 2 3 4 5 6 7 8 9

# _strip CHARS,TEXT: TEXT with every character of the list CHARS removed.
_strip = $(if $1,$(call _strip,$(wordlist 2,$(words $1),$1),$(subst $(firstword $1),,$2)),$2)
# only VAR,CHARS: "y" when VAR is one word made only of CHARS.
only = $(if $(filter 1,$(words $($1))),$(if $(call _strip,$2,$($1)),,y))
# shape VAR,CHARS,REGEX: "y" when only(VAR,CHARS) and the value matches REGEX (bash =~).
shape = $(if $(call only,$1,$2),$(shell [[ $($1) =~ $3 ]] && echo y))
# truthy VAR: "y" for 1/true/yes only, so AUTO_APPROVE=0 or =false means no (QA D-92).
truthy = $(if $(filter 1 true yes TRUE YES True Yes,$($1)),y)

RE_PROJECT := ^[a-z][a-z0-9-]{4,28}[a-z0-9]$$
RE_REGION  := ^[a-z]+-[a-z]+[0-9]+$$
RE_BUCKET  := ^[a-z0-9][a-z0-9_-]{1,61}[a-z0-9]$$
RE_TAG     := ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$$
RE_PATH    := ^/?[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*/?$$
PATH_CHARS := $(LOWER) $(UPPER) $(DIGITS) _ . / -

PROJECT_OK := $(call shape,PROJECT,$(LOWER) $(DIGITS) -,$(RE_PROJECT))
REGION_OK  := $(call shape,REGION,$(LOWER) $(DIGITS) -,$(RE_REGION))
ROOT_OK    := $(call shape,ROOT,$(PATH_CHARS),$(RE_PATH))

# Defaults that depend on other inputs are built from checked values only.
ifeq ($(origin STATE_BUCKET),undefined)
STATE_BUCKET := $(if $(PROJECT_OK),$(PROJECT)-galla-tfstate)
endif
STATE_BUCKET_OK := $(if $(findstring google,$(STATE_BUCKET)),,$(call shape,STATE_BUCKET,$(LOWER) $(DIGITS) - _,$(RE_BUCKET)))

TF    := $(CURDIR)/terraform
BOOT  := $(TF)/bootstrap
DEMO  := $(TF)/envs/demo
VENV  := $(CURDIR)/.venv
ifeq ($(origin PYTHON),undefined)
PYTHON := $(VENV)/bin/python
endif
PYTHON_OK := $(call shape,PYTHON,$(PATH_CHARS),$(RE_PATH))

# ---------------------------------------------------------------- image tag (QA D-93, D-115)
# Images are tagged with the commit, so a deploy is traceable to the code. A dirty tree adds a
# time stamp (and needs ALLOW_DIRTY=1). TAG is computed once (:=): every step of one cloud-up
# uses the same tag. `make images` records the tag it built in .last-image-tag, and a later
# `make deploy` without TAG= deploys that tag, never a new one that was not built.
ifeq ($(origin DIRTY),undefined)
DIRTY := $(if $(ROOT_OK),$(shell git -C $(ROOT) status --porcelain 2>/dev/null | head -1))
endif
COMMIT := $(if $(ROOT_OK),$(shell git -C $(ROOT) rev-parse --short=12 HEAD 2>/dev/null))
ifeq ($(origin TAG),undefined)
TAG := $(if $(COMMIT),$(COMMIT)$(if $(DIRTY),-dirty-$(shell date -u +%Y%m%d%H%M%S 2>/dev/null)))
endif
is_image_tag = $(if $(call shape,$1,$(LOWER) $(UPPER) $(DIGITS) _ . -,$(RE_TAG)),$(shell [[ ! $($1) =~ ^[Ll][Aa][Tt][Ee][Ss][Tt]$$ ]] && echo y))
TAG_OK := $(call is_image_tag,TAG)

LAST_TAG_FILE := $(CURDIR)/.last-image-tag
LAST_TAG := $(strip $(shell cat .last-image-tag 2>/dev/null))
ifneq ($(TAG_FROM_USER),)
DEPLOY_TAG := $(TAG)
else
DEPLOY_TAG := $(or $(LAST_TAG),$(TAG))
endif
DEPLOY_TAG_OK := $(call is_image_tag,DEPLOY_TAG)
# A fresh tag of a dirty tree was never built: deploy refuses it (it needs TAG= or make images).
DEPLOY_TAG_BUILT := $(if $(or $(TAG_FROM_USER),$(LAST_TAG),$(if $(DIRTY),,y)),y)

# ---------------------------------------------------------------- checked values for recipes
req = $(if $($1_OK),$($1),$(error $1 is not valid: $2))
P_PROJECT      = $(call req,PROJECT,set PROJECT=<google cloud project id>)
P_REGION       = $(call req,REGION,a region id such as asia-south1)
P_STATE_BUCKET = $(call req,STATE_BUCKET,a bucket name)
P_PYTHON       = $(call req,PYTHON,a path without spaces or special characters)
P_ROOT         = $(call req,ROOT,a path without spaces or special characters)
P_TAG          = $(call req,TAG,an image tag (letters, digits, _ . -; not latest))
P_DEPLOY_TAG   = $(call req,DEPLOY_TAG,an image tag that was built (make images or TAG=))
GKE_ENV_OK     := $(if $(filter 1,$(words $(GKE_ENV))),$(if $(filter staging prod,$(GKE_ENV)),y))
P_GKE_ENV      = $(call req,GKE_ENV,staging or prod)

APPLY_FLAGS  = $(if $(call truthy,AUTO_APPROVE),-input=false -auto-approve,-input=true)
TF_VARS      = -var project_id=$(P_PROJECT) -var region=$(P_REGION)
K8S      := $(TF)/envs/demo-k8s
GKE_PLAN := gke.tfplan
CLUSTER  := galla
PIPELINE := galla
BASE_TARGETS := -target=module.iam -target=module.artifact_registry -target=module.storage -target=module.secrets -target=module.identity_platform

.PHONY: help check cloud-up bootstrap infra images deploy smoke cloud-down venv .demo-init \
        gke-plan gke-infra decisions-key gke-creds k8s-check k8s-hosts release promote gke-smoke cloudrun-retire \
        guard-project guard-vars guard-tag guard-deploy-tag guard-password guard-clean guard-tools \
        guard-no-auto guard-gke-tfvars guard-gke-env

help:
	@sed -n '1,/^$$/p' Makefile | sed 's/^# \{0,1\}//'

## Offline checks: fmt, validate, terraform test, tflint, scripts.
check:
	bash $(CURDIR)/check.sh

## The whole demo, in order (sub-makes keep the order even with -j). One TAG for every step.
cloud-up: guard-project guard-password guard-clean guard-tools
	$(MAKE) bootstrap
	$(MAKE) infra
	$(MAKE) images TAG=$(P_TAG)
	$(MAKE) deploy TAG=$(P_TAG)
	$(MAKE) smoke

bootstrap: guard-project guard-vars guard-tools
	terraform -chdir=$(BOOT) init -input=false
	terraform -chdir=$(BOOT) apply $(APPLY_FLAGS) $(TF_VARS) -var state_bucket=$(P_STATE_BUCKET)

# Partial backend config: the bucket name is only known per project.
.demo-init: guard-project guard-vars
	terraform -chdir=$(DEMO) init -input=false -reconfigure -backend-config=bucket=$(P_STATE_BUCKET)

infra: guard-project guard-vars guard-password .demo-init
	terraform -chdir=$(DEMO) apply $(APPLY_FLAGS) $(TF_VARS) $(BASE_TARGETS)

# galla-web needs the API URL at build time. Cloud Run URLs are deterministic
# (https://SERVICE-PROJECTNUMBER.REGION.run.app), so it is known before galla-api exists.
# The source is uploaded to the private build bucket (read only by the build account, D-95).
images: guard-project guard-vars guard-tag guard-clean guard-tools .demo-init
	@number="$$(gcloud projects describe $(P_PROJECT) --format='value(projectNumber)')"; \
	test -n "$$number" || { echo "images: cannot read the project number of $(P_PROJECT)"; exit 1; }; \
	sa="$$(terraform -chdir=$(DEMO) output -raw build_service_account)"; \
	repo="$$(terraform -chdir=$(DEMO) output -raw repository_id)"; \
	src="$$(terraform -chdir=$(DEMO) output -raw build_source_bucket)"; \
	fb_key="$$(terraform -chdir=$(DEMO) output -raw firebase_api_key)"; \
	fb_domain="$$(terraform -chdir=$(DEMO) output -raw firebase_auth_domain)"; \
	set -x; \
	gcloud builds submit $(P_ROOT) --project=$(P_PROJECT) --region=$(P_REGION) \
	  --config=$(CURDIR)/cloudbuild.yaml --service-account="$$sa" --gcs-source-staging-dir="gs://$$src/source" \
	  --substitutions=_REGION=$(P_REGION),_REPO=$$repo,_TAG=$(P_TAG),_API_URL=https://galla-api-$$number.$(P_REGION).run.app,_FIREBASE_API_KEY=$$fb_key,_FIREBASE_AUTH_DOMAIN=$$fb_domain
	@echo "$(P_TAG)" >$(LAST_TAG_FILE)

deploy: guard-project guard-vars guard-password guard-deploy-tag guard-tools .demo-init venv
	terraform -chdir=$(DEMO) apply $(APPLY_FLAGS) $(TF_VARS) -var image_tag=$(P_DEPLOY_TAG) -var python=$(P_PYTHON)
	@number="$$(gcloud projects describe $(P_PROJECT) --format='value(projectNumber)')"; \
	expected="https://galla-api-$$number.$(P_REGION).run.app"; \
	if ! terraform -chdir=$(DEMO) output -json api_urls | grep -qF "\"$$expected\""; then \
	  echo "WARNING: galla-web was built for $$expected, which is not a URL of galla-api; rebuild with make images"; fi

# Smoke test with the agent's login, email and shop from Terraform (read-only checks; QA D-103).
smoke: guard-project guard-vars guard-password .demo-init
	SMOKE_EMAIL="$$(terraform -chdir=$(DEMO) output -raw agent_email)" \
	SMOKE_SHOP="$$(terraform -chdir=$(DEMO) output -raw shop_id)" \
	API_URL="$$(terraform -chdir=$(DEMO) output -raw api_url)" \
	WEB_URL="$$(terraform -chdir=$(DEMO) output -raw web_url)" \
	SMOKE_PASSWORD="$${TF_VAR_agent_password:-}" \
	bash $(CURDIR)/smoke.sh

## Remove the demo (services, agent, secrets, accounts, repository). Bootstrap (state bucket,
## APIs) is always kept. The data bucket is kept too: it is taken out of the Terraform state
## first, so its objects never block the teardown (QA D-106). ALLOW_DATA_LOSS=1 deletes it
## instead (needs allow_data_loss = true applied before). The Gemini Enterprise registration is
## not removed (delete it in the console).
cloud-down: guard-project guard-vars guard-password .demo-init
	@$(if $(call truthy,ALLOW_DATA_LOSS),:,if terraform -chdir=$(DEMO) state list | grep -qx 'module.storage.google_storage_bucket.data'; then \
	  terraform -chdir=$(DEMO) state rm 'module.storage.google_storage_bucket.data' >/dev/null; \
	  echo "Data bucket kept (no longer managed by Terraform); delete it by hand if it is not needed."; fi)
	terraform -chdir=$(DEMO) destroy $(APPLY_FLAGS) $(TF_VARS)

# ================================================================ GKE track (P16)
# gke_enabled must live in terraform.tfvars, so every later apply (deploy, cloud-down) keeps it.
gke-plan: guard-project guard-vars guard-password guard-no-auto guard-gke-tfvars guard-tools .demo-init
	terraform -chdir=$(DEMO) plan -input=false $(TF_VARS) -out=$(GKE_PLAN)
	terraform -chdir=$(DEMO) show -json $(GKE_PLAN) | python3 $(CURDIR)/gke_plan_check.py
	@echo "Review the plan above; make gke-infra applies exactly this plan (U10)."

# Applies the reviewed saved plan (Terraform does not ask again for a saved plan), then KEDA,
# which Terraform shows and asks about.
gke-infra: guard-project guard-vars guard-password guard-no-auto guard-gke-tfvars guard-tools .demo-init
	@test -f $(DEMO)/$(GKE_PLAN) || { echo "No saved plan: run make gke-plan and review it first"; exit 2; }
	terraform -chdir=$(DEMO) apply -input=false $(GKE_PLAN)
	rm -f $(DEMO)/$(GKE_PLAN)
	terraform -chdir=$(K8S) init -input=false -reconfigure -backend-config=bucket=$(P_STATE_BUCKET)
	terraform -chdir=$(K8S) apply -input=true $(TF_VARS)

# U9: the key goes from the Keychain straight into Secret Manager. It is never echoed, written to a
# file, put on a command line or kept in Terraform state.
decisions-key: guard-project guard-no-auto guard-tools
	@command -v security >/dev/null || { echo "decisions-key: needs the macOS Keychain (security)"; exit 2; }
	@key="$$(security find-generic-password -s galla-decisions-api-key -w 2>/dev/null)" || { echo "Keychain item galla-decisions-api-key not found (U9)"; exit 2; }; \
	[[ $${#key} -ge 30 && "$$key" != *[[:space:]]* ]] || { echo "galla-decisions-api-key does not look like an API key"; exit 2; }; \
	printf '%s' "$$key" | gcloud secrets versions add galla-gemini-decisions-api-key --project=$(P_PROJECT) --data-file=- --format='value(name)'; \
	echo "Decisions API key added (value not shown)."

gke-creds: guard-project guard-vars guard-tools
	gcloud container clusters get-credentials $(CLUSTER) --project=$(P_PROJECT) --region=$(P_REGION) --dns-endpoint

k8s-check:
	bash $(CURDIR)/k8s/check.sh

# After gke-infra: the static IPs are known, so the overlays and the Skaffold verify step get the
# real sslip.io hosts (commit the result: hosts are public, not secret).
k8s-hosts: guard-project guard-vars .demo-init
	terraform -chdir=$(DEMO) output -json gke_hosts | python3 -c 'import json, re, sys; \
	h = json.load(sys.stdin); ok = re.compile(r"^(api|app)(-staging)?\.[0-9]{1,3}(\.[0-9]{1,3}){3}\.sslip\.io$$"); \
	assert h and all(ok.match(v) for v in h.values()), "gke_hosts missing or malformed"; \
	envs = {"prod": (h["api"], h["app"]), "staging": (h["api_staging"], h["app_staging"])}; \
	[open(f"$(CURDIR)/k8s/overlays/{e}/hosts.env", "w").write("# Written by make k8s-hosts from terraform output gke_hosts.\nAPI_HOST=%s\nAPP_HOST=%s\n" % envs[e]) for e in envs]; \
	p = "$(CURDIR)/skaffold.yaml"; s = open(p).read(); \
	s = re.sub(r"api-staging\.[0-9.]+\.sslip\.io", h["api_staging"], s); s = re.sub(r"app-staging\.[0-9.]+\.sslip\.io", h["app_staging"], s); \
	s = re.sub(r"(?<![-\w])api\.[0-9.]+\.sslip\.io", h["api"], s); s = re.sub(r"(?<![-\w])app\.[0-9.]+\.sslip\.io", h["app"], s); \
	open(p, "w").write(s); print("hosts:", ", ".join(sorted(h.values())))'

release: guard-project guard-vars guard-tag guard-clean guard-no-auto guard-gke-tfvars guard-tools .demo-init
	@sa="$$(terraform -chdir=$(DEMO) output -raw build_service_account)"; \
	repo="$$(terraform -chdir=$(DEMO) output -raw repository_id)"; \
	src="$$(terraform -chdir=$(DEMO) output -raw build_source_bucket)"; \
	api="$$(terraform -chdir=$(DEMO) output -json gke_hosts | python3 -c 'import json,sys; print(json.load(sys.stdin)["api"])')"; \
	fb_key="$$(terraform -chdir=$(DEMO) output -raw firebase_api_key)"; \
	fb_domain="$$(terraform -chdir=$(DEMO) output -raw firebase_auth_domain)"; \
	set -x; \
	gcloud builds submit $(P_ROOT) --project=$(P_PROJECT) --region=$(P_REGION) \
	  --config=$(CURDIR)/cloudbuild-gke.yaml --service-account="$$sa" --gcs-source-staging-dir="gs://$$src/source" \
	  --substitutions=_REGION=$(P_REGION),_REPO=$$repo,_TAG=$(P_TAG),_PIPELINE=$(PIPELINE),_WEB_API_URL=https://$$api,_FIREBASE_API_KEY=$$fb_key,_FIREBASE_AUTH_DOMAIN=$$fb_domain

# Production needs an approval in Cloud Deploy (U10 per release); this never approves.
promote: guard-project guard-vars guard-tag guard-no-auto guard-tools
	gcloud deploy releases promote --release=rel-$(P_TAG) --delivery-pipeline=$(PIPELINE) \
	  --project=$(P_PROJECT) --region=$(P_REGION) --to-target=$(PIPELINE)-prod
	@echo "Approve the rollout in Cloud Deploy (or: gcloud deploy rollouts approve ...) to start the canary."

gke-smoke: guard-project guard-vars guard-gke-env guard-tools .demo-init
	kubectl -n keda wait --for=condition=Available deployment --all --timeout=120s
	@hosts="$$(terraform -chdir=$(DEMO) output -json gke_hosts)"; \
	sfx=$(if $(filter prod,$(P_GKE_ENV)),,_staging); \
	api="$$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["api'"$$sfx"'"])' "$$hosts")"; \
	app="$$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["app'"$$sfx"'"])' "$$hosts")"; \
	curl -fsS --max-time 20 "https://$$api/health" && echo && \
	curl -fsS --max-time 20 -o /dev/null -w 'web %{http_code}\n' "https://$$app/"

# P22 retires Cloud Run. Until then this only shows the change; it never applies.
cloudrun-retire: guard-project guard-vars guard-password guard-no-auto guard-gke-tfvars .demo-init
	terraform -chdir=$(DEMO) plan -input=false -destroy $(TF_VARS) -target=module.api -target=module.web
	@echo "Plan only. P22 applies the retirement after the GKE track is verified."

# Python with httpx for the registration step (agent/deploy/register_gemini_enterprise.py).
venv: $(VENV)/bin/python
$(VENV)/bin/python:
	python3 -m venv $(VENV)
	$(VENV)/bin/pip install --quiet httpx==0.28.1

# ---------------------------------------------------------------- guards (no input in a shell)
guard-project:
	@$(if $(PROJECT_OK),:,echo "Set PROJECT=<google cloud project id>"; exit 2)

guard-vars:
	@$(if $(REGION_OK),:,echo "Set REGION=<region id such as asia-south1>"; exit 2)
	@$(if $(STATE_BUCKET_OK),:,echo "Set STATE_BUCKET=<bucket name> (lower-case letters, digits, - or _; no 'google')"; exit 2)
	@$(if $(PYTHON_OK),:,echo "Set PYTHON=<path to python> (no spaces or special characters)"; exit 2)
	@$(if $(ROOT_OK),:,echo "ROOT must be a path without spaces or special characters"; exit 2)

guard-tag:
	@$(if $(TAG_OK),:,echo "TAG must be an image tag (letters, digits, _ . -; not latest). Outside a git checkout set TAG=<tag>"; exit 2)

guard-deploy-tag:
	@$(if $(DEPLOY_TAG_OK),:,echo "TAG must be an image tag (letters, digits, _ . -; not latest). Outside a git checkout set TAG=<tag>"; exit 2)
	@$(if $(DEPLOY_TAG_BUILT),:,echo "No image was built for this working tree: run make images first, or set TAG=<built tag>"; exit 2)

guard-password:
	@[[ -n "$${TF_VAR_agent_password:-}" && "$(origin TF_VAR_agent_password)" != "command line" ]] || { echo "Export TF_VAR_agent_password (the agent's API password) in the environment, not on the make command line; it is never written to a file"; exit 2; }

guard-clean:
	@$(if $(DIRTY),$(if $(call truthy,ALLOW_DIRTY),:,echo "Uncommitted changes: commit first (images are tagged with the commit), or set ALLOW_DIRTY=1"; exit 2),:)

guard-tools:
	@for t in terraform gcloud python3 curl; do command -v $$t >/dev/null || { echo "$$t not found on PATH"; exit 2; }; done

guard-no-auto:
	@$(if $(call truthy,AUTO_APPROVE),echo "AUTO_APPROVE is refused for the GKE targets: every GKE apply is reviewed (U10)"; exit 2,:)

guard-gke-tfvars:
	@grep -Eq '^[[:space:]]*gke_enabled[[:space:]]*=[[:space:]]*true[[:space:]]*(#.*)?$$' $(DEMO)/terraform.tfvars 2>/dev/null || { echo "Set gke_enabled = true in deploy/terraform/envs/demo/terraform.tfvars (not with -var: later applies must keep it)"; exit 2; }

guard-gke-env:
	@$(if $(GKE_ENV_OK),:,echo "Set GKE_ENV=staging or GKE_ENV=prod"; exit 2)
