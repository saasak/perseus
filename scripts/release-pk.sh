#!/usr/bin/env bash
# Build reproducible archives. The workflow publishes only the files in dist/.
set -euo pipefail
tag=${1:?expected vMAJOR.MINOR.PATCH}
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || exit 2
mkdir dist
cd cli
for os in darwin linux; do
  for arch in amd64 arm64; do
    name="pk_${tag#v}_${os}_${arch}"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.cliVersion=$tag" -o ../dist/pk ./cmd/pk
    if [[ $os == "$(go env GOHOSTOS)" && $arch == "$(go env GOHOSTARCH)" ]]; then
      [[ $(../dist/pk --version) == "pk $tag" ]]
      ../dist/pk perseus help >/dev/null
    fi
    tar --format=ustar --mtime=@0 --owner=0 --group=0 --numeric-owner --mode=0755 \
      -C ../dist -cf - pk | gzip -n > "../dist/$name.tar.gz"
  done
done
cd ../dist
sha256sum *.tar.gz > SHA256SUMS
