#!/usr/bin/env bash
# Copyright 2026 ImmersiveFusion
# SPDX-License-Identifier: Apache-2.0
#
# The scenario-proto submodule guard:
#   - .gitmodules holds exactly one submodule, at path scenario-proto, whose URL
#     is exactly the scenario-proto GitHub repo;
#   - its branch (Renovate tag mode) is a strict x.y.z tag;
#   - the committed gitlink is the commit that tag points at upstream;
#   - versions.yaml releases this module as v<that tag>.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

want_url="https://github.com/ImmersiveFusion/scenario-proto.git"
want_path="scenario-proto"
strict_tag='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

fail() { echo "::error::submodule check: $*"; exit 1; }

[ -f .gitmodules ] || fail ".gitmodules is missing"
count=$(git config -f .gitmodules --get-regexp '^submodule\..*\.path$' | wc -l)
[ "$count" -eq 1 ] || fail ".gitmodules declares $count submodules; want exactly 1"

path=$(git config -f .gitmodules --get submodule.scenario-proto.path || true)
url=$(git config -f .gitmodules --get submodule.scenario-proto.url || true)
branch=$(git config -f .gitmodules --get submodule.scenario-proto.branch || true)

[ "$path" = "$want_path" ] || fail "path is '$path'; want '$want_path'"
[ "$url" = "$want_url" ] || fail "url is '$url'; want exactly '$want_url'"
[[ "$branch" =~ $strict_tag ]] || fail "branch is '$branch'; want a strict x.y.z scenario-proto tag"

gitlinks=$(git ls-files -s | awk '$1 == "160000"')
[ -n "$gitlinks" ] || fail "no gitlink in the index; the submodule has not been added yet (see RELEASING.md)"
[ "$(printf '%s\n' "$gitlinks" | wc -l)" -eq 1 ] || fail "want exactly one gitlink in the index, found: $gitlinks"
pinned=$(printf '%s\n' "$gitlinks" | awk -v p="$want_path" '$4 == p { print $2 }')
[ -n "$pinned" ] || fail "the gitlink is not at $want_path: $gitlinks"

remote=$(git ls-remote --tags "$want_url" "refs/tags/$branch" "refs/tags/$branch^{}")
tag_commit=$(printf '%s\n' "$remote" | awk -v r="refs/tags/$branch^{}" '$2 == r { print $1 }')
[ -n "$tag_commit" ] || tag_commit=$(printf '%s\n' "$remote" | awk -v r="refs/tags/$branch" '$2 == r { print $1 }')
[ -n "$tag_commit" ] || fail "tag $branch does not exist on $want_url"
[ "$pinned" = "$tag_commit" ] || fail "gitlink is $pinned; tag $branch is $tag_commit"

version=$(awk '$1 == "version:" { print $2; exit }' versions.yaml)
[ "$version" = "v$branch" ] || fail "versions.yaml version is '$version'; want 'v$branch' to match the submodule tag"

echo "submodule check: $want_path pinned at $branch ($pinned); versions.yaml $version"
