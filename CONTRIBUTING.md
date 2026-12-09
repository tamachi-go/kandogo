# 開発に参加するには

kandogo に Issue や Pull Request を出すときの決まり<br>
詳しい手順は [docs/](docs/) にあり、ここには出す前に要るものをまとめる

## 受け付けるもの

不具合の報告や提案は Issue で、修正は Pull Request で受け付ける<br>
作者の手元の実機で確かめられない変更は、取り込めないことがある<br>
セキュリティの問題は Issue に書かず、[SECURITY.md](https://github.com/tamachi-go/.github/blob/main/SECURITY.md) の方法で知らせる

## 準備

ツールはすべて [mise](https://mise.jdx.dev/) で入れ、`make setup` でツールのインストールと Git フックの設定をする<br>
初回の `make setup` では、mise が `mise.toml` を信頼するか聞くので確かめて許可する（`mise trust`）

- `make setup` で lefthook の pre-commit フックが入る
  - コミットのたびに、Go とシェルスクリプトが変わっていれば `make fmt` と `make lint`、Markdown が変わっていれば `make doccheck`、毎回 `make spell` が走る
  - 詳しい条件は [docs/development.md](docs/development.md#lint-とフック)
- 必要なものと最短の手順は [README](README.md#最短の手順)、開発環境の詳細は [docs/development.md](docs/development.md#開発環境)

## 決まり

コーディング規約と文章の書き方は [docs/conventions.md](docs/conventions.md)<br>
要点は次のとおり

- Go は [Google Go Style Guide](https://google.github.io/styleguide/go/) に従い、パッケージは用途ごとに細かく分ける
- docs・README・コードのコメントでは `。` を使わず、1 行に 1 文で書く
  - 同じ段落の中で文ごとに改行するときは、行末に `<br>` を付ける
  - 括弧の中の補足に 2 文目を書かない
- lint は `nolint` で黙らせず、コードを直して通す
  - どうしても必要なときは理由を書く

## 出す前に流すもの

- `make test`・`make lint`・`make build-all`・`make spell`・`make doccheck` がすべて通るか確かめる
  - CI も同じものを流す
- ルート直下・`docs/`・`case/`・`.claude/` の Markdown だけを変えたときは、`make doccheck` と `make spell` を流す
  - PR の CI もこのときは `make test`・`make lint`・`make build-all` を飛ばす
- ターゲットの一覧は [docs/development.md](docs/development.md#make-のターゲット)、点検の項目は [docs/review-checklist.md](docs/review-checklist.md)

## ブランチ・コミット・PR

- 作業は小さく分けて、それぞれ PR にする
  - ブランチは `feat/...`・`fix/...`・`docs/...`・`chore/...` のように種類から始める
- コミットのメッセージと PR のタイトルは日本語の Conventional Commits（例: `fix: 「上がらない」判定を出力ほぼ全開のときだけにする`）
  - 種類は `feat` / `fix` / `docs` / `test` / `refactor` / `chore` / `ci`
- PR の本文は「## 概要」「## 補足」の日本語
- push したら CI が通るのを確かめる

## 実機に関わる変更

- 加熱を伴うテストは、人がその場にいるときだけ行う
  - 電源・配線・ボタン・ヒーターなどの物理的な操作は人が行う
  - 実機での確認と、TinyGo や drivers を上げたときの手順は [docs/development.md](docs/development.md#実機での確認)
- 安全の値（`internal/safety` の定数）を変えるときは、[docs/control.md](docs/control.md#安全) の「安全」・定数の doc コメント・`internal/safety/values_test.go` を合わせて直す
  - `values_test.go` は docs/control.md に書いた値を数字で固定している
- AI で作業するときは [CLAUDE.md](CLAUDE.md) を見る
