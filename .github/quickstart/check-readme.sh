#!/usr/bin/env bash
# Copyright 2026 ImmersiveFusion
# SPDX-License-Identifier: Apache-2.0
#
# Fails when the copies the quickstart job runs have drifted from README.md:
# the Go program (quick start step 3) and the YAML scenario in the
# copy-and-paste example (the bash heredoc and the PowerShell here-string).
# Before the README has a quick start (it arrives with the docs pull
# request), it says so and passes.
#
# Usage: check-readme.sh <repo root>
set -euo pipefail

root="$1"
readme="$root/README.md"
here="$root/.github/quickstart"

if ! grep -q '^## Quick start$' "$readme"; then
  echo "README.md has no '## Quick start' section yet; nothing to compare."
  exit 0
fi

# Step 3: the go block, indented three spaces inside the numbered list.
awk '/^   ```go$/{f=1;next} f&&/^   ```$/{f=0} f{sub(/^   /,""); print}' "$readme" > "$RUNNER_TEMP/readme-main.go"
if ! diff -u "$here/main.go" "$RUNNER_TEMP/readme-main.go"; then
  echo "::error::README quick start step 3: the program differs from .github/quickstart/main.go. Update the copy."
  exit 1
fi

# Copy-and-paste example, bash: the heredoc body.
awk "/^cat > scenario.yaml <<'EOF'\$/{f=1;next} /^EOF\$/{f=0} f" "$readme" > "$RUNNER_TEMP/readme-scenario.yaml"
if ! diff -u "$here/scenario.yaml" "$RUNNER_TEMP/readme-scenario.yaml"; then
  echo "::error::README copy-and-paste example (bash): the YAML differs from .github/quickstart/scenario.yaml. Update the copy."
  exit 1
fi

# Copy-and-paste example, PowerShell 7: the here-string body, if present.
if grep -q "^@'\$" "$readme"; then
  awk "/^@'\$/{f=1;next} /^'@ /{f=0} f" "$readme" > "$RUNNER_TEMP/readme-scenario-ps.yaml"
  if ! diff -u "$here/scenario.yaml" "$RUNNER_TEMP/readme-scenario-ps.yaml"; then
    echo "::error::README copy-and-paste example (PowerShell): the YAML differs from .github/quickstart/scenario.yaml."
    exit 1
  fi
fi

echo "The quickstart copies match README.md."
