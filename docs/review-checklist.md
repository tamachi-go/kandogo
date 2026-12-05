# 点検の項目

全体を点検するときに見る観点<br>
人が見るときも AI に頼むときも、この一覧を使う<br>
規約そのものは [conventions.md](conventions.md)

## 安全

- ヒーターのゲート（D0）が ON のまま残る経路がないか: パニック・エラーの戻り・起動直後・プローブの抜け・時刻の巻き戻り・ウォッチドッグのリセット
- [control.md](control.md) の安全の説明と、`internal/safety` などの実際の動き（しきい値・判定の順序・限界）が一致しているか
- 試験用プログラム（`cmd/heatercheck`）に動かす時間の上限があり、本体に書き込んでもヒーターを回し続けないか

## コード

- 整数のあふれ（経過時間の足し込み・単位の換算）と境界（以上か超えるか、0 や最大）
- 並行性（goroutine・割り込みと共有する値）
- TinyGo 特有: ループ内のアロケーション、浮動小数の使い方、スタックの深さ

## テスト

- 網羅率（`go test -cover ./internal/...`）と、テストのない分岐
- テストが途中で return・`t.Skip` して、確かめたつもりで通っていないか
- ミューテーション（比較や定数を手で変えてもテストが落ちるか）で弱い箇所を探す

## コメントとドキュメント

- 見ればわかることの言い直しがないか（[conventions.md](conventions.md#コメント)）
- 手元にしかないログやファイルへの参照がないか: `git grep -n -e "heat-test" -e "heat-logs" -e "/scratchpad/" -- ':!docs/review-checklist.md'`
- 書いてある数値（温度・時間・周期・ピン）がコードの定数と一致しているか
- README と docs だけで、セットアップからビルド・書き込み・ログまで動かせるか

## セキュリティ・サプライチェーン

- ワークフローの `permissions` が最小か、`actions/checkout` が `persist-credentials: false` か
- `${{ }}` を `run:` に直接埋め込んでいないか（`env:` で渡す）
- `.github/workflows/actions.lock`・`mise.lock`・`go.sum`・`tools/_cspell/package-lock.json` が更新に追いついているか
- 秘密情報が混ざっていないか（履歴も）: `git log -p | grep -iE "token|secret|password"` など
- 既知の脆弱性がないか: `govulncheck $(./scripts/packages.sh host)` と、`tools/doccheck`・`tools/tinygo-packages-driver` の中で `govulncheck ./...`（リポジトリ直下の `./...` は TinyGo のパッケージ（`machine` など）を読めずに止まる）
  - 入れずに版を固定して流すなら `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0`

## CI・ツール

- lint の例外（`.golangci.yml` の除外・`nolint`・`# shellcheck disable=`）が広すぎないか、理由が書いてあるか
- `renovate.json`・`.github/dependabot.yml` の分担と、コメントや [development.md](development.md#ツールと版の上げ方) の説明が食い違っていないか
- Makefile のターゲット・lefthook のフック・CI のジョブに、足したファイルやツールの漏れがないか
