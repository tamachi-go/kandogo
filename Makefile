# 環境変数は拾わず、コマンドラインで指定したときだけ上書きする（同じ名前の環境変数が別の用途で入っていることがあるため）
TARGET      := xiao-rp2040
APP         := blink
SPELL_FILES :=
PROSE_ARGS  :=

# 新しいプログラムを足しても build-all から漏れないよう探す（macOS の make 3.81 は cmd/*/ でファイルにも一致するので main.go で絞る）
APPS := $(patsubst cmd/%/main.go,%,$(wildcard cmd/*/main.go))

BUILD_DIR    := build
UF2          := $(BUILD_DIR)/$(APP).uf2
# 版は Renovate が renovate.json の customManagers で読んで上げる
DRIVER_PKG   := github.com/tamachi-go/tinygo-packages-driver@v0.1.0
# 版を上げたら作り直されるよう、パスに版を含める
DRIVER       := $(BUILD_DIR)/tools/$(notdir $(DRIVER_PKG))/tinygo-packages-driver
DRIVER_CACHE := $(BUILD_DIR)/cache/tinygo-packages-driver
DOCCHECK_SRC := tools/doccheck
DOCCHECK     := $(BUILD_DIR)/tools/doccheck
IGNORE_SRC   := tools/ignorecheck
IGNORECHECK  := $(BUILD_DIR)/tools/ignorecheck
# shfmt の書き方は .editorconfig で決める（-ln・-p・-s・-i・-ci・-mn などのパーサー・プリンターのオプションを 1 つでも渡すと、書き方のプロパティを読まなくなるので渡さない）
SH_FILES     := $(wildcard scripts/*.sh)

# mise を有効化していないシェル（lefthook など）からでも固定バージョンのツールを使う
RUN := mise exec --

# $(call ON_PACKAGES,<host|tinygo>,<コマンド>): 該当パッケージ（scripts/packages.sh）をコマンドに渡す
ON_PACKAGES = dirs=$$($(RUN) ./scripts/packages.sh $(1)) || exit 1; \
	if [ -z "$$dirs" ]; then echo "skip: no $(1) packages"; else set -x; $(2) $$dirs; fi

.DEFAULT_GOAL := help

.PHONY: help
help: ## コマンド一覧を表示する
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN { FS = ":.*?## " } { printf "  %-14s %s\n", $$1, $$2 }'

.PHONY: setup
setup: ## ツールのインストールと Git フックの設定
	mise install
	$(RUN) lefthook install

.PHONY: build
build: ## UF2 をビルドする（APP=blink）
	$(RUN) tinygo build -target=$(TARGET) -o $(UF2) ./cmd/$(APP)

# 1つ失敗しても残りをビルドし、失敗したものをまとめて出す
.PHONY: build-all
build-all: ## cmd/ 以下のすべての UF2 をビルドする
	@failed=; for app in $(APPS); do \
		$(MAKE) --no-print-directory build APP=$$app || failed="$$failed $$app"; \
	done; \
	if [ -n "$$failed" ]; then echo "build failed:$$failed" >&2; exit 1; fi

# 書き込み先の決め方は scripts/flash.sh を参照（PORT=<ポート> で指定可）
# PORT はコマンドラインで指定したときだけ BOARD_PORT として渡す（環境変数の PORT は Web の開発環境などで別のポート番号が入っていることがあるため）
# 環境やコマンドラインの BOARD_PORT は消す（複数台のときの中止をすり抜けて別のボードに書き込み得るため）
.PHONY: flash
flash: build ## ビルドして picotool で書き込む（APP=blink, PORT=<ポート>）
	unset BOARD_PORT; $(if $(filter command line,$(origin PORT)),BOARD_PORT='$(PORT)') $(RUN) ./scripts/flash.sh $(UF2)

.PHONY: monitor
monitor: ## シリアルモニタを開く
	$(RUN) tinygo monitor -target=$(TARGET)

# ポートの決め方と行の形式は scripts/log.sh を参照（PORT=<ポート> で指定可）
# NAME と PORT はコマンドラインで指定したときだけ渡し、環境やコマンドラインの LOG_NAME・BOARD_PORT は消す（環境変数の NAME は WSL などでホスト名が入っていることがあるため）
.PHONY: log
log: ## シリアルの出力を PC の時刻つきで logs/ に記録する（NAME=<接尾辞>, PORT=<ポート>）
	unset BOARD_PORT LOG_NAME; $(if $(filter command line,$(origin PORT)),BOARD_PORT='$(PORT)') $(if $(filter command line,$(origin NAME)),LOG_NAME='$(NAME)') $(RUN) ./scripts/log.sh

# テストの順番やキャッシュに頼って通っていないかを見るため、毎回並びを変えてキャッシュを使わずに流す
# 落ちたときは出力の -test.shuffle の値を make test GO_TEST_FLAGS='-shuffle=<値> -count=1' のように渡すと同じ順番で再現できる
# 環境変数から取らないのは、空の GO_TEST_FLAGS= が export されているとシャッフルとキャッシュ無効が黙って外れるため
GO_TEST_FLAGS := -shuffle=on -count=1

.PHONY: test
test: ## ホストで動くパッケージをテストする（並びは毎回変える、GO_TEST_FLAGS で上書き可）
	@$(call ON_PACKAGES,host,$(RUN) go test -race $(GO_TEST_FLAGS))
	cd $(DOCCHECK_SRC) && $(RUN) go test $(GO_TEST_FLAGS) ./...
	cd $(IGNORE_SRC) && $(RUN) go test $(GO_TEST_FLAGS) ./...

# golangci-lint の godot・godoclint・revive が求める行末の「.」や名前からの書き出しはコメントの規約と逆なので、どちらも tools/doccheck で見る
.PHONY: lint
lint: $(DRIVER) $(DOCCHECK) $(IGNORECHECK) ## golangci-lint（ホスト向けと TinyGo 向けを別々に）・doccheck（コメントと文章の規約）・ignorecheck（CI を省くファイルの一覧のずれ）・shellcheck・shfmt（shfmt-fallback も）・actionlint
	@$(call ON_PACKAGES,host,$(RUN) golangci-lint run)
	@$(call ON_PACKAGES,tinygo,GOPACKAGESDRIVER='$(CURDIR)/$(DRIVER)' TINYGO_TARGET=$(TARGET) \
		TINYGO_PACKAGES_DRIVER_CACHE='$(CURDIR)/$(DRIVER_CACHE)' $(RUN) golangci-lint run)
	cd $(DOCCHECK_SRC) && $(RUN) golangci-lint run ./...
	cd $(IGNORE_SRC) && $(RUN) golangci-lint run ./...
	./$(DOCCHECK) .
	./$(IGNORECHECK) .
	$(RUN) shellcheck $(SH_FILES)
	$(RUN) shfmt -d $(SH_FILES)
	$(RUN) actionlint
	$(RUN) ./scripts/shfmt-fallback.sh

# ci.yml の make lint は *.md だけの変更では飛ばすので、docs の文章は cspell.yml と lefthook でこれを流す
.PHONY: doccheck
doccheck: $(DOCCHECK) ## doccheck だけを流す（コメントと docs・README の文章の規約）
	./$(DOCCHECK) .

# 勧告のデータベースを取りに行くのでネットワークが要り、新しい勧告が出ただけで結果が変わるので、lint や lefthook には入れず CI の govulncheck.yml で流す
# 見る範囲・Go の版の確かめ方・落ち方は scripts/vulncheck.sh を参照（TinyGo 側は見ていない）
# tools/ に Go のモジュールを足したら、test・lint と同じくここにも足す
# 版は Renovate も Dependabot も上げないので手で上げる（docs/development.md のツールとバージョンの上げ方）
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.10.0

.PHONY: vulncheck
vulncheck: ## govulncheck で既知の脆弱性を探す（mise.toml・go.mod と違う Go の版で照合したら落とす、ネットワークが要る）
	$(RUN) ./scripts/vulncheck.sh $(GOVULNCHECK) $(DOCCHECK_SRC) $(IGNORE_SRC)

.PHONY: fmt
fmt: ## gofmt / goimports / shfmt で整形する
	$(RUN) golangci-lint fmt ./...
	cd $(DOCCHECK_SRC) && $(RUN) golangci-lint fmt ./...
	cd $(IGNORE_SRC) && $(RUN) golangci-lint fmt ./...
	$(RUN) shfmt -w $(SH_FILES)

.PHONY: shfmt-fallback
shfmt-fallback: ## ユーザーの shfmt/editorconfig で shfmt の結果が変わらないかだけを確かめる（lint にも入っている）
	$(RUN) ./scripts/shfmt-fallback.sh

# 中身は mise.toml の spell のタスク（SPELL_SHA を Renovate が上げられるよう mise.toml の 1 か所に置き、make からもそれを使う）
# mise run がタスクの env と mise.toml のツールを入れて流すので、$(RUN) を挟まない
# SPELL_FILES はリポジトリ直下からのパスで、シェルの glob は展開されてから渡る（** はまたがない）
# strip で改行を空白にするのは、git ls-files の出力をそのまま渡すと、2 行目からが別のコマンドとして流れるため
.PHONY: spell
spell: ## cspell でスペルチェックする（SPELL_FILES で対象のファイルを指定、指定しなければ追跡しているファイル全体）
	mise run spell -- $(strip $(SPELL_FILES))

# 中身は mise.toml の prose のタスクで、$(RUN) を挟まない理由は spell と同じ
.PHONY: prose
prose: ## textlint で Markdown の日本語を検査する（main から変更した行、PROSE_ARGS=--staged でステージした行、--all で全体）
	mise run prose -- $(strip $(PROSE_ARGS))

# 作る中身と既にあるときの扱いは scripts/vscode.sh を参照
.PHONY: vscode
vscode: ## VS Code の Go 拡張向けの .vscode/settings.json を作る（既にあれば中身を出すだけ、FORCE=1 で上書き）
	@$(RUN) ./scripts/vscode.sh $(TARGET) $(if $(filter command line,$(origin FORCE)),--force)

.PHONY: clean
clean: ## ビルド成果物を消す
	rm -rf $(BUILD_DIR)

# Go を上げたら作り直す（export data の形式が Go の版に依存するため）
# フックから流れると GIT_DIR などが入っていて、go が module の取得で呼ぶ git init --bare がこのリポジトリの設定を書き換えるので外す
$(DRIVER): mise.toml
	$(RUN) env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE GOBIN='$(CURDIR)/$(@D)' go install $(DRIVER_PKG)

$(DOCCHECK): mise.toml $(wildcard $(DOCCHECK_SRC)/*.go) $(DOCCHECK_SRC)/go.mod
	cd $(DOCCHECK_SRC) && $(RUN) go build -o '$(CURDIR)/$(DOCCHECK)' .

$(IGNORECHECK): mise.toml $(wildcard $(IGNORE_SRC)/*.go) $(IGNORE_SRC)/go.mod
	cd $(IGNORE_SRC) && $(RUN) go build -o '$(CURDIR)/$(IGNORECHECK)' .
