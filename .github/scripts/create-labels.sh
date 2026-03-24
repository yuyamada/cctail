#\!/usr/bin/env bash
# Creates the standard label set for yuyamada/cctail.
# Usage: REPO=yuyamada/cctail bash .github/scripts/create-labels.sh
set -euo pipefail

REPO="${REPO:-yuyamada/cctail}"

create_label() {
  local name="$1" description="$2" color="$3"
  gh label create "$name" \
    --description "$description" \
    --color "$color" \
    --repo "$REPO" \
    --force 2>&1 || true
  echo "  label: $name"
}

echo "Creating labels for $REPO..."

create_label "bug"             "Something is broken"                        "d73a4a"
create_label "feat"            "New feature or enhancement"                 "0075ca"
create_label "chore"           "Maintenance, tooling, CI"                   "e4e669"
create_label "perf"            "Performance improvement"                    "0e8a16"
create_label "docs"            "Documentation only"                         "cfd3d7"
create_label "good first issue" "Low-complexity entry point for contributors" "7057ff"
create_label "blocked"         "Waiting on something external"              "e08000"

echo "Done."
