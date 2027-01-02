# 点検の項目

全体を点検するときに見る観点<br>
人が見るときも AI に頼むときも、この一覧を使う<br>
規約そのものは [conventions.md](conventions.md)

## 最初に実行するもの

- `make test`・`make lint`・`make build-all`・`make spell`・`make prose`・`make doccheck` がすべて通るか
- 点検の中で書いたコマンドは、実際に実行して動くことを確かめてから一覧や指摘に書く

## 安全

- ヒーターのゲート（D0）が ON のまま残る経路がないか: パニック・エラーの戻り・起動直後・プローブの抜け・時刻の巻き戻り・ウォッチドッグのリセット
- [control.md](control.md) の安全の説明と、`internal/safety` などの実際の動き（しきい値・判定の順序・限界）が一致しているか
- シリアル（`println`）の出力が詰まったとき（ポートを開いたまま、USB を抜く・PC のスリープなどでホストが受け取らなくなったとき）に、メインループが止まってゲートが残らないか、ウォッチドッグのリセットまでの間に何が起きるか<br>
  docs の説明は [logging.md のシリアルの出力が詰まるとき](logging.md#シリアルの出力が詰まるとき)
- 試験用プログラム（`cmd/heatercheck` など）に動かす時間の上限があり、本体に書き込んでもヒーターを回し続けないか
  - ウォッチドッグを動かしているか（動かさないものは、止まったときにゲートがどうなるか）
  - 上限が、ブロックする呼び出し（シリアルの出力・`time.Sleep` など）があっても守られるか

## コード

- 整数のあふれ（経過時間の足し込み・単位の換算）と境界（以上か超えるか、0 や最大）
- 並行性（goroutine・割り込みと共有する値）
- TinyGo 特有: ループ内のアロケーション、浮動小数の使い方、スタックの深さ

## テスト

- 網羅率（`mise exec -- sh -c 'go test -cover $(./scripts/packages.sh host)'`）と、テストのない分岐
- テストが途中で return・`t.Skip` して、確かめたつもりで通っていないか
- ミューテーション（比較や定数を手で変えてもテストが落ちるか）で弱い箇所を探す

## コメントとドキュメント

- 見ればわかることの言い直しがないか（[conventions.md](conventions.md#コメント)）
- 手元にしかないログやファイルへの参照がないか: `git grep -n -I -i -E --untracked -e 'logs/[^<[:space:]]' -e '[^[:space:]/(<>]+\.(log|csv|tsv|txt|json|jsonl|ndjson)(\.[a-z0-9]+)*([^0-9a-z(.]|\.([^0-9a-z]|$)|$)' -e '/tmp/' -e '/var/folders/' -e '/Volumes/' -e '/Users/' -e '/home/' -e '~/' -e '\$HOME' -- ':/' ':(top,exclude)docs/review-checklist.md'`<br>
  `:/` と `top` で、サブディレクトリで実行してもリポジトリ全体を見る（`--untracked` でまだ追跡していないファイルも見る）<br>
  作業用の一時ファイルは `/tmp/` や `/private/tmp/` の下にあるので、その名前で探す（`/scratchpad/` で探すと `internal/scratchpad` のパスにも当たる）<br>
  拡張子の後ろに `.識別子(` が続く呼び出しの形（`r.log.Printf(` など）は外すが、`.gz` などの重ねた拡張子と文末の `.` は拾う<br>
  識別子に `_` があると（`r.log.Print_x(` など）当たる（`heat.log_old` のような名前を拾うため、拾いすぎる側にしている）<br>
  名前の形ではなく使われ方で見て、実測の根拠として手元のログやファイルの名前・パスを挙げているものは、条件と数値に書き換える<br>
  拡張子も `/` もない名前で書いたものはこれでは拾えないので、根拠として書いた実測の箇所は目でも見る<br>
  許してよいのは次の当たりだけで、どれも使われ方が名前や書式の説明であるものに限る（手元の `logs/` の記録で確かめた、のように実測の根拠として挙げたものは許さない）
  - 書式の説明の例（[logging.md](logging.md) の `make log` の出力例、`scripts/log.sh` の名前の付け方、`logs/` というディレクトリ名）
  - `docs/data/` の公開データ
  - リポジトリにあるか、ツールが作る・読む設定のファイル名（`renovate.json`・`project-words.txt`・`.vscode/settings.json`、`tamachi-go/.github` にある Renovate の共通プリセットの `renovate-config.json` など）と、その名前を並べた正規表現（`ci.yml` の `changes`）やスキーマの URL
  - Go の識別子（`loop.Log` など）と、テストの入力に書いた架空のパス
- `。` と `<br>` の規約（[conventions.md](conventions.md#文章の書き方)）が、`tools/doccheck` の見ないところでも守られているか<br>
  conventions.md の例外の `tools/spell.sh` と `tools/prose.sh` は除く<br>
  Go 以外のコメント（シェルスクリプト・Makefile・YAML・TOML）、`.claude/skills`、`renovate.json` の `description` などは目で見る
- 相対リンクの先と、コードのコメントが指す docs の節（`docs/hardware.md のピン表` など）が実在するか
- 書いてある数値（温度・時間・周期・ピン）がコードの定数と一致しているか
- [parts.md](parts.md) と [hardware.md](hardware.md) の部品の値（抵抗・プローブの ROM コードなど）が今の基板と合っているか（人が確かめる）
- README と docs だけで、セットアップからビルド・書き込み・ログまで動かせるか
  - 本体ごとに違う設定（`cmd/kandogo/probes.go` のプローブの ROM コードなど）を合わせる手順が抜けていないか

## セキュリティ・サプライチェーン

- ワークフローの `permissions` が最小か、`actions/checkout` が `persist-credentials: false` か
- リポジトリの既定のワークフローの権限が read か: `gh api repos/<owner>/<repo>/actions/permissions/workflow --jq .default_workflow_permissions`
- `${{ }}` を `run:` に直接埋め込んでいないか（`env:` で渡す、`matrix` などの固定値は除く）
- `.github/workflows/actions.lock`・`mise.lock`・`go.sum` が更新に追いついているか<br>
  確かめ方は [dependency-updates.md](dependency-updates.md#ビルドの整合性) の表
- 秘密情報が混ざっていないか（履歴も）: `git log -p --all | grep -nE 'ghp_|github_pat_|BEGIN .*PRIVATE KEY|AKIA'` など<br>
  `token` のような広い語は `go/token` などに埋もれるので、形の決まったものに絞る
- 公開リポジトリの設定が次のとおりか<br>
  `gh api repos/<owner>/<repo>/private-vulnerability-reporting --jq .enabled`・`gh api repos/<owner>/<repo>/rules/branches/main`・`gh api repos/<owner>/<repo>/actions/permissions/fork-pr-contributor-approval --jq .approval_policy` で確かめる（どれも公開してからでないと返らない）
  - Private vulnerability reporting が有効
  - main のルールセットの必須チェックが `ci-ok`・`cspell`・`prose`
  - fork からの PR のワークフローの承認（`.approval_policy`）が `all_external_contributors`
- 外部の fork からの PR は、承認して CI を実行する前とマージの前に、足した・変えた・消したファイルをすべて読む<br>
  `pull_request` のワークフローは PR 側のファイルで実行されるので、中身が通らなくても `ci-ok`・`cspell`・`prose` を緑にできる<br>
  とくにツールの設定になるファイルは、場所を問わず CI の結果を変えられる
  - ツールの設定になるファイル: ドットファイル、`.github/` の下すべて、どの階層の `go.mod`・`go.work`、cspell・mise・lint の設定、`vendor/` など
  - 例: `Makefile`・`tools/`・`scripts/`、`mise.toml` 以外の mise の設定（`.mise.toml`・`.tool-versions` など）、`mise.lock` の URL と checksum（別のバイナリを入れられる）、サブディレクトリの cspell の設定、ファイルの中の `cspell:` の指示、入れ子の `go.mod`（そのパッケージが test と lint から外れる）
- 外部の PR を手元で動かす前は、承認の後も、`Makefile`・mise の設定・`lefthook.yml`・`.claude/`・`CLAUDE.md` の差分を GitHub で読む<br>
  `gh pr checkout` して make などを実行すると、これらが手元の権限で動くか AI に読まれる<br>
  承認の前は、手元で checkout して実行しない
- 既知の脆弱性がないか: CI の `.github/workflows/govulncheck.yml` が `make vulncheck` を PR・main への push・毎日・手動で実行しているので、ワークフローが止まっておらず、main の最新の結果が success か、手元では `make vulncheck`
  - 止まっていないか: `gh api repos/<owner>/<repo>/actions/workflows/govulncheck.yml --jq .state` が `active` か<br>
    公開リポジトリで 60 日活動がないと GitHub が schedule を無効にして `disabled_inactivity` になり、通知には頼れないので、Actions の画面の govulncheck のワークフローから有効に戻す
  - main の最新の結果: `gh run list --workflow govulncheck.yml --branch main --limit 5` の先頭が success か（cancelled も failure も通っていない扱いで、`timeout-minutes` の打ち切りはどちらかになる）<br>
    `--branch main` を付けないと PR の実行が混ざり、main の毎日の失敗が埋もれる<br>
    schedule は数時間遅れることがあるので、先頭がまだ前日の実行のことがある（イベントが schedule の行の日時で見る）<br>
    schedule の失敗の通知は cron を最後に変えた人にしか届かない
  - 必須チェックではないので、落ちていても PR はマージできてしまう
  - 見ているのは `scripts/packages.sh host` が出すパッケージと、`tools/doccheck`・`tools/ignorecheck` の `./...`（リポジトリ直下の `./...` は TinyGo のパッケージ（`machine` など）を読めずに止まる）<br>
    ホスト向けのパッケージは外部のモジュールを import していないので、直下で見ているのはホストの Go の標準ライブラリとこのリポジトリのコードだけ
  - 見ていないもの:
    - TinyGo 側（`cmd/` と、`machine` に依存するパッケージ）と、`go.mod` の `tinygo.org/x/drivers`・`tinygo.org/x/tinyfont`（と間接依存の `github.com/google/shlex`）<br>
      これらの更新は [dependency-updates.md](dependency-updates.md) の観点で別に見る
    - TinyGo 側（ファームウェア）からの標準ライブラリの呼び出し経路<br>
      TinyGo のビルドは標準ライブラリの大半をホストの Go（`mise.toml` のバージョン）からそのまま使い、一部だけを TinyGo のものに差し替えるので、ファームウェアも Go の標準ライブラリの勧告の影響を受ける<br>
      どこが差し替わっているかは、`tinygo info -json -target xiao-rp2040` の `goroot` の `src` の下で、リンク先が TinyGo かホストの Go かで見分け、ふつうのディレクトリのとき（`os`・`sync`・`crypto`・`internal` など）は中のファイルやサブディレクトリのリンク先で見分ける（TinyGo 0.45.0 では、`fmt`・`strconv` はホストの Go、`runtime`・`machine`・`os`・`sync` の本体は TinyGo）<br>
      Go の標準ライブラリの勧告は TinyGo 側の使い方を手で照らし、TinyGo が差し替えた部分は TinyGo のリリースノートで見る<br>
      TinyGo には GitHub の security advisories も `SECURITY.md` もなく、OSV にも記録がない（2026-12 時点）ので、見る場所はリリースノートしかなく、勧告の番号が載るとは限らない
  - govulncheck が照合した Go のバージョンが `mise.toml` の `go` と違う、`go.mod` の `go` 行がずれている・`toolchain` 行がある、のどれかでも落ちる<br>
    直すときは `mise.toml` と 3 つの `go.mod` のバージョンをそろえる（[development.md](development.md#lint-とフック)）
  - govulncheck は呼び出し経路にある脆弱性だけで落ち、import や require しているだけでは落ちないので、通っていても依存に勧告がないとは限らない

## CI・ツール

- lint の例外（`.golangci.yml` の除外・`nolint`・`# shellcheck disable=`）が広すぎないか、理由が書いてあるか
- `renovate.json`・共通設定 `tamachi-go/.github` の `renovate-config.json`・`.github/dependabot.yml` の分担と、コメントや [development.md](development.md#ツールとバージョンの上げ方) の説明が食い違っていないか
- Makefile のターゲット・lefthook のフック・CI のジョブに、足したファイルやツールの漏れがないか
  - lefthook の `glob` が、結果を変える設定ファイル（`.golangci.yml`・`.editorconfig`・`go.mod`・`Makefile`・`mise.toml`）も含んでいるか
- `tools/` に Go のモジュールを足したら、`make test`・`make lint` と同じく `make vulncheck` の対象（Makefile の `vulncheck` で `scripts/vulncheck.sh` に渡すディレクトリ）にも足したか
- `ci.yml` にジョブを足したら `ci-ok` の `needs` にも足したか（`ci.yml` で必須チェックにするのは `ci-ok` だけ）
- ワークフローにジョブを足したら `timeout-minutes` を付けたか（付けないと止まったときに既定の 360 分まで待つ）
- `ci.yml` の `changes` で関係ないとする変更に、make の結果を変えるファイルを入れていないか
  - `govulncheck.yml` の `paths-ignore` も同じ見方で見る<br>
    `changes` の `ignore` とのずれは `make lint` の `tools/ignorecheck` が見るので、人が見るのは、足したファイルを省いてよいか（[development.md](development.md#lint-とフック)）
- 辞書（`project-words.txt`）に使っていない単語がないか: `grep -v '^#' project-words.txt | while read -r w; do git grep -qi -e "$w" -- ':!project-words.txt' || echo "$w"; done`
