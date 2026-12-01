VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)
TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: test build cross tray
test:
	go test ./...
build:
	go build -ldflags "$(LDFLAGS)" -o bin/copy-count ./cmd/copy-count
cross:
	@for t in $(TARGETS); do \
	  os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  echo "-> $$os/$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "$(LDFLAGS)" -o bin/copy-count-$$os-$$arch$$ext ./cmd/copy-count || exit 1; \
	done

# Variante con icono de bandeja (Linux y Windows; en macOS exige CGO).
tray:
	@for t in linux/amd64 linux/arm64 windows/amd64; do \
	  os=$${t%/*}; arch=$${t#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  echo "-> tray $$os/$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "$(LDFLAGS)" -o bin/copy-count-tray-$$os-$$arch$$ext ./cmd/copy-count-tray || exit 1; \
	done
