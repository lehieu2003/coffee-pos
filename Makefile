# Chạy cho một phần: make test MODULES=server
MODULES ?= api server desktop frontend deploy
VERSION ?= dev

unknown := $(filter-out frontend deploy $(patsubst %/go.mod,%,$(wildcard */go.mod)),$(MODULES))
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
OAPI_CODEGEN := go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
OASDIFF := github.com/oasdiff/oasdiff@v1.46.0
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.12.0@sha256:58f379f5dc85dd049c9795f66706745f7cf9c8638f5149f4a5b87c0d42de4149
# Giao diện React của app desktop.
PNPM := pnpm --dir desktop/frontend
VERSION_VAR := github.com/lehieu2003/coffee-pos/server/internal/platform/version.Version

# Lệnh go báo lỗi với module chưa có file Go nào.
has_go = test -f $(1)/go.mod || { echo "$(1): không có module này" >&2; exit 1; }; \
	find $(1) -name '*.go' | grep -q . || { echo "$(1): chưa có file Go, bỏ qua"; exit 0; }

# Mã băm của mọi file không bị .gitignore bỏ qua.
snapshot = git ls-files -co --exclude-standard -z | xargs -0 shasum 2>/dev/null

.PHONY: check lint test build generate generate-check test-scripts api-breaking migrations-check test-window e2e install-frontend local-up local-down

check:
	@$(MAKE) --no-print-directory generate-check
	@$(MAKE) --no-print-directory test-scripts lint test build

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

# Test các script của CI.
test-scripts:
	@.github/scripts/changed-parts_test.sh
	@.github/scripts/migrations-unchanged_test.sh
	@.github/scripts/staging_test.sh
	@.github/scripts/security_test.sh

lint-%:
	@$(call has_go,$*); cd $* && $(GOLANGCI_LINT) run --build-tags window

# Chạy cả test của các luật import.
lint-server:
	@$(call has_go,server); cd server && $(GOLANGCI_LINT) run --build-tags window
	@.github/scripts/layers_test.sh $(GOLANGCI_LINT)

lint-deploy:
	docker run --rm -v "$(CURDIR):/mnt:ro" $(SHELLCHECK_IMAGE) -x -S warning $(wildcard deploy/bin/*.sh deploy/test/*.sh)

# Chạy lại nhanh khi không có gì đổi. Không gói nào được chạy script lúc cài, xem pnpm-workspace.yaml.
install-frontend:
	$(PNPM) install --frozen-lockfile

lint-frontend: install-frontend
	$(PNPM) exec tsc --noEmit
	$(PNPM) lint

test-frontend: install-frontend
	$(PNPM) test

build-frontend: install-frontend
	$(PNPM) build

test-desktop:
	cd desktop && go test ./...
	cd desktop && go tool mygo vet .

# Mở cửa sổ thật trên máy này. CI chạy trên macOS và Windows.
test-window: build-frontend
	cd desktop && go test -tags window -count=1 -timeout 5m ./internal/window

# Cần Docker. Dùng server thật thay cho server giả: make test-deploy TEST_SERVER=real
test-deploy: export TEST_SERVER := $(TEST_SERVER)
test-deploy:
	deploy/test/deploy_test.sh

test-%:
	@$(call has_go,$*); cd $* && CGO_ENABLED=1 go test -race ./...

# Giao diện trong Chromium và WebKit với server thật trong Docker. Trình duyệt nằm trong node_modules.
# Lưu ảnh chụp: make e2e E2E_SCREENSHOTS=/thư/mục. Chạy một phần, 10 lần: make e2e ARGS="foundation --repeat-each 10"
e2e: export E2E_SCREENSHOTS := $(E2E_SCREENSHOTS)
e2e: export PLAYWRIGHT_BROWSERS_PATH := 0
e2e: build-frontend
	$(PNPM) exec playwright install $(if $(CI),--with-deps) chromium webkit
	$(PNPM) e2e $(ARGS)

build-server:
	cd server && go build -trimpath -ldflags "-X $(VERSION_VAR)=$(VERSION)" -o bin/ ./cmd/coffee-server

# Biên dịch chéo: GOOS=windows GOARCH=arm64 make build MODULES=desktop
build-desktop: build-frontend
	cd desktop && GOOS= GOARCH= go tool mygo build -skip-build-command -skip-dmg -skip-installer \
		-platform $(or $(GOOS),$(shell go env GOOS))/$(or $(GOARCH),$(shell go env GOARCH))

# Kiểm tra image build được cho cả hai kiến trúc, không lưu image lại.
# Có lệnh rỗng để make không dùng mẫu build-%.
build-deploy: build-deploy-amd64 build-deploy-arm64
	@:

build-deploy-amd64 build-deploy-arm64:
	docker buildx build --platform linux/$(@:build-deploy-%=%) --output type=cacheonly -f server/Dockerfile .

build-%:
	@$(call has_go,$*); cd $* && go build ./...

generate-deploy: ;

# Go client dùng chung.
generate-api:
	cd api && $(OAPI_CODEGEN) --config oapi-client.yaml openapi.yaml && go generate ./...

generate-server:
	cd server && $(OAPI_CODEGEN) --config oapi-server.yaml ../api/openapi.yaml && go generate ./...

# Hàm và sự kiện mà Go đưa cho trang.
generate-desktop:
	cd desktop && go tool mygo generate

generate-frontend: install-frontend
	$(PNPM) generate

generate-%:
	@$(call has_go,$*); cd $* && go generate ./...

# Chạy cả hệ thống trên máy, tại http://127.0.0.1:8080. local-down giữ lại dữ liệu.
LOCAL_COMPOSE = SERVER_IMAGE=coffee-pos-server:local SITE_ADDRESS=:80 POSTGRES_PASSWORD=local VERSION=$(VERSION) \
	docker compose -p coffee-pos-local -f deploy/compose.yaml -f deploy/compose.local.yaml

local-up:
	$(LOCAL_COMPOSE) up -d --build --wait

local-down:
	$(LOCAL_COMPOSE) down

# Báo lỗi khi hợp đồng API có thay đổi phá vỡ so với một commit:
#   make api-breaking BASE=origin/main
# ALLOW_BREAKING=true vẫn in thay đổi nhưng cho qua.
# Thêm giá trị enum vào phản hồi, như mã lỗi mới, chỉ là cảnh báo: app phải chịu được giá trị lạ.
api-breaking: export BASE := $(BASE)
api-breaking: export ALLOW_BREAKING := $(ALLOW_BREAKING)
api-breaking:
	@set -eu; \
	git rev-parse --quiet --verify "$$BASE^{commit}" >/dev/null || { echo "BASE không phải commit: '$$BASE'" >&2; exit 2; }; \
	if [ -z "$$(git ls-tree "$$BASE" -- api/openapi.yaml)" ]; then \
		echo "$$BASE chưa có api/openapi.yaml, bỏ qua."; exit 0; \
	fi; \
	tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	git show "$$BASE:api/openapi.yaml" >"$$tmp/base.yaml"; \
	echo "response-property-enum-value-added warn" >"$$tmp/levels.txt"; \
	GOBIN="$$tmp" go install $(OASDIFF); \
	status=0; \
	"$$tmp/oasdiff" breaking --fail-on ERR --severity-levels "$$tmp/levels.txt" \
		--allow-external-refs=false "$$tmp/base.yaml" api/openapi.yaml || status=$$?; \
	if [ "$$status" = 1 ] && [ "$$ALLOW_BREAKING" = true ]; then \
		echo "Có thay đổi phá vỡ, được cho qua."; exit 0; \
	fi; \
	exit "$$status"

# Kiểm tra migration so với một commit: không sửa file đã merge, nâng cấp được và quay lại bản cũ được.
#   make migrations-check BASE=origin/main
migrations-check: export BASE := $(BASE)
migrations-check:
	@.github/scripts/migrations-unchanged.sh "$$BASE"
	@.github/scripts/migrations-compatible.sh "$$BASE"
