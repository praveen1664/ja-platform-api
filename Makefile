GO_VERSION := 1.26.5

APP_NAME := ja-platform-api
AIR      := $(shell go env GOPATH)/bin/air

# Go tool versions are pinned as `tool` directives in tools/<name>/go.mod, NOT here.
#
# They used to be Makefile variables (GOLANGCI_LINT_VER), which reads cleanly but means
# Dependabot cannot see them, and a pin with no update mechanism rots into
# stale-and-vulnerable while looking deliberate. It had already drifted: the Makefile said
# v2.10.1 while every developer's PATH had something else. As real modules they are ordinary
# tracked dependencies that get automated bumps.
#
# ONE MODULE PER TOOL, and both halves of that matter:
#
# Not the main go.mod, because these tools pull in hundreds of indirect dependencies, and
# osv-scanner and govulncheck gate on go.mod. Putting them there would fail the build over a
# CVE in a linter's dependency that never ships.
#
# Not one shared tools module either: Go unifies dependency versions across a module via MVS,
# so unrelated tools fight over shared dependencies and one of them stops compiling. A module
# each keeps resolution isolated.
#
# -modfile keeps the working directory intact. `go tool -C tools/x` also works but changes
# directory first, so a tool that scans "." would silently scan the tool's own directory and
# pass while checking nothing.
TOOLS      := go run -modfile
GOLANGCI   := $(TOOLS)=tools/golangci-lint/go.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint
GOVULNCHK  := $(TOOLS)=tools/govulncheck/go.mod golang.org/x/vuln/cmd/govulncheck
ACTIONLINT := $(TOOLS)=tools/actionlint/go.mod github.com/rhysd/actionlint/cmd/actionlint
GITLEAKS   := $(TOOLS)=tools/gitleaks/go.mod github.com/zricethezav/gitleaks/v8
NILAWAY    := $(TOOLS)=tools/nilaway/go.mod go.uber.org/nilaway/cmd/nilaway
OSVSCANNER := $(TOOLS)=tools/osv-scanner/go.mod github.com/google/osv-scanner/v2/cmd/osv-scanner

# Semgrep's version is pinned in tools/semgrep/requirements.txt, not here, so Dependabot's
# pip ecosystem can bump it. Same reason the Go tools are real modules.
SEMGREP_REQS := tools/semgrep/requirements.txt

# Semgrep is Python, so it cannot use the go run trick. It lives in an isolated venv under
# .tools/ rather than being installed globally: pinned exactly, no PEP 668
# externally-managed-environment fight, and removable with `make clean-tools`.
SEMGREP_VENV := .tools/semgrep
SEMGREP      := $(SEMGREP_VENV)/bin/semgrep

# Parallelism. The checks are independent processes, so they fan out across cores.
JOBS ?= $(shell sysctl -n hw.ncpu 2>/dev/null || nproc 2>/dev/null || echo 4)

# --output-sync groups each target's output instead of interleaving it, which is the
# difference between a readable parallel failure and mush. It arrived in GNU Make 4.0 and
# macOS still ships 3.81 from 2006.
#
# So: recurse through gmake when it exists (brew install make), otherwise through whatever
# invoked us, and only pass the flag when the make actually doing the work supports it.
SUBMAKE := $(shell command -v gmake 2>/dev/null || echo $(MAKE))
SUBMAKE_MAJOR := $(firstword $(subst ., ,$(shell $(SUBMAKE) --version 2>/dev/null | head -1 | tr -cd '0-9.' )))
OUTPUT_SYNC := $(shell test "$(SUBMAKE_MAJOR)" -ge 4 2>/dev/null && echo --output-sync=target)

# Which commits the history secret scan covers. Defaults to whatever this branch adds on top
# of the default branch, which is what a push is publishing. Override for a wider audit,
# e.g. SECRETS_LOG_OPTS=--all.
SECRETS_LOG_OPTS ?= origin/main..HEAD

.DEFAULT_GOAL := ci

# ---------------------------------------------------------------------------
# Composite targets. ci is a strict superset of prepush, which is a strict superset of
# precommit, so a hook and the pipeline cannot enforce different things.
# ---------------------------------------------------------------------------

.PHONY: ci
ci:
	@$(SUBMAKE) -j$(JOBS) $(OUTPUT_SYNC) ci-checks

.PHONY: ci-checks
ci-checks: prepush-checks semgrep build build-cli build-mcp

# Fast and offline. Everything here is quick enough that nobody is tempted to skip it.
#
# Recurses so the prerequisites fan out across cores. Doing it this way rather than telling
# people to remember `make -j` means the hook, CI and a bare `make precommit` all get the
# same parallelism.
.PHONY: precommit
precommit:
	@$(SUBMAKE) -j$(JOBS) $(OUTPUT_SYNC) precommit-checks

.PHONY: precommit-checks
precommit-checks: fmt-check vet lint nilaway tidy-check secrets actionlint test validate-skills

# Adds the checks that need the network, or that scan history rather than the working tree.
.PHONY: prepush
prepush:
	@$(SUBMAKE) -j$(JOBS) $(OUTPUT_SYNC) prepush-checks

.PHONY: prepush-checks
prepush-checks: precommit-checks vulncheck osv verify-deps secrets-history

.PHONY: print-go-version
print-go-version:
	@echo $(GO_VERSION)

# ---------------------------------------------------------------------------
# Build and test
# ---------------------------------------------------------------------------

.PHONY: build
build:
	go build -o bin/$(APP_NAME) ./cmd/server/

.PHONY: build-mcp
build-mcp:
	go build -o bin/jas-mcp ./cmd/mcp/

.PHONY: build-cli
build-cli:
	go build -o bin/jas ./cmd/jas/

.PHONY: install-cli
install-cli: build-cli
	@chmod +x bin/jas
	@mv bin/jas /usr/local/bin/jas
	@echo "CLI installed to /usr/local/bin/jas"

# -race is not optional here: the diagnostics service fans out a goroutine per workload and
# per pod, and the first run of this target found a real race in its test.
.PHONY: test
test:
	go test -race ./...

.PHONY: test-coverage
test-coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

# Floor set to today's measurement, so it can only ratchet up.
#
# It moved down once, from 58 to 57.8, and that is recorded rather than quietly rounded:
# the gosec and nilaway work added ~30 statements of defensive branches (HTTP server
# timeouts, nil guards, fail-closed error paths) in cmd/server wiring and MCP setup, which
# unit tests cannot reach. Tests were added for every guard that IS reachable — the service
# nil-result paths, the handler 404, the empty-path rejections, the OIDC issuer check — and
# they recovered 0.1 of the 0.4. Lowering a floor to accommodate your own change is a bad
# habit, so: this is the only time it goes down, and the next commit that touches coverage
# raises it.
COVERAGE_MIN ?= 57.8

# Deliberately NOT in precommit-checks: it re-runs the whole suite with coverage on top of
# `test`, which doubles the hook's runtime for a number that moves slowly. Run it before
# touching a package you expect to shrink, and in the commit that raises the floor.
.PHONY: cover-check
cover-check:
	@go test -race -coverprofile=coverage.out ./... >/dev/null
	@total=$$(go tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
	echo "total coverage: $$total% (floor $(COVERAGE_MIN)%)"; \
	awk -v t="$$total" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(t+0 >= m+0) }' || \
		{ echo "coverage $$total% is below the $(COVERAGE_MIN)% floor"; exit 1; }

.PHONY: validate-skills
validate-skills:
	@go run scripts/validate-skills.go config/skills

# ---------------------------------------------------------------------------
# Static analysis
# ---------------------------------------------------------------------------

.PHONY: lint
lint:
	$(GOLANGCI) run

.PHONY: vet
vet:
	go vet ./...

# Lints the GitHub Actions workflows themselves, including the ${{ }} injection class.
.PHONY: actionlint
actionlint:
	$(ACTIONLINT)

# Nil-flow analysis, deeper than the nilerr and nilnil linters: it traces a nil from where
# it is produced to where it is dereferenced, across function and interface boundaries.
#
# -include-pkgs scopes the analysis to first-party code, and it is what makes this usable:
# unscoped it also reports flows whose source is stdlib or a vendor SDK — net/http's Do
# returning (resp, err), go-github's list calls — which nilaway cannot know are non-nil on
# the success path. That was 20 of the original 55 findings and 70 of the 75 seconds.
# Scoped: 4.5s, and every finding is in code we can actually fix.
.PHONY: nilaway
nilaway:
	$(NILAWAY) -include-pkgs=github.com/justadvancetechnology/ja-platform-api ./...

# Project invariants that no off-the-shelf linter knows about. Rules live in .semgrep/.
#
# In ci-checks rather than precommit-checks because it needs the venv from `make install`,
# and a check that fails on a fresh clone with "not installed" trains people to skip the
# hook. CI always has it.
.PHONY: semgrep
semgrep:
	@if [ ! -x "$(SEMGREP)" ]; then \
		echo "semgrep not installed. run: make install-semgrep"; exit 1; \
	fi
	$(SEMGREP) scan --config .semgrep --error --quiet .

.PHONY: fmt
fmt:
	$(GOLANGCI) fmt
	$(GOLANGCI) run --fix

.PHONY: fmt-check
fmt-check:
	$(GOLANGCI) fmt --diff

.PHONY: lint-fix
lint-fix: fmt tidy

# ---------------------------------------------------------------------------
# Secrets and dependencies
# ---------------------------------------------------------------------------

# Working tree only: fast, offline, catches a secret before it is ever committed.
.PHONY: secrets
secrets:
	$(GITLEAKS) dir . --no-banner --redact

# History of the commits being pushed, not every ref in the repo.
#
# Scoped deliberately. Removing a secret in a later commit does not unexpose it, so history
# matters, but scanning all refs means unrelated branches can fail your push. That is how a
# check gets bypassed out of habit and then stops meaning anything. This asks the question a
# push should ask: is there a secret in what I am about to publish.
#
# Use `make secrets-all` for the whole-repo question, which is an audit, not a gate.
.PHONY: secrets-history
secrets-history:
	$(GITLEAKS) git . --no-banner --redact --log-opts="$(SECRETS_LOG_OPTS)"

.PHONY: secrets-all
secrets-all:
	$(GITLEAKS) git . --no-banner --redact

.PHONY: vulncheck
vulncheck:
	$(GOVULNCHK) ./...

# Broader vulnerability database than govulncheck, and it reads the lockfile rather than
# reachable call paths, so the two genuinely overlap rather than duplicate.
#
# Scoped to the main module deliberately, NOT --recursive. Recursive walks into tools/ and
# gates the build on CVEs in linter dependencies that never ship, which is how a security
# gate earns a reputation for crying wolf and then gets switched off. Dev tooling is a real
# supply-chain surface, just a different risk with a different response, so it gets its own
# advisory target below.
.PHONY: osv
osv:
	$(OSVSCANNER) scan source --lockfile go.mod

# Advisory, not a gate. Tells you a tool needs bumping; does not block shipping.
.PHONY: osv-tools
osv-tools:
	@for d in tools/*/; do echo "--- $$d"; $(OSVSCANNER) scan source --lockfile "$$d/go.mod" || true; done

.PHONY: tidy
tidy:
	go mod tidy
	@for d in tools/*/; do go -C "$$d" mod tidy || exit 1; done

# Fails if any go.mod or go.sum would change. Catches a dependency added without tidying.
# All modules, or the tool modules silently drift.
.PHONY: tidy-check
tidy-check:
	go mod tidy -diff
	@for d in tools/*/; do go -C "$$d" mod tidy -diff || exit 1; done

.PHONY: verify-deps
verify-deps:
	go mod verify
	@for d in tools/*/; do go -C "$$d" mod verify >/dev/null || exit 1; done
	@echo "all modules verified"

# ---------------------------------------------------------------------------
# Development
# ---------------------------------------------------------------------------

.PHONY: run
run:
	@test -x $(AIR) || { echo "air not found, running setup..."; $(MAKE) setup; }
	$(AIR)

.PHONY: setup
setup:
	@go install github.com/air-verse/air@latest
	@echo "air installed"

# Pre-warms the tool modules into the module cache. Nothing requires it: every target above
# invokes its tool through `go run`, which builds on demand.
#
# Iterates the tool modules rather than listing them, so adding a tools/<name>/ directory is
# the only step and this cannot drift from what the check targets invoke.
.PHONY: install
install: install-tools install-semgrep
	@echo "tools installed. enable hooks with: make hooks"

.PHONY: install-semgrep
install-semgrep:
	python3 -m venv $(SEMGREP_VENV)
	# Upgrade pip and wheel, but NOT setuptools: semgrep needs pkg_resources, which
	# setuptools removed in v81, so the version is pinned in the requirements file.
	$(SEMGREP_VENV)/bin/python -m pip install --quiet --upgrade pip wheel
	$(SEMGREP_VENV)/bin/python -m pip install --quiet -r $(SEMGREP_REQS)
	@$(SEMGREP) --version

.PHONY: install-tools
install-tools:
	@for d in tools/*/; do echo "installing $$d"; go -C "$$d" install tool || exit 1; done

# pre-commit refuses to install while core.hooksPath is set, even when it points at the
# default .git/hooks — which is exactly how this repo was configured, so the target used to
# fail with "cowardly refusing" and no way forward. Unset it only when it is redundant;
# a hooksPath pointing somewhere else is someone's deliberate setup and is left alone.
.PHONY: hooks
hooks:
	@current="$$(git config --local --get core.hooksPath || true)"; \
	default="$$(git rev-parse --git-path hooks)"; \
	if [ -n "$$current" ] && [ "$$current" != "$$default" ]; then \
		echo "core.hooksPath points at $$current, not the default."; \
		echo "Leaving it alone. Unset it yourself if you want the managed hooks."; \
		exit 1; \
	elif [ -n "$$current" ]; then \
		echo "unsetting redundant core.hooksPath ($$current)"; \
		git config --local --unset-all core.hooksPath; \
	fi
	pre-commit install --install-hooks
	pre-commit install --hook-type pre-push
	@echo "hooks enabled: pre-commit runs 'make precommit', pre-push runs 'make prepush'"

.PHONY: clean
clean:
	rm -rf bin coverage.out

.PHONY: clean-tools
clean-tools:
	rm -rf .tools

# ---------------------------------------------------------------------------
# Developer scripts
# ---------------------------------------------------------------------------

.PHONY: run-script-project
run-script-project:
	go run scripts/project/main.go -json -name=lima | jq

.PHONY: run-script-k8s-app-get
run-script-k8s-app-get:
	go run scripts/k8s-app/main.go get

.PHONY: run-script-k8s-app-update
run-script-k8s-app-update:
	go run scripts/k8s-app/main.go update

.PHONY: run-script-pull-request-list
run-script-pull-request-list:
	go run scripts/pull-requests/main.go -label group:ja -label provider:aws

.PHONY: run-scripts
run-scripts: run-script-project run-script-k8s-app-get run-script-k8s-app-update run-script-pull-request-list
