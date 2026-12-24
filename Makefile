# Let Go locate its SDK if a toolchain upgrade left a stale environment.
ifdef GOROOT
ifeq ($(wildcard $(GOROOT)/bin/go),)
unexport GOROOT
endif
endif

.PHONY: build compile check install

build: install

compile:
	cd cli && go build -trimpath -o bin/pk ./cmd/pk

check:
	cd cli && go vet ./... && go test -count=1 ./...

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
	echo "Installed $$dir/pk"
