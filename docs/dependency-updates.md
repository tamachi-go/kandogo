# 依存の更新の確かめ方

Renovate と Dependabot が出す依存の更新の PR を、マージする前に確かめる観点<br>
人が手で見るときも、Claude Code のスキル `review-deps` に頼むときも、この文書を使う<br>
patch の更新は、ファームウェアに入る依存と書き込みに使う picotool を除き、Renovate が自動でマージする<br>
`SPELL_SHA`・`PROSE_SHA` の更新も、Renovate が自動でマージする<br>
人が見るのは、それ以外の更新と、自動でマージされずに残ったもの（[自動でマージする更新](#自動でマージする更新)）<br>
どの更新をどちらが出すかの分担と、ツールのバージョンの上げ方は [development.md](development.md#ツールとバージョンの上げ方)

## 依存の地図

| 依存                                                                      | PR を出すもの                     | 変わるファイル                                                       | ファームウェアに入るか     |
| ------------------------------------------------------------------------- | --------------------------------- | -------------------------------------------------------------------- | -------------------------- |
| GitHub Actions（`uses:`）                                                 | Dependabot                        | `.github/workflows/*.yml`・`.github/workflows/actions.lock`          | 入らない                   |
| mise 本体（mise-action の `with: version`）                               | Renovate（patch は自動でマージ）  | `.github/workflows/*.yml`                                            | 入らない                   |
| Go 本体                                                                   | Renovate（minor・major は承認制） | `mise.toml`・`mise.lock`・3 つの `go.mod`（本体と `tools/` の下）    | 入る（標準ライブラリ）     |
| TinyGo                                                                    | Renovate                          | `mise.toml`・`mise.lock`                                             | 入る                       |
| 本体の `go.mod` の依存（`tinygo.org/x/drivers`・`tinygo.org/x/tinyfont`） | Renovate                          | `go.mod`・`go.sum`                                                   | 入る                       |
| tinygo-packages-driver（`Makefile` の `DRIVER_PKG`）                      | Renovate（patch は自動でマージ）  | `Makefile`                                                           | 入らない                   |
| golangci-lint・lefthook・shellcheck・shfmt・actionlint・node              | Renovate（patch は自動でマージ）  | `mise.toml`・`mise.lock`                                             | 入らない                   |
| picotool                                                                  | Renovate                          | `mise.toml`・`mise.lock`                                             | 入らない（書き込みに使う） |
| cspell（`mise.toml` の `SPELL_SHA`）                                      | Renovate（自動でマージ）          | `mise.toml`                                                          | 入らない                   |
| textlint（`mise.toml` の `PROSE_SHA`）                                    | Renovate（自動でマージ）          | `mise.toml`                                                          | 入らない                   |
| govulncheck（`Makefile` の `GOVULNCHECK`）                                | 出さない（手で上げる）            | `Makefile`                                                           | 入らない                   |

Renovate は、`go.sum` を揃えるときに間接依存も一緒に上げることがある（PR の本文の「Artifact update notice」）<br>
上がったものは、間接依存も含めてすべて確かめる

Renovate は `go.mod` のバージョンを書き換えたあと、その `go.mod` のディレクトリで `go get -t <goGetDirs>` と `go mod tidy` を実行して `go.sum` を揃える<br>
既定の `./...` を渡すと、本体では `machine` に依存するパッケージで必ず落ちる<br>
そのため、`renovate.json` の `goGetDirs` で `machine` に依存しないパッケージ（`./internal/crc8/...`）だけを渡し、`go.sum` は `go mod tidy` に揃えさせている<br>
`go mod tidy` は `cmd/` の import まで含めて `go.sum` を揃えるので、渡すパッケージは `drivers`・`tinyfont` を import していなくてよい<br>
パッケージを足したり import を変えたりしても、`goGetDirs` の見直しは要らない<br>
見直すのは、渡しているパッケージが `machine` に依存するようになったとき<br>
そのときは、`mise exec -- ./scripts/packages.sh tinygo` に `./internal/crc8` で始まるものが出る（`/...` でサブパッケージも渡すため）<br>
渡しているパッケージが消えたときは、`go get` が警告を出すだけで `go mod tidy` は実行される<br>
その場合も、`goGetDirs` は残っているパッケージに替える<br>
major の更新では、Renovate が `go mod tidy` を実行しないので `go.sum` が必ず欠ける<br>
揃え方は [Go の major で go.sum を揃える](#go-の-major-で-gosum-を揃える)

## SPELL_SHA

`mise.toml` の `[tasks.spell]` の `SPELL_SHA` は、cspell と調べ方（`tamachi-go/.github` の `tools/_cspell`）を取ってくるコミット<br>
Renovate は `SPELL_SHA` を `tamachi-go/.github` の main に合わせて上げる（共通設定 `tamachi-go/.github` の `renovate-config.json`）<br>
待ち期間を置かず、曜日を選ばずに PR を出し、チェックがすべて通れば自動でマージする<br>
cspell のバージョンの待ち期間は `tamachi-go/.github` の Renovate の設定で守られ、このリポジトリでは人が見る対象ではない<br>
cspell の patch は、`tamachi-go/.github` でも 7 日待ってから人を通らずに自動でマージされる<br>
そのあと、`SPELL_SHA` の自動マージを経て手元と CI で動く<br>
また、lock に新しすぎるバージョンがあると、Renovate が npm に渡す `--before` が原因で `ETARGET` になることがある<br>
そのとき Renovate は `--before` を外して入れ直すので、間接依存の 7 日待ちが効かない（Renovate の `lib/modules/manager/npm/post-update/npm.ts`）<br>
patch が人を通らずに入ることと、間接依存の 7 日待ちが効かない場合があることは、どちらも受け入れている（`tamachi-go/.github` の `docs/cspell.md`）

- `ci.yml` の make のジョブは、`mise.toml` の `SPELL_SHA` と `PROSE_SHA` の行だけの変更では飛ばす（`changes` の判定）
- `govulncheck.yml` は、`paths-ignore` ではファイルの中を見分けられないので、この変更でも実行される<br>
  Renovate は GitHub の auto-merge を使わず（`platformAutomerge: false`）、ブランチのチェックがすべて通るまでマージしない<br>
  そのため、必須チェックでない govulncheck の失敗でも自動のマージが止まる<br>
  main の govulncheck は、新しい勧告など、PR 側でも同じく落ちる原因で落ちていることがある（[Go の修正版を待つ間](development.md#lint-とフック) など）<br>
  そうして落ちている間に CI が実行された `SPELL_SHA` の PR は、自動ではマージされない<br>
  一時的な障害で main だけが落ちたときは、PR 側では通るので止まらない<br>
  main に直しが入れば、Renovate が rebase して CI が実行し直され、自動でマージされることがある<br>
  止まったときは PR を手で見て、原因を直すか手でマージする
- 辞書の変更で指摘が増えると、cSpell のチェックで落ちて自動ではマージされない<br>
  PR のブランチで直すか、`project-words.txt` に足す
- cSpell のチェックが落ちても、Renovate は実行し直さないので、PR は開いたまま止まる<br>
  実行し直すかは、ログの `spell:` で始まる行などで落ちた理由を見て決める
  - 次の失敗は一時的なものなので、Actions から手で Re-run する
    - 「main と比べられませんでした」（`gh api` の compare の失敗）
    - 「取れませんでした」（`git fetch` などの失敗）
    - `npm ci` などの取得の失敗
  - 「比べられませんでした」か「取れませんでした」が Re-run しても出るなら、一時的な失敗ではないこともある<br>
    `tamachi-go/.github` にないコミットや、`tools/_cspell/run.sh` のないコミットが考えられるので、下と同じく PR の `SPELL_SHA` を見る
  - 「main にないコミットです (compare: diverged)」などは一時的な失敗ではないので、Re-run しない<br>
    PR の `SPELL_SHA` が `tamachi-go/.github` の main のコミットかを見る
  - `timeout-minutes` で打ち切られたときは、[development.md](development.md#lint-とフック) と同じくログで止まった所を見る<br>
    Re-run するのは、取得の待ちで止まったときだけ<br>
    新しいバージョンの cspell が止まるようになったときに Re-run がたまたま通ると、Renovate が自動でマージしてしまう

## PROSE_SHA

`mise.toml` の `[tasks.prose]` の `PROSE_SHA` は、textlint・ルール・辞書（`tamachi-go/.github` の `tools/_textlint`）を取ってくるコミット<br>
Renovate が `SPELL_SHA` と同じ PR で上げる<br>
待ち期間・自動のマージ・落ちたときの見方は [SPELL_SHA](#spell_sha) と同じで、違うのは次の点

- 辞書の変更で既存の文への指摘が増えても、PR で変えた行しか検査しないので落ちない
- Prose のチェックが落ちたときは、ログの `prose:` で始まる行を見て、SPELL_SHA の節の説明を次のように読み替える
  - 「取れませんでした」にあたるのは「取得できませんでした」
  - `tools/_cspell/run.sh` のないコミットにあたるのは、`tools/_textlint/run.sh` か `tools/_cspell/clean.sh` のないコミット
  - 「キャッシュを作れません」は `tools/spell.sh` にはないメッセージで、キャッシュの置き場所に書き込めないときに出る

## 自動でマージする更新

Renovate の patch の更新は、待ち期間のあとで PR が出て、ブランチのチェックがすべて通れば自動でマージされる<br>
`SPELL_SHA`・`PROSE_SHA` の更新は、待ち期間を置かずに PR が出て、同じ条件で自動でマージされる<br>
マージするのは Renovate（共通設定 `tamachi-go/.github` の `renovate-config.json`）<br>
人が見るのは、次のどれかに当たる PR だけ

- ファームウェアに入る依存と、書き込みに使う依存（上の地図で「入る」「書き込みに使う」のもの）<br>
  本体の `go.mod` の依存すべて・Go 本体・TinyGo・picotool が当たる<br>
  patch でも自動でマージしないよう `renovate.json` で設定している<br>
  ファームウェアに入る依存は、CI がビルドしか見ないので、実機の確認が要る<br>
  picotool は、CI では入れるだけで動かさず、`make flash` で実機に書き込むのに使う<br>
  そのため、picotool も実機に書き込めるかの確認が要る<br>
  picotool は build 番号だけの更新も patch になる
- minor・major（グループの PR は、入っている更新が 1 つでも patch でなければ PR ごと人が見る）
- 脆弱性の修正<br>
  待たずに出るので、勧告を人が見る（[待ち期間](#待ち期間サプライチェーン攻撃への備え)）<br>
  今のバージョンが勧告の影響する範囲にある間は `vulnerabilityAlerts` の規則が当たり続けるので、7 日たっても自動のマージには切り替わらない
- Dependabot の PR（GitHub Actions の更新）: 自動でマージしないので、すべて人が見る
- チェックが落ちたか、終わらずに、開いたまま残った PR<br>
  Renovate は GitHub の auto-merge を使わず（`platformAutomerge: false`）、必須チェックでない govulncheck も含めてすべて通るまでマージしない<br>
  そのため、[SPELL_SHA](#spell_sha) と同じく、main の govulncheck が落ちている間は止まる
- PR の本文の `**Automerge**:` が `Disabled because a matching PR was automerged previously.` の PR（前に同じバージョンの PR がマージされたもの）
- `**Automerge**:` が `Enabled.` なのに、チェックがすべて通ってから 6 時間ほど過ぎても開いている PR<br>
  人が push したなどの理由で、Renovate が自動でマージしない<br>
  Renovate はおよそ 4 時間ごとに動く

自動でマージされた更新も、あとから見直すときはこの文書の観点で見る<br>
自動でマージされたツールは、人が見ないまま手元に入る<br>
lefthook は CI では動かず、pull したあとの最初のコミットのときに手元で動く<br>
lefthook の待ち期間は GitHub のリリースの `publishedAt` で数え、配布する側はこれを過去の日時にできない<br>
そのため、lefthook で受け入れているのは、乗っ取りが 7 日見つからない場合だけ<br>
patch で既存の動きが変わったとき（下の shfmt の名前の付け替えなど）は、マージのあとに CI や手元で気づいて直す

## 既存が壊れないか・動作が変わらないか

- 何が何から何に上がったか: PR のタイトル・本文・差分から、依存ごとに元と先のバージョンと更新の種類（major・minor・patch）を書き出す
- リリースノートと CHANGELOG: 元のバージョンの次から先のバージョンまで、飛ばしたバージョンも含めて読み、破壊的変更・非推奨・既定値の変更を拾う<br>
  `tamachi-go/.github`（`tools/repo-check`）にはどちらもないので、代わりにタグの間のコミットのメッセージを読む<br>
  `gh api 'repos/tamachi-go/.github/compare/<元のタグ>...<先のタグ>' --jq '.commits[].commit.message'`
- このリポジトリで使っているところに当たるか（下の表）
- 依存の追加: `go.mod`・`go.sum` の差分に新しく入ったモジュールやパッケージがないか<br>
  あれば、出どころ（リポジトリ・オーナー）と、なぜ入ったか（上げた依存が新しく必要とした、など）を見る
- ライセンスの変更: 上がった依存のライセンスが変わっていないか<br>
  tinyfont と `proggy` のフォントは README の「使用しているフォント」の節にもライセンスを書いているので、変わったらそこも直す
- CI の結果: `gh pr checks <番号>` がすべて通っているか<br>
  落ちていたら、更新のせいか、ほかの原因（main の変更など）かをログで見分ける
- 実機の確認: ファームウェアに入る依存（上の地図）は、CI がビルドしか見ないので、実機に書き込んで動きを確かめる<br>
  `make flash` で、`blink`・変わった API を使う確認用プログラム・`kandogo` を書き込む<br>
  picotool を上げた PR では、`make flash` で実機に書き込めることを確認する<br>
  AI が書き込めるのはコミット済みのプログラムだけ<br>
  書き込みや加熱の扱いは [development.md](development.md#実機での確認) に従う<br>
  ファームウェアに入らない依存は、picotool を除き、実機の確認が要らない

| 依存              | 見るところ                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| golangci-lint     | `.golangci.yml` のキーと linter の名前の変更・廃止<br>増えた linter の指摘（`default: all` なのでそのまま `make lint` に出る）<br>指摘が出たら、コードを直すか、合わない linter を `.golangci.yml` で理由つきで `disable` する<br>revive の指摘が増えたときは、ビルドした Go も見る（[ビルドの整合性](#ビルドの整合性)）                                                                                                                                                                                                                                                                               |
| TinyGo            | `machine` の API（`Pin`・`PWM`・`I2C`・`Serial`）と `machine/watchdog`、`xiao-rp2040` のターゲット、対応する Go のバージョン<br>実機での確認の手順は [development.md](development.md#tinygo-と-drivers-を上げたとき)                                                                                                                                                                                                                                                                                                                                                                                   |
| drivers・tinyfont | 使っているパッケージ（`drivers/onewire`・`drivers/ssd1306`・`tinyfont`・`tinyfont/proggy`）の API と動き<br>実機での確認の手順は [development.md](development.md#tinygo-と-drivers-を上げたとき)                                                                                                                                                                                                                                                                                                                                                                                                       |
| Go                | 言語と標準ライブラリの変更、`go.mod` の `go` ディレクティブ<br>minor では、新しい minor でビルドされた golangci-lint を先に入れる（[ビルドの整合性](#ビルドの整合性)）                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| mise・mise-action | `mise.toml` の `github:` のバックエンドの `asset_pattern`<br>レジストリでのバックエンドの変更（`mise registry <ツール>`）で変わる、`mise.lock` の URL や検証の方式<br>`mise.lock` の形式<br>mise-action の入力                                                                                                                                                                                                                                                                                                                                                                                         |
| Actions           | 入力の既定値（`actions/checkout` の `persist-credentials` など）と、必要な `permissions`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| shfmt             | 読む EditorConfig のプロパティの増減と名前の付け替え、走査するときの `ignore` の判定、`.editorconfig` の `language_dialect` の値<br>`.editorconfig` で決めていないプロパティを、shfmt はユーザーの設定ディレクトリの `shfmt/editorconfig` から埋める<br>このフォールバックで結果が変わるかは PR の CI の `make lint` で確かめられるが、増えたプロパティと付け替わった名前は `main.go` を見ないと気づけない<br>名前の付け替えは minor（3.15.0）で起きた<br>patch は自動でマージされるので、patch で起きたらあとで気づいて直す<br>見る所と確かめ方は [development.md](development.md#shfmt-を上げたとき) |
| node              | cspell が求める node のバージョン（[SPELL_SHA](#spell_sha) の PR の `make spell` で落ちる）<br>textlint の検査（`make prose`）も同じ node で動く<br>`repo-check.yml` の検査（`tools/repo-check`）も同じ node で動き、22.18 以降が要る                                                                                                                                                                                                                                                                                                                                                                  |

## 待ち期間（サプライチェーン攻撃への備え）

公開されたばかりのバージョンには、乗っ取りで混ぜられたものがあっても、まだ見つかっていないことがある<br>
そのため、決めた期間を待ってから入れる

| 更新                                                                     | 待ち期間 | 決めているところ                                                                     |
| ------------------------------------------------------------------------ | -------- | ------------------------------------------------------------------------------------ |
| Renovate の更新（下の 6 つ以外）                                         | 7 日     | 共通設定 `tamachi-go/.github` の `renovate-config.json` の `minimumReleaseAge`       |
| Renovate の node                                                         | 10 日    | 共通設定（下の node の項）                                                           |
| Renovate の Go モジュールの major                                        | 14 日    | `renovate.json`                                                                      |
| Renovate の Go 本体（`go` のグループ）                                   | 待たない | `renovate.json`（下の Go 本体の項）                                                  |
| Renovate の脆弱性の修正                                                  | 待たない | 共通設定の `vulnerabilityAlerts`（`security` ラベルが付く）                          |
| Renovate の `SPELL_SHA`・`PROSE_SHA`                                     | 待たない | 共通設定（[SPELL_SHA](#spell_sha)）                                                  |
| Renovate の golangci-lint（新しい Go の minor でビルドされたバージョン） | 待たない | 決めているところはなく、Dependency Dashboard から出させる（下の golangci-lint の項） |
| Dependabot の Actions                                                    | 7 日     | `.github/dependabot.yml` の `cooldown`（脆弱性の修正も待つので、急ぐなら手で上げる） |
| govulncheck（手で上げる）                                                | 7 日     | 決めているところはなく、上げる人が守る                                               |

- 確かめ方: 先のバージョンの公開日と、PR の先頭のコミットの日時または今日との差が、待ち期間以上か<br>
  先頭のコミットの日時は `gh pr view <番号> --json commits --jq '.commits[-1].committedDate'` で見る<br>
  PR の作成日では見ない（Renovate が同じブランチを後から新しいバージョンに上げ直すことがある）<br>
  Renovate の PR は `renovate/stability-days` のチェックも見る<br>
  下の golangci-lint の例外で、待ち期間の中に出させた PR では pending のままになる
- 公開日の調べ方は下の表
- node は 10 日待つ<br>
  Renovate は公開日に `https://nodejs.org/dist/index.json` の `date` を使う<br>
  `date` は配布ディレクトリの一番古いファイルの日付で、LTS のバージョンでは実際の配布より最大 2 日ほど早い<br>
  2026 年のセキュリティリリースのうち LTS の 18 件では、差は 0.13〜2.04 日だった<br>
  2023 年以降の LTS では、`date` から配布物の `Last-Modified` まで最大約 2 日、GitHub のリリースの `publishedAt` まで最大約 2.9 日だった<br>
  LTS でないバージョンでは差がもっと大きいことがある（v20.6.0 で約 10 日）ので、10 日は LTS のバージョンを前提にしている<br>
  Renovate は、今のバージョンが LTS なら LTS のバージョンにしか上げない<br>
  `node-version` データソースが LTS でないバージョンを不安定なバージョンとし、`ignoreUnstable` が既定で `true` のため<br>
  前提の外になるのは、手で `mise.toml` の node を LTS でないバージョンにしたときだけ
- Go 本体は待ち期間を置かずに入れてよい<br>
  公式（go.dev）が出していて、配布物が公式のものと同じかを `mise.lock` のチェックサムで確かめられるため<br>
  チェックサムでわかるのは、配布元から改ざんされていないことだけ<br>
  公式の配布そのものに混ぜられたものは見つけられず、待ち期間の代わりにはならないが、Go 本体はそれを受け入れる<br>
  また、`go.mod` と `mise.toml` ではリリース日時の取得元が違うので、待ち期間を置くと片方だけ先に上がることがある<br>
  CI と実機の確認は今までどおり行う<br>
  `mise.lock` の `[[tools.go]]` の `platforms.*` は `linux-x64`・`macos-arm64` で、配布のファイル名では `linux-amd64`・`darwin-arm64` になる<br>
  そのすべてについて、次の 2 つを確かめる
  - `url` が `https://dl.google.com/go/` で始まる
  - `checksum` の `sha256:` の後ろが、`curl -fsS <url>.sha256`（16 進数だけを返す）の出力と一致する<br>
    `-f` がないと、ファイルがないときも HTML のエラーページを返して成功する
- 脆弱性の修正で待たずに出た更新は、勧告（GHSA・CVE・Go の `GO-` の番号）を開いて確かめる
  - 影響するバージョンの範囲と修正されたバージョンが、この PR のバージョンと合うかを見る
  - このリポジトリがその箇所を使っているかを見る<br>
    Go なら `make vulncheck` で見る<br>
    `make vulncheck` は、TinyGo 側（`cmd/` と `machine` に依存するパッケージ、drivers・tinyfont）と、そこからの標準ライブラリの呼び出しを見ない<br>
    ホスト側でも、呼び出し経路にない箇所は見ない<br>
    `make vulncheck` が見ない箇所は、勧告と import・呼び出しを手で照らす（[review-checklist.md](review-checklist.md#セキュリティサプライチェーン)）
  - 影響があれば、配布元（リリースのタグ・リポジトリのオーナー）が正規であることを確かめて、待たずに入れる
  - 影響がなければ、ふつうの更新と同じく待ち期間を待ってよい
- 上の表で待つはずの更新（下の golangci-lint の例外を除く）に `security` ラベルがなく、待ち期間より早く出ていたら、設定の誤りや手での再実行を疑ってマージしない<br>
  この確認は人が見る PR にしか働かない<br>
  patch は人を通らずに自動でマージされるので、設定の誤りで待ち期間より早く出ても止まらない
- 新しい Go の minor でビルドされた golangci-lint は、Go の minor を入れるのに要るので、待ち期間を待たずに入れてよい<br>
  PR の出し方は [ビルドの整合性](#ビルドの整合性) の Go の minor
  - この例外に当たるかは、リリースノートの `goX.Y support` で見る<br>
    下の配布元の確認のあとで、ビルドした Go も次のコマンドで見る<br>
    `mise -C <リポジトリ> install golangci-lint && go version "$(mise -C <リポジトリ> which golangci-lint)"`
  - 配布元の確認は省かず、次のすべてを確かめる
    - GitHub のリリースが `golangci/golangci-lint` のもの
    - `mise.lock` の `[[tools.golangci-lint]]` のすべての `platforms.*` の `url` が、そのリリースの配布物を指す
    - 同じくすべての `platforms.*` の `checksum` の `sha256:` の後ろが、リリースの `golangci-lint-<バージョン>-checksums.txt` の値と一致する<br>
      `checksums.txt` は `gh release download v<バージョン> -R golangci/golangci-lint -p '*-checksums.txt' -O -` で見る
  - `checksums.txt` は同じリリースの中身なので、わかるのは `mise.lock` とリリースが食い違わないことだけ<br>
    待ち期間の代わりにはならないが、Go 本体と同じくそれを受け入れる
- TinyGo と picotool は、手元に入れる前に、次の配布元の確認をする<br>
  `<owner>/<repo>` は、TinyGo なら `tinygo-org/tinygo`、picotool なら `raspberrypi/pico-sdk-tools`<br>
  `<バージョン>` は、PR で上げる先のバージョン<br>
  確認が済むまで、PR のブランチには切り替えない（`mise exec` を使う make やフックで、新しいバージョンが入るため）
  - 次のコマンドで、リリースの配布物のうち、`digest` が PR の `mise.lock` の `checksum` と一致するものを出す<br>
    `git fetch origin pull/<番号>/head && gh api repos/<owner>/<repo>/releases/tags/v<バージョン> --jq '.published_at as $p | .assets[] | [.browser_download_url, .digest, .uploader.login, $p, .updated_at] | @tsv' | grep -F "$(git show FETCH_HEAD:mise.lock | sed -n 's/^checksum = "\(.*\)"$/\1/p')"`<br>
    出力で次のすべてを確かめる
    - 行の数が、`mise.lock` にあるそのツールの `platforms.*` の数（`linux-x64`・`macos-arm64` の 2 つ）と同じ
    - 1 列目の URL が、`gh pr diff <番号>` に出る `mise.lock` の新しい `url` と同じ
    - 3 列目のアップロードした人が `github-actions[bot]`（上流のリポジトリの Actions のトークン）
    - 4 列目の公開日と、5 列目の配布物の更新日時のうちいちばん新しいものの、どちらからも待ち期間以上たっている（UTC）<br>
      更新日時も見るのは、どちらのリリースも immutable ではなく、公開したあとでも配布物を差し替えられるため<br>
      待たずに入れる脆弱性の修正では、この 2 つの日時は問わない
  - `gh api repos/<owner>/<repo>/compare/v<バージョン>...HEAD --jq .status` が `ahead` か `identical` を返す<br>
    タグのコミットが、上流の既定のブランチの履歴にあることがわかる
  - `git` か `gh` がエラーなら、原因を直して実行し直す<br>
    エラーがないのに 1 つでも外れたら、マージせず、手元にも入れずに止める
  - わかるのは、`mise.lock` が公式のリポジトリのリリースと食い違わないことと、配布物が Actions のトークンで置かれたことだけ<br>
    どのワークフローが置いたかはわからず、書き込み権限のある人がワークフローで差し替えても見分けられない<br>
    TinyGo 0.45.0 と picotool 2.3.1-0 のリリースには、attestation も、署名やチェックサムのファイルもない<br>
    そのため、配布物がどのソースからビルドされたかは確かめられない<br>
    picotool のソースは別のリポジトリ（`raspberrypi/picotool`）にあるので、タグの確認はソースについて何も示さない
- 人が見る PR では、待ち期間と配布元の確認が済む前は、手元で新しいバージョンのツールを入れたり動かしたりせず、CI の結果で見る<br>
  Go 本体は上の `mise.lock` の確認が、上の golangci-lint は配布元の確認が済めばよい<br>
  自動でマージされた patch は、この確認を通らずに pull で手元に入る（[自動でマージする更新](#自動でマージする更新)）

| 依存                                                     | 公開日の調べ方                                                                                                                                                                                                                                                                                                                                                |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GitHub のリリース（Actions・TinyGo・golangci-lint など） | `gh release view <タグ> -R <owner>/<repo> --json publishedAt`<br>`tamachi-go/.github` にはリリースがないので、次の行の方法で調べる                                                                                                                                                                                                                            |
| `tamachi-go/.github`（`uses:` の `tools/repo-check`）    | `gh api repos/tamachi-go/.github/commits/<タグ> --jq .commit.committer.date`<br>返るのは、タグを付けた日時ではなく、タグの指すコミットの日時<br>タグはマージのあとすぐに付けるので、公開日の目安にする                                                                                                                                                        |
| node                                                     | `gh release view v<バージョン> -R nodejs/node --json publishedAt` か、`curl -fsSI https://nodejs.org/dist/v<バージョン>/node-v<バージョン>.tar.gz` の `Last-Modified`<br>Renovate が使う `https://nodejs.org/dist/index.json` の `date` は配布ディレクトリの一番古いファイルの日付で、実際の配布より早いことがあるので使わない                                |
| Go モジュール                                            | `go list -m -json <モジュール>@<バージョン>` の `Time`                                                                                                                                                                                                                                                                                                        |
| govulncheck                                              | `go list -m -json golang.org/x/vuln@<バージョン>` の `Time`                                                                                                                                                                                                                                                                                                   |
| Go 本体                                                  | [リリースの履歴](https://go.dev/doc/devel/release) の `(released <日付>)` か、`curl -fsSI https://dl.google.com/go/go<バージョン>.linux-amd64.tar.gz` の `Last-Modified`<br>待ち期間はないので、脆弱性の修正の勧告と日付を照らすときに使う<br>`golang.org/toolchain` の `Time` は公開より早いことがあるので使わない（1.27.x では公開と同じ日から 8 日前まで） |

## ビルドの整合性

- lock が更新に追いついているか（下の表）
- バージョンを合わせる組:
  - TinyGo と Go: TinyGo のリリースノートにある対応する Go のバージョンに、`mise.toml` と `go.mod` の Go が入っているか<br>
    Go モジュールの更新が `go.mod` の `go` ディレクティブや `toolchain` 行を上げるときも、TinyGo の対応する範囲を超えないか見る<br>
    Go の minor・major は、次の 2 つを確かめてから Dependency Dashboard で承認する
    - TinyGo が対応している
    - 新しい minor でビルドされた golangci-lint を先にマージした（下の golangci-lint をビルドした Go の項）
  - drivers・tinyfont と TinyGo: リリースノートにある必要な TinyGo のバージョンを、`mise.toml` の TinyGo が満たしているか
  - tinygo-packages-driver と golangci-lint: それぞれの `go.mod` にある `golang.org/x/tools` のバージョンを比べる<br>
    ドライバーのほうが新しいと、型情報の形式を読めずに `make lint` が落ちることがある<br>
    golangci-lint の `go.mod` にあるバージョンは次のコマンドで見る<br>
    `gh api 'repos/golangci/golangci-lint/contents/go.mod?ref=v<バージョン>' --jq .content | base64 -d | grep -E '^\s*golang.org/x/tools '`<br>
    落ちたら、golangci-lint が同じバージョンに上がるまでドライバーの PR をマージしない
  - golangci-lint をビルドした Go と `mise.toml` の Go: revive は golangci-lint の型の情報を使わない<br>
    `mise.toml` の Go が出すエクスポートデータを、golangci-lint をビルドした Go の `go/importer` で読み直し、読めなくてもエラーを出さない<br>
    ビルドした Go が古く、`mise.toml` の Go との間でエクスポートデータの形式が変わっていると、型を使う規則の一部が黙って何も出さない<br>
    何も出さなくなるのは、`time-naming`・`unexported-return`・`context-keys-type` と、`var-declaration` の型が要る検出（`var x int = 5` など）<br>
    `errorf` と、`var-declaration` のゼロ値の `= 0` の検出は出るので、指摘が出ていても効いているとは限らない<br>
    エクスポートデータの形式は 1.27.2 で変わった<br>
    例えば 1.27.0 でビルドした golangci-lint 2.15.0 は、1.27.5 のエクスポートデータを読めなかった<br>
    `var-declaration`・`unexported-return` には、代わりになるほかの linter がない<br>
    ビルドした Go は、次のコマンドで見る（golangci-lint は動かさない）<br>
    `mise -C <リポジトリ> install golangci-lint && go version "$(mise -C <リポジトリ> which golangci-lint)"`<br>
    `mise.toml` の Go より古ければ、[revive の型を使う規則が効くかを確かめる](#revive-の型を使う規則が効くかを確かめる)<br>
    `go version` はビルドの情報を読むだけなので、`go` は PATH のどのバージョンでもよい<br>
    名前を付けない `mise install` と `mise exec` は、その `mise.toml` のツールのうち入っていないものをすべて入れる<br>
    `mise exec` は、入れたあとに、指定したコマンドを実行する<br>
    golangci-lint を指定すると、新しいバージョンがそのまま動く<br>
    新しいバージョンの golangci-lint は、入れるのも[待ち期間](#待ち期間サプライチェーン攻撃への備え)と配布元の確認が済んでからにする<br>
    golangci-lint の PR で増えた指摘は CI に出るので、待ってから見れば足りる<br>
    例外は、下の Go の minor の golangci-lint
    - Go の patch を上げる PR: golangci-lint を待たずに入れる<br>
      golangci-lint は Go の patch ごとには作り直されないので、型を使う規則が黙って効かない間があり得る（CI は落ちない）<br>
      例えば 2.13.2〜2.15.0 は、どれも 1.27.0 でビルドされた<br>
      1.27.2 以降でビルドされた最初のバージョンは 2.16.0 で、1.27.2 の約 2 か月後に出た<br>
      気になるときは、main と PR のブランチの両方で[確かめる手順](#revive-の型を使う規則が効くかを確かめる)を実行する<br>
      PR のブランチで新しく効かなくなったら、そのことを PR のコメントに書く<br>
      PR の本文は Renovate が処理し直すたびに置き換えるので、本文には書かない<br>
      PR のブランチで実行すると新しい Go が入るので、[待ち期間](#待ち期間サプライチェーン攻撃への備え)の Go 本体の `mise.lock` の確認のあとにする<br>
      golangci-lint が追いついたら、出た指摘を直す
    - Go の minor を上げる PR: `go.mod` が、golangci-lint をビルドした Go より新しい minor を指定していると、golangci-lint が落ちる<br>
      終了コードは 3 で、次のエラーを出す<br>
      `can't load config: the Go language version (go1.27) used to build golangci-lint is lower than the targeted Go version (1.28.0)`<br>
      `make lint` が落ちるので、新しい minor でビルドされた golangci-lint がリリースされたら、その golangci-lint の PR を先にマージする<br>
      そのあとで、Go の minor を Dependency Dashboard で承認して、Go の PR を通す<br>
      その golangci-lint は、直近では Go の公開の当日から 2 日後までに出ている（1.25 は 2 日後、1.26・1.27 は同じ日）<br>
      その golangci-lint は、配布元の確認をすれば待ち期間を待たずに入れてよい（[待ち期間](#待ち期間サプライチェーン攻撃への備え)）<br>
      Dependency Dashboard でその更新は、待ち期間の中なら曜日に関係なく Pending Status Checks に並ぶ<br>
      待ち期間が過ぎていて、曜日（共通設定の `schedule`、月曜）の外なら、Awaiting Schedule に並ぶ<br>
      どちらでもチェックを入れると、Renovate が次に動いたときに、待ち期間と曜日を待たずに PR が出る<br>
      その golangci-lint は、v2.13.0 のように minor のバージョンで出る<br>
      Renovate が自動でマージするのは patch だけなので、PR は手でマージする（[自動でマージする更新](#自動でマージする更新)）<br>
      待ち期間の中で出させた PR の `renovate/stability-days` は pending のまま残る<br>
      手で先に Go の minor を承認して、Go の PR が先に出ていたときは、main に追いつかせてから通す<br>
      追いつかせるのは Renovate の rebase で、rebase されなければ PR の本文の rebase のチェックボックスを入れる
    - golangci-lint を上げる PR: patch は自動でマージされるので、古い Go でビルドされたバージョンが来ても人が気づかないことがある<br>
      その場合も、次に Go を上げる PR で見れば気づく
  - mise-action の `version` と手元の mise: [development.md](development.md#ツールとバージョンの上げ方) の `mise lock` の条件を満たすか<br>
    mise 本体の patch は自動でマージされるので、人が気づかないことがある<br>
    手元の mise が古くても、`mise lock` が落ちて気づくとは限らない（patch の差では落ちないことがある）<br>
    lock の形式が変わるのはまれなので、害は小さい
- `make build-all` が通り、ファームウェアのサイズが大きく変わっていないか: main と PR のブランチでそれぞれ `make build-all` して `build/*.uf2` の大きさを比べる<br>
  大きく変わったら、理由をリリースノートで探す

| lock                             | 確かめ方                                                                                                                      |
| -------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `go.sum`                         | `go mod tidy -diff` が空で、`go mod verify` が通る                                                                            |
| `mise.lock`                      | `mise lock --check`（CI でも実行する）<br>`mise.toml` を変えた PR に `mise.lock` の変更がなければ、`mise lock` を実行して足す |
| `.github/workflows/actions.lock` | `gh actions-lock --no-fix`<br>コミットがタグを指しているか（`gh api repos/<owner>/<repo>/commits/<タグ> --jq .sha`）          |

### Go の major で go.sum を揃える

major の更新では、Renovate が `go mod tidy` を実行せず、`go get` は新しいバージョンの `/go.mod` の行しか足さない<br>
そのため `go.sum` が必ず欠け、`go mod tidy -diff` と CI の `make build-all` で落ちる（`go mod verify` は通る）<br>
PR のブランチで手元で直してコミットする<br>
`go mod tidy` と `git diff HEAD -- go.mod` は、Renovate が require を上げた `go.mod` のディレクトリで実行する<br>
`go mod tidy` はサブディレクトリからでもモジュールの `go.mod` を書き換えるが、`git diff` はいまのディレクトリから見たパスを探す<br>
そのため、ディレクトリがずれると差分が空に見える

- パスが変わらない major（v0→v1 と `+incompatible` のバージョンへの更新、gopkg.in を除く）: `go mod tidy` を実行して `go.sum` を揃える
- パスが変わる major（`/vN`、gopkg.in は `.vN`）: Renovate は `go.mod` の require だけを新しいパスに書き換え、import は元のパスのまま残す<br>
  そのまま `go mod tidy` を実行すると、元のパスの require が、待ち期間を通っていない最新のバージョンで足される<br>
  そのため、先に import のパスを、`_test.go`・build タグつきのファイル・ほかのディレクトリも含めて書き換える<br>
  次のコマンドが何も出さないのを確かめてから、`go mod tidy` を実行する<br>
  `git grep --untracked -nE '"<元のパス>["/]' -- ':/*.go' | grep -vF '"<新しいパス>'`<br>
  `:/` はリポジトリ全体を、`--untracked` は `git add` していないファイルも探すために付ける<br>
  `/vN` で v0・v1 から上げるときは、新しいパスが元のパスで始まるので、`grep -vF` で外す<br>
  依存がまだ元のパスを import していることもある（tinyfont が drivers を import するなど）<br>
  そのときは、`go mod tidy` が元のパスの古いバージョンを `// indirect` で足して、その依存が使うバージョンを黙って下げることがある<br>
  これは import の書き換えでは直せないので、マージせずに依存が新しいパスに移るのを待つ
- どちらの major でも、`go mod tidy` の出力と、そのあとの `git diff HEAD -- go.mod` を見る<br>
  `git diff go.mod` は、ステージ済みの変更を出さないので使わない<br>
  次のどれかがあれば、コミットせずに止める
  - Renovate が上げた require が消えたか、別のバージョンに変わった
  - パスが変わる major で、元のパスの require が足された（`// indirect` も含む）
  - もとからある require のバージョンが上がった
  - `go` ディレクティブが変わった
  - `go mod tidy` が `finding module for package` を出した<br>
    import されているのに require がないパッケージを探し、最新のバージョンを `// indirect` で足すときに出る<br>
    パスが変わる major なら、元のパスが残っている印
- `finding module for package` が出ていなければ、新しく依存の木に入ったモジュールの `// indirect` があっても止めなくてよい<br>
  依存が求める最小のバージョンで足されるため

### revive の型を使う規則が効くかを確かめる

空のディレクトリに次の 2 つのファイルを置く<br>
doc コメントを書かないのは、型を使わない `package-comments` を必ず出させるため<br>
`go` 行は確かめる Go のバージョン以下にする（`go` 行のほうが新しいと、下の `GOTOOLCHAIN=local` で `go vet` が落ちる）

`go.mod`:

```text
module probe

go 1.27.0
```

`probe.go`:

```go
package probe

import "time"

var timeoutSecs = 5 * time.Second
```

確かめるバージョンのリポジトリ（main か PR のブランチ）を `-C` に渡す<br>
mise の設定がない所で実行すると、PATH の別の go・golangci-lint が使われる<br>
置いたディレクトリは絶対パスで渡す（相対パスは `-C` のリポジトリから解決される）<br>
最初に出る `go version` と `golangci-lint version` が、確かめたいバージョン（PR なら PR の差分のバージョン）と合っているかを見る<br>
`GOTOOLCHAIN=local` は、`go` 行が新しいときに黙って別の Go に切り替わらないようにするため<br>
キャッシュは毎回新しい空のディレクトリにする<br>
`GOLANGCI_LINT_CACHE` の鍵に `go.mod` の中身は入るが Go のバージョンは入らないので、使い回すと前の結果が出る（CI にはこのキャッシュはない）<br>
`GOLANGCI_LINT_CACHE` の値が空だと黙って既定のキャッシュを使うので、`mktemp` と `&&` でつなぐ

```sh
mise -C <リポジトリ> exec -- sh -c 'cd "$1" && export GOTOOLCHAIN=local && go version && golangci-lint version && go vet ./... && c="$(mktemp -d)" && GOLANGCI_LINT_CACHE="$c" golangci-lint run --no-config --default=none -E revive ./...' sh <置いたディレクトリの絶対パス>
```

終了コードは指摘があると 1 になるので見ない

- `package-comments` と `time-naming` が出る: 効いている
- `package-comments` だけが出る: 効いていない
- `package-comments` が出ない（`go vet` が落ちたときも）: 手順の誤り<br>
  stderr に `parallel golangci-lint is running` が出ていたら（終了コードは 3）、ほかの golangci-lint（`make lint`・lefthook・エディタ）が終わってから実行し直す

## 結論の出し方

次の 3 つのどれかにして、観点ごとの根拠を添える<br>
確かめられなかった観点は、確かめられなかったと書く

- **そのままマージしてよい**: 3 つの観点すべてで問題がなく、実機の確認も要らない
- **確かめてからマージ**: 実機の確認、足りない lock の追加、リリースノートの気になる変更の確認など、マージの前にすることを具体的に書く
- **待つ・閉じる**: 理由と、いつ・何が揃えば進めるかを書く<br>
  理由の例は、待ち期間に届いていない、組の相手（golangci-lint・TinyGo）がまだ追いついていない、更新が要らなくなった（別の PR で依存が消えた）など

PR にコメントで残すときは、結論・依存ごとの元と先のバージョン・3 つの観点の結果と根拠（リリースノートや公開日のリンク）・マージの前にすることの順に書く
