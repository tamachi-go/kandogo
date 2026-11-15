TARGET      ?= xiao-rp2040
APP         ?= blink
SPELL_FILES ?= "**"
# 他のボードをリセットしないよう、Raspberry Pi の USB VID (2E8A) のポートだけを選ぶ。
PORT        ?= $(shell $(RUN) tinygo ports | awk '$$2 ~ /^2E8A:/ { print $$1; exit }')

BUILD_DIR    := build
UF2          := $(BUILD_DIR)/$(APP).uf2
DRIVER_SRC   := tools/tinygo-packages-driver
DRIVER       := $(BUILD_DIR)/tools/tinygo-packages-driver
DRIVER_CACHE := $(BUILD_DIR)/cache/tinygo-packages-driver
# streetsidesoftware/cspell-action@v9.2.0 が使う版に合わせる。
CSPELL       := npx --yes cspell@10.4.0

# mise を有効化していないシェル（lefthook など）からでも固定バージョンのツールを使う。
RUN := mise exec --

# パッケージを「ホストで go test / lint できるもの」と「TinyGo 専用パッケージに依存するもの」に分ける。
TINYGO_ONLY_DEPS := ^(machine|device(/.*)?|runtime/(volatile|interrupt))$$
# golangci-lint はディレクトリで指定する必要があるので ./ 始まりの相対パスで出す。
LIST_PACKAGES = $(shell $(RUN) go list -e -f '{{.Dir}}{{range .Deps}} {{.}}{{end}}' ./... \
	| awk -v want=$(1) -v re='$(TINYGO_ONLY_DEPS)' -v root='$(CURDIR)' \
		'{ t = 0; for (i = 2; i <= NF; i++) if ($$i ~ re) t = 1; if (t == want) print "." substr($$1, length(root) + 1) }')
HOST_PACKAGES   = $(call LIST_PACKAGES,0)
TINYGO_PACKAGES = $(call LIST_PACKAGES,1)

.DEFAULT_GOAL := help

.PHONY: help
help: ## コマンド一覧を表示する
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN { FS = ":.*?## " } { printf "  %-10s %s\n", $$1, $$2 }'

.PHONY: setup
setup: ## ツールのインストールと Git フックの設定
	mise install
	$(RUN) lefthook install

.PHONY: build
build: ## UF2 をビルドする（APP=blink）
	$(RUN) tinygo build -target=$(TARGET) -o $(UF2) ./cmd/$(APP)

.PHONY: flash
flash: build ## ビルドして picotool で書き込む（APP=blink）
	@$(RUN) picotool info >/dev/null 2>&1 || $(MAKE) --no-print-directory bootsel
	$(RUN) picotool load -v -x $(UF2)

# TinyGo の USB シリアルは 1200 baud で開くと BOOTSEL で再起動する。
# picotool load -f は TinyGo にリセット用 USB インターフェースがないため使えない。
.PHONY: bootsel
bootsel:
	@port="$(PORT)"; \
	if [ -n "$$port" ]; then stty -F "$$port" 1200 2>/dev/null || stty -f "$$port" 1200; fi; \
	for i in $$(seq 20); do $(RUN) picotool info >/dev/null 2>&1 && exit 0; sleep 0.25; done; \
	echo "BOOTSEL モードのデバイスが見つかりません。B を押したまま R を押して離し、B を離してから再実行してください。" >&2; \
	exit 1

.PHONY: monitor
monitor: ## シリアルモニタを開く
	$(RUN) tinygo monitor -target=$(TARGET)

.PHONY: test
test: ## ホストで動くパッケージをテストする
	$(if $(HOST_PACKAGES),$(RUN) go test -race $(HOST_PACKAGES),@echo "no host packages to test")
	cd $(DRIVER_SRC) && $(RUN) go test ./...

.PHONY: lint
lint: $(DRIVER) ## golangci-lint（ホスト向けと TinyGo 向けを別々に）
	$(if $(HOST_PACKAGES),$(RUN) golangci-lint run $(HOST_PACKAGES),@echo "no host packages to lint")
	$(if $(TINYGO_PACKAGES),GOPACKAGESDRIVER=$(abspath $(DRIVER)) TINYGO_TARGET=$(TARGET) \
		TINYGO_PACKAGES_DRIVER_CACHE=$(abspath $(DRIVER_CACHE)) $(RUN) golangci-lint run $(TINYGO_PACKAGES),@echo "no TinyGo packages to lint")
	cd $(DRIVER_SRC) && $(RUN) golangci-lint run ./...

.PHONY: fmt
fmt: ## gofmt / goimports で整形する
	$(RUN) golangci-lint fmt ./...
	cd $(DRIVER_SRC) && $(RUN) golangci-lint fmt ./...

.PHONY: spell
spell: ## cspell でスペルチェックする（SPELL_FILES で対象を指定）
	$(RUN) $(CSPELL) --config ./cspell.config.yaml --no-progress --no-must-find-files --dot --gitignore --exclude ".git/**" $(SPELL_FILES)

.PHONY: clean
clean: ## ビルド成果物を消す
	rm -rf $(BUILD_DIR)

# Go を上げたら作り直す（export data の形式が Go の版に依存するため）。
$(DRIVER): mise.toml $(wildcard $(DRIVER_SRC)/*.go) $(DRIVER_SRC)/go.mod $(DRIVER_SRC)/go.sum
	cd $(DRIVER_SRC) && $(RUN) go build -o $(abspath $(DRIVER)) .
