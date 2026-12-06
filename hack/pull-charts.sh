#!/usr/bin/env bash

# Download and verify the chart bundle pinned in charts.lock.
#
# Usage:
#   ./hack/pull-charts.sh
#   ./hack/pull-charts.sh --skip-verify
#
# Environment:
#   CHARTS_REGISTRY  Override the registry in charts.lock.
#   CHARTS_DIR       Override the output directory.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCK="$ROOT/charts.lock"
OUT="${CHARTS_DIR:-$ROOT/internal/charts/bundle}"
SKIP_VERIFY=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-verify)
      SKIP_VERIFY=true
      shift
      ;;
    *)
      echo "Unknown argument: $1" >&2
      exit 1
      ;;
  esac
done

if ! command -v helm >/dev/null 2>&1; then
  echo "helm is required to pull the chart bundle." >&2
  exit 1
fi

if [[ "$SKIP_VERIFY" != true ]] && ! command -v cosign >/dev/null 2>&1; then
  echo "cosign is required to verify the chart bundle. Install cosign or pass --skip-verify." >&2
  exit 1
fi

if [[ ! -f "$LOCK" ]]; then
  echo "charts.lock not found at $LOCK" >&2
  exit 1
fi

registry="$(awk '$1 == "registry:" { print $2; exit }' "$LOCK")"
registry="${CHARTS_REGISTRY:-$registry}"

if [[ -z "$registry" ]]; then
  echo "charts.lock has no registry" >&2
  exit 1
fi

image_registry="${registry#oci://}"
mkdir -p "$OUT"

while read -r name version; do
  [[ -n "$name" ]] || continue
  echo "Pulling ${name}:${version} from ${registry}"
  helm pull "${registry}/${name}" --version "$version" --destination "$OUT"

  if [[ "$SKIP_VERIFY" != true ]]; then
    echo "Verifying ${name}:${version}"
    cosign verify --key "$ROOT/cosign.pub" "${image_registry}/${name}:${version}" >/dev/null
  fi
done < <(awk '/^[[:space:]]+[a-z0-9-]+:/ { gsub(/^[[:space:]]+/, "", $1); gsub(/:$/, "", $1); print $1, $2 }' "$LOCK")

echo "Chart bundle is in $OUT"
