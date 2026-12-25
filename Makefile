TARGETS := linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64
# Everything except the Gio desktop app, which needs cgo on Linux/macOS.
CLI_PKGS = $(shell go list ./... | grep -v -e /internal/gui -e /cmd/tapo-viewer)

.PHONY: test vet cross dist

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
