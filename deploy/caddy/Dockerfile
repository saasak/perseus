FROM --platform=$BUILDPLATFORM caddy:2.11.9-builder@sha256:409a9e515de42fb07fda78ac23b0c37f75d6a039858c399cad3de5c1c97eeeeb AS builder
COPY global.patch /tmp/global.patch
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download github.com/caddyserver/caddy/v2@v2.11.9 && \
    cp -R /go/pkg/mod/github.com/caddyserver/caddy/v2@v2.11.9 /src && \
    cd /src/caddyconfig/httpcaddyfile && git apply -p0 < /tmp/global.patch
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH xcaddy build v2.11.9 \
    --replace github.com/caddyserver/caddy/v2=/src \
    --with github.com/unlabs-dev/caddy-uncloud/storage@v0.1.4 \
    --with github.com/caddy-dns/cloudflare@v0.2.4

FROM caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0
RUN apk add --no-cache curl
COPY --from=builder /usr/bin/caddy /usr/bin/caddy
LABEL org.opencontainers.image.source="https://github.com/saasak/perseus"
