#!/bin/sh
# Makes the packages: sh package.sh <version> <amd64 or arm64> <program> <install.sh> <folder>
set -eu
export VERSION="$1" ARCH="$2" PROGRAM="$3" SCRIPT="$4"
cd "$(dirname "$0")/../.."
for kind in deb rpm; do
  go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package -f deploy/package/nfpm.yaml -p $kind -t "$5" >/dev/null
done
