# Let Go locate its SDK if a toolchain upgrade left a stale environment.
ifdef GOROOT
ifeq ($(wildcard $(GOROOT)/bin/go),)
unexport GOROOT
endif
endif

.PHONY: build compile check install check-ingress

build: install

compile:
	cd cli && go build -trimpath -o bin/pk ./cmd/pk

check: compile
	cd cli && go vet ./... && go test -count=1 ./...
	cd apps/iam && npm test
	python3 cli/test_recovery.py

check-ingress:
	sh deploy/test.sh

install: compile
	@set -eu; \
	dir="$(HOME)/.local/bin"; \
	mkdir -p "$$dir"; \
	if [ -L "$$dir/pk" ] || [ -d "$$dir/pk" ]; then echo "Refusing to replace symlink or directory $$dir/pk" >&2; exit 1; fi; \
	tmp=$$(mktemp "$$dir/.pk.XXXXXX"); \
	trap 'rm -f "$$tmp"' EXIT; \
	install -m 755 cli/bin/pk "$$tmp"; \
	"$$tmp" perseus help >/dev/null; \
	mv -f "$$tmp" "$$dir/pk"; \
	cmp cli/bin/pk "$$dir/pk"; \
	echo "Installed $$dir/pk"; \
	selected=$$(command -v pk || true); \
	if [ "$$selected" != "$$dir/pk" ]; then \
		echo "PATH selects $${selected:-no pk}. Run $$dir/pk to test this build."; \
	elif command -v brew >/dev/null && [ -x "$$(brew --prefix)/bin/pk" ]; then \
		echo "This development build precedes Homebrew on PATH. Use $$(brew --prefix)/bin/pk for the release."; \
	fi

.PHONY: build-caddy publish-caddy
build-caddy:
	docker build -t perseus-caddy:local deploy/caddy

# Explicit release only. Use the resulting manifest digest for cluster deployments.
publish-caddy: check-ingress
	@test -n "$(CADDY_RELEASE)" || { echo "Set CADDY_RELEASE to a versioned tag"; exit 1; }
	docker buildx build --platform linux/arm64,linux/amd64 --push \
		-t "ghcr.io/saasak/perseus-caddy:$(CADDY_RELEASE)" deploy/caddy
	docker buildx imagetools inspect "ghcr.io/saasak/perseus-caddy:$(CADDY_RELEASE)"
