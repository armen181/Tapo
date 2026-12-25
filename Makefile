TARGETS := linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64
# Everything except the Gio desktop app, which needs cgo on Linux/macOS.
CLI_PKGS = $(shell go list ./... | grep -v -e /internal/gui -e /cmd/tapo-viewer)

.PHONY: test vet cross dist gui gui-windows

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
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="-s -w" \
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
	go build -tags novulkan -trimpath -ldflags="-s -w" -o dist/tapo-viewer-linux-$$(go env GOARCH) ./cmd/tapo-viewer

gui-windows:
	@mkdir -p dist
	@for arch in amd64 arm64; do \
		echo "dist/tapo-viewer-windows-$$arch.exe"; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch go build -trimpath -ldflags="-H windowsgui -s -w" \
			-o dist/tapo-viewer-windows-$$arch.exe ./cmd/tapo-viewer || exit 1; \
	done
