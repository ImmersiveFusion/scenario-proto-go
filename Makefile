# Copyright 2026 ImmersiveFusion
# SPDX-License-Identifier: Apache-2.0

SHELL := bash
.SHELLFLAGS := -euo pipefail -c

BUF_VERSION := v1.76.0
PROTOC_GEN_GO_VERSION = $(shell go list -m -f '{{.Version}}' google.golang.org/protobuf)
TOOLS := $(CURDIR)/.tools
# Directories that hold only generated code. `make regen` deletes and rewrites them.
GEN_DIRS := baseline chaos payload
SUBMODULE := scenario-proto

.PHONY: all tools regen drift sync-conformance conformance-drift \
	check-submodule check-otel-pin check-deps fmt-check vet test ci

all: ci

## tools: install buf and protoc-gen-go, pinned, into ./.tools
tools:
	GOBIN=$(TOOLS) go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
	GOBIN=$(TOOLS) go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)

## regen: regenerate the Go bindings from the scenario-proto submodule
regen: tools
	@test -f $(SUBMODULE)/buf.yaml || { echo "$(SUBMODULE) is not checked out: git submodule update --init --recursive"; exit 1; }
	rm -rf $(GEN_DIRS)
	cd $(SUBMODULE) && PATH="$(TOOLS):$$PATH" "$(TOOLS)/buf" generate --template ../buf.gen.yaml --path immersivefusion -o ..

## drift: regenerate and fail if the committed generated code differs
drift: regen
	@changes="$$(git status --porcelain -- $(GEN_DIRS))"; \
	if [ -n "$$changes" ]; then \
		echo "Generated code differs from a fresh make regen:"; echo "$$changes"; git --no-pager diff --stat -- $(GEN_DIRS); \
		echo "Run make regen and commit the result."; exit 1; \
	fi

## sync-conformance: copy the submodule's conformance/ into conformance/testdata/ (embedded)
sync-conformance:
	@test -d $(SUBMODULE)/conformance || { echo "$(SUBMODULE)/conformance is missing"; exit 1; }
	find conformance/testdata -mindepth 1 -maxdepth 1 ! -name .keep -exec rm -rf {} +
	cp -R $(SUBMODULE)/conformance/. conformance/testdata/

## conformance-drift: fail if the embedded copy differs from the submodule's conformance/
conformance-drift:
	@test -d $(SUBMODULE)/conformance || { echo "$(SUBMODULE)/conformance is missing"; exit 1; }
	@diff -r -x .keep $(SUBMODULE)/conformance conformance/testdata || { echo "conformance/testdata differs from $(SUBMODULE)/conformance: run make sync-conformance"; exit 1; }

## check-submodule: the submodule URL, the strict x.y.z tag pin, and versions.yaml agree
check-submodule:
	tools/checks/submodule.sh

## check-otel-pin: the OTel proto tag inside scenario-proto equals the otlp version in go.mod
check-otel-pin:
	tools/checks/otel-pin.sh

## check-deps: the go list -deps allowlist for generated code, the decoder and conformance
check-deps:
	tools/checks/deps.sh

fmt-check:
	@out="$$(gofmt -l $$(git ls-files '*.go'))"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

test:
	go test ./...

## ci: everything build-check.yaml runs
ci: drift conformance-drift check-submodule check-otel-pin check-deps fmt-check vet test
