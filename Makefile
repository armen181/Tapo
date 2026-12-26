TARGETS := linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64
# The version stamped into binaries: the tag on a release, else what git says.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.buildVersion=$(VERSION)
# Everything except the Gio desktop app, which needs cgo on Linux/macOS.
CLI_PKGS = $(shell go list ./... | grep -v -e /internal/gui -e /cmd/tapo-viewer)

.PHONY: test vet cross dist gui gui-windows release release-cli release-gui-linux release-gui-macos checksums screenshots

test:
	go test -tags novulkan ./...

vet:
	go vet -tags novulkan ./...

cross:
	@for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		echo "build $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -o /dev/null $(CLI_PKGS) || exit 1; \
	done

dist:
	@mkdir -p dist
	@for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; ext=""; \
		if [ "$$os" = windows ]; then ext=".exe"; fi; \
		echo "dist/tapo-go-$$os-$$arch$$ext"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="$(LDFLAGS)" \
			-o dist/tapo-go-$$os-$$arch$$ext ./cmd/tapo-go || exit 1; \
	done
	@$(MAKE) --no-print-directory gui-windows
	@if [ "$$(uname)" = Linux ]; then $(MAKE) --no-print-directory gui; \
	else echo "skipping the Linux desktop app (build it on Linux with make gui)"; fi

# The desktop app. Linux needs cgo (built natively; novulkan avoids the Vulkan
# headers). Windows builds without cgo from any OS. macOS: build on a Mac with
# `go build -o dist/tapo-viewer ./cmd/tapo-viewer`.
gui:
	@mkdir -p dist
	go build -tags novulkan -trimpath -ldflags="$(LDFLAGS)" -o dist/tapo-viewer-linux-$$(go env GOARCH) ./cmd/tapo-viewer

gui-windows:
	@mkdir -p dist
	@for arch in amd64 arm64; do \
		echo "dist/tapo-viewer-windows-$$arch.exe"; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch go build -trimpath -ldflags="-H windowsgui $(LDFLAGS)" \
			-o dist/tapo-viewer-windows-$$arch.exe ./cmd/tapo-viewer || exit 1; \
	done

# Release archives in dist/release/ (what the tag's GitHub workflow
# publishes). macOS archives need a Mac: make release-gui-macos there.
release: # in order: the checksums need every archive
	$(MAKE) --no-print-directory release-cli
	$(MAKE) --no-print-directory release-gui-linux
	$(MAKE) --no-print-directory checksums

release-cli:
	sh scripts/release.sh cli $(VERSION)

release-gui-linux:
	sh scripts/release.sh gui-linux $(VERSION)

release-gui-macos:
	sh scripts/release.sh gui-macos $(VERSION)

checksums:
	sh scripts/release.sh checksums

# The README's screenshots: the real app drawn off-screen with made-up
# cameras and scenes (internal/gui/readme_shots_test.go). Needs a GPU.
screenshots:
	TAPO_README_SHOTS=1 go test -count=1 -tags novulkan -run '^TestReadmeScreenshots$$' ./internal/gui/
