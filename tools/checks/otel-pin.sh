#!/usr/bin/env bash
# Copyright 2026 ImmersiveFusion
# SPDX-License-Identifier: Apache-2.0
#
# The cross-repo OTel pin check: the opentelemetry-proto tag
# that scenario-proto pins must equal the go.opentelemetry.io/proto/otlp
# version this module requires, because the generated code maps OTel imports
# onto that Go module.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

otel="scenario-proto/third_party/opentelemetry-proto"
fail() { echo "::error::OTel pin check: $*"; exit 1; }

want=$(go list -m -f '{{.Version}}' go.opentelemetry.io/proto/otlp)
[ -n "$want" ] || fail "go.mod does not require go.opentelemetry.io/proto/otlp"
[ -d "$otel" ] || fail "$otel is not checked out (check out with submodules: recursive)"
# Without its own checkout, git -C would fall through to an enclosing repo.
prefix=$(git -C "$otel" rev-parse --show-prefix 2>/dev/null) || fail "$otel is not a git checkout"
[ -z "$prefix" ] || fail "$otel is not a checked-out submodule (check out with submodules: recursive)"

# A shallow submodule checkout carries no tags. Fetch only the expected one,
# then ask git which tag names the checked-out commit.
git -C "$otel" fetch --quiet --depth=1 origin "refs/tags/$want:refs/tags/$want" || fail "tag $want not found upstream"
got=$(git -C "$otel" describe --tags --exact-match 2>/dev/null || true)
[ "$got" = "$want" ] || fail "scenario-proto pins opentelemetry-proto at '${got:-an untagged commit}'; go.mod requires otlp $want"

echo "OTel pin check: opentelemetry-proto $got matches otlp $want"
