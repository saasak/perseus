#!/bin/sh
# Prepare a disposable build directory without modifying the module cache.
set -eu
for module in github.com/caddyserver/caddy/v2 github.com/psviderski/uncloud github.com/unlabs-dev/caddy-uncloud; do
    go mod download "$module"
    src=$(go list -m -f '{{.Dir}}' "$module")
    test -n "$src"
    dest="./$(basename "$module")-src"
    test ! -e "$dest"
    cp -R "$src" "$dest"
    chmod -R u+w "$dest"
    go mod edit -replace="$module=$dest"
done

# The storage plugin talks only to uncloud's Unix socket. The SSH connector
# imports the machine daemon and registry, which do not belong in the proxy.
connector=uncloud-src/pkg/client/connector
mkdir _excluded
mv "$connector/ssh.go" "$connector/sshcli.go" "$connector/tcp.go" _excluded/
(cd v2-src/caddyconfig/httpcaddyfile && git apply -p0 < ../../../global.patch)
(cd v2-src/modules/caddyhttp/reverseproxy/forwardauth && git apply -p0 < ../../../../../forwardauth.patch)
cp confirm.go.inc caddy-uncloud-src/storage/perseus.go
