# 開発に参加するには

kandogo に Issue や Pull Request を出すときの決まり<br>
詳しい手順は [docs/](docs/) にあり、ここには出す前に要るものをまとめる

## 受け付けるもの

不具合の報告や提案は Issue で、修正は Pull Request で受け付ける<br>
作者の手元の実機で確かめられない変更は、取り込めないことがある<br>
セキュリティの問題は Issue に書かず、[SECURITY.md](https://github.com/tamachi-go/.github/blob/main/SECURITY.md) の方法で知らせる

## 準備

- 必要なものは [README](README.md#必要なもの)、開発環境は [docs/development.md](docs/development.md#開発環境)
- `make setup` でツールを入れ、Git フックを設定する
  - コミットのたびに走るものは [docs/development.md](docs/development.md#lint-とフック)
- AI で作業するときは [CLAUDE.md](CLAUDE.md) を見る

## 決まり

コーディング規約と文章の書き方は [docs/conventions.md](docs/conventions.md)<br>
要点は次のとおり

- Go は [Google Go Style Guide](https://google.github.io/styleguide/go/) に従い、パッケージは用途ごとに細かく分ける
- docs・README・コードのコメントとも、`。` を使わず 1 行に 1 文で書く
  - Markdown の同じ段落の中で文ごとに改行するときは、行末に `<br>` を付ける（[文章の書き方](docs/conventions.md#文章の書き方)）
  - コードのコメントでは、括弧の中の補足に 2 文目を書かない（[コメント](docs/conventions.md#コメント)）
- lint は `nolint` で黙らせず、コードを直して通す
  - どうしても必要なときは理由を書く

## 出す前に実行するもの

- `make test`・`make lint`・`make build-all`・`make spell`・`make prose`・`make doccheck` がすべて通るか確かめる
  - CI も同じものを実行する
  - CI はほかに `make vulncheck`（govulncheck）も実行するが、必須のチェックではなく、手元で実行しなくてよい
  - JavaScript の混入と、lint・formatter の呼び忘れは、CI だけで検査する（[docs/development.md](docs/development.md#lint-とフック)）
- ルート直下・`docs/`・`case/`・`.claude/` の Markdown だけを変えたときは、`make doccheck`・`make spell`・`make prose` だけでよい
  - PR の CI もこのときは `make test`・`make lint`・`make build-all` を飛ばし、`make vulncheck` のワークフローも起動しない
- `mise.toml` を変えたら `mise lock` で `mise.lock` も直す（[docs/development.md](docs/development.md#ツールとバージョンの上げ方)）
  - CI は `mise lock --check` で古い lock を落とす
- ターゲットの一覧は [docs/development.md](docs/development.md#make-のターゲット)、点検の項目は [docs/review-checklist.md](docs/review-checklist.md)

## ブランチ・コミット・PR

- 作業は小さく分けて、それぞれ PR にする
  - PR を出すために作るブランチは種類から始める（例: `fix/heating_timeout`）
    - 種類は下のコミットの種類と同じで、`case/` の STL を変える PR は種類を `case` にする
      - docs を一緒に直すときは `case` のままで、コード（ファームウェアや CI など）も一緒に変えるときは下のコミットの種類にする
    - 種類の後ろは小文字の英字と数字の単語を `_` でつなぐ snake_case で書く
    - 英字と数字以外の記号（`.`・`-`・`/` など）は `_` にし、大文字は小文字にする（例: `chore/tinygo_0_40`・`feat/read_ds18b20`）
    - 依存を更新するボット（Renovate・Dependabot）が作るブランチは対象外
- コミットのメッセージと PR のタイトルは日本語の Conventional Commits（例: `fix: 「上がらない」判定を出力ほぼ全開のときだけにする`）
  - 種類は `feat` / `fix` / `docs` / `test` / `refactor` / `chore` / `ci`
- PR の本文は「## 概要」「## 補足」の日本語
- push したら CI が通るのを確かめる
  - fork からの PR の CI は、メンテナーが承認するまで走らない（初めての人に限らず、外部の人の PR はすべて、push のたびに）
    - 承認を待つ間は、[出す前に実行するもの](#出す前に実行するもの) を手元で実行した結果で確かめる
    - 数日たっても CI が走らないときは、PR にコメントして知らせる

## 実機に関わる変更

- 動かすときの注意は [README](README.md#注意)、実機での確認と TinyGo や drivers を上げたときの手順は [docs/development.md](docs/development.md#実機での確認)
- 制御と安全の定数を変えるときは、値を `git grep` で探して docs とコードのコメントの同じ値を直し、図（`docs/images`）の中の文字と、その値を前提にしたほかの定数の理由・docs の確認の手順の基準も見直す
  - 単位の前の空白の有無が混ざっているので、両方で探す（例: `git grep -nE '3 ?秒'`）
  - 定数の値をそのまま書かずに前提にしたもの（docs/development.md の確認の手順で、ウォッチドッグの時間を前提にした「10 秒以内」など）は、検索では見つからない
  - 書いてある数値がコードの定数と一致しているかは、[docs/review-checklist.md](docs/review-checklist.md#コメントとドキュメント) でも見る
- 値を数字で固定したテストも合わせて直す
  - `internal/safety/values_test.go` は docs/control.md の「安全」、`internal/preset/preset_test.go` は「燗のプリセット」に書いた値を固定している
  - `internal/bath/values_test.go` と `internal/thermometer/values_test.go` は、定数の doc コメントに書いた理由と結びついた値を固定している
  - 固定したテストのない定数（`internal/board` の `WatchdogTimeout` など）は、テストでは食い違いに気づけない
