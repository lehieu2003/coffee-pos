# Chạy cho một phần: make test MODULES=server
MODULES ?= api server desktop
VERSION ?= dev

unknown := $(filter-out $(patsubst %/go.mod,%,$(wildcard */go.mod)),$(MODULES))
ifneq ($(unknown),)
$(error MODULES có tên không tồn tại: $(unknown))
endif
ifeq ($(strip $(MODULES)),)
$(error MODULES đang rỗng)
endif

# Dùng đúng bản Go trong go.mod, kể cả với công cụ chạy bằng "go run pkg@version".
export GOTOOLCHAIN := go$(shell awk '$$1 == "go" { print $$2 }' server/go.mod)
export CGO_ENABLED := 0

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
VERSION_VAR := github.com/lehieu2003/coffee-pos/server/internal/version.Version

# Lệnh go báo lỗi với module chưa có file Go nào (api, cho đến khi có hợp đồng API).
has_go = test -f $(1)/go.mod || { echo "$(1): không có module này" >&2; exit 1; }; \
	find $(1) -name '*.go' | grep -q . || { echo "$(1): chưa có file Go, bỏ qua"; exit 0; }

# Mã băm của mọi file không bị .gitignore bỏ qua.
snapshot = git ls-files -co --exclude-standard -z | xargs -0 shasum 2>/dev/null

.PHONY: check lint test build generate generate-check test-changed-parts

check:
	@$(MAKE) --no-print-directory generate-check
	@$(MAKE) --no-print-directory test-changed-parts lint test build

lint: $(MODULES:%=lint-%)
test: $(MODULES:%=test-%)
build: $(MODULES:%=build-%)
generate: $(MODULES:%=generate-%)

generate-check:
	@before="$$($(snapshot))"; \
	$(MAKE) --no-print-directory generate || exit 1; \
	after="$$($(snapshot))"; \
	if [ "$$before" != "$$after" ]; then \
		echo "make generate làm thay đổi file. Hãy commit kết quả:"; \
		git status --short; \
		exit 1; \
	fi

# Test bộ lọc của CI.
test-changed-parts:
	@.github/scripts/changed-parts_test.sh

lint-%:
	@$(call has_go,$*); cd $* && $(GOLANGCI_LINT) run

test-desktop:
	cd desktop && go test ./...
	cd desktop && go tool mygo vet .

test-%:
	@$(call has_go,$*); cd $* && CGO_ENABLED=1 go test -race ./...

build-server:
	cd server && go build -trimpath -ldflags "-X $(VERSION_VAR)=$(VERSION)" -o bin/ ./cmd/coffee-server

# Biên dịch chéo: GOOS=windows GOARCH=arm64 make build MODULES=desktop
build-desktop:
	cd desktop && go build -trimpath -o build/ .

build-%:
	@$(call has_go,$*); cd $* && go build ./...

generate-%:
	@$(call has_go,$*); cd $* && go generate ./...
