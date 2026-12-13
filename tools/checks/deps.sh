#!/usr/bin/env bash
# Copyright 2026 ImmersiveFusion
# SPDX-License-Identifier: Apache-2.0
#
# The go list -deps allowlist:
#   - generated code (baseline, chaos, payload) imports only the standard
#     library, google.golang.org/protobuf, go.opentelemetry.io/proto/otlp and
#     this module's generated packages;
#   - the decoder never depends on chaos or payload, and otherwise only on the
#     standard library, protobuf, otlp, the YAML reader, the baseline package
#     and this module's internal packages;
#   - the conformance package depends on the standard library only;
#   - cmd/scenario-conformance depends on the decoder and the conformance
#     package, never on chaos or payload.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

mod=$(go list -m)
status=0

nonstd() { go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' "$1"; }

check() { # check <package pattern> <extended regex of allowed non-standard imports>
  local pkg=$1 allow=$2 deps d
  deps=$(nonstd "$pkg")
  while IFS= read -r d; do
    [ -z "$d" ] && continue
    if ! [[ $d =~ $allow ]]; then
      echo "::error::$pkg depends on $d, which is outside its allowlist"
      status=1
    fi
  done <<<"$deps"
}

mod_re=${mod//./\\.}
pb='google\.golang\.org/protobuf(/.*)?'
otlp='go\.opentelemetry\.io/proto/otlp/.*'

for pkg in ./baseline/... ./chaos/... ./payload/...; do
  check "$pkg" "^($pb|$otlp|$mod_re/(baseline|chaos|payload)/.*)$"
done

check ./decoder "^($pb|$otlp|go\.yaml\.in/yaml/v3|$mod_re/(decoder|baseline/.*|internal/.*))$"
if nonstd ./decoder | grep -E "^$mod_re/(chaos|payload)(/|$)"; then
  echo "::error::the decoder depends on chaos or payload"
  status=1
fi

check ./conformance "^$mod_re/conformance$"

# The digest command scenario-proto runs: the decoder and the vectors only.
check ./cmd/scenario-conformance "^($pb|$otlp|go\.yaml\.in/yaml/v3|$mod_re/(cmd/scenario-conformance|decoder|conformance|baseline/.*|internal/.*))$"
if nonstd ./cmd/scenario-conformance | grep -E "^$mod_re/(chaos|payload)(/|$)"; then
  echo "::error::cmd/scenario-conformance depends on chaos or payload"
  status=1
fi

[ "$status" -eq 0 ] && echo "deps check: allowlists hold"
exit "$status"
