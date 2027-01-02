# 開発の進め方

コーディング規約は [conventions.md](conventions.md)、点検の項目は [review-checklist.md](review-checklist.md)

## 開発環境

ツールのバージョンは [mise](https://mise.jdx.dev/) で固定している（`mise.toml`）<br>
Docker は使わない（macOS の Docker からは USB に書き込めないため）

```sh
brew install mise   # 未導入の場合
make setup          # go / tinygo / golangci-lint / lefthook / node / shellcheck / shfmt / actionlint / picotool を入れ、Git フックを設定
make help           # コマンド一覧
```

## VS Code

そのままでは gopls が `machine` などの TinyGo のパッケージを見つけられずにエラーを出し、`build/` の下に TinyGo が作った `.go` ファイルにもエラーを出す<br>
`make vscode` で、手元の TinyGo と Go に合わせた `.vscode/settings.json`（gitignore 済み）を作る

- 既にあれば上書きせず中身を出すので、見比べて手で合わせる（`make vscode FORCE=1` で上書き）
- `GOROOT` と Go のパスはバージョンで変わるので、TinyGo か Go を上げたら（`mise.toml` のバージョンを変えたら）実行し直す
- 作る設定と、それぞれが要る理由
  - `go.toolsEnvVars` の `GOROOT`: `machine` などは TinyGo のキャッシュの GOROOT（`<TinyGo のキャッシュ>/goroot-<ハッシュ>`）にしかない
  - `go.toolsEnvVars` の `GOOS`・`GOARCH`・`GOFLAGS`: TinyGo がこのボードでビルドするときと同じファイルを選ばせる（値は `tinygo info -json -target <TARGET>` から取る）
  - `go.toolsEnvVars` の `GOARM`: gopls の既定（7）ではなく TinyGo の値に合わせる
  - `go.alternateTools` の `go`: mise の shim は mise の Go の `GOROOT` を入れ直して起動し、上の `GOROOT` が効かなくなるので、Go の本体（`mise which go`）を渡す
  - `gopls` の `build.directoryFilters`: `build/`（lint で TinyGo が作ったファイルのキャッシュ）を読ませない
  - `search.exclude`: 検索の結果に `build/` を出さない

## ツールとバージョンの上げ方

- ツールのバージョンは `mise.toml` と `mise.lock` で固定する
  - ダウンロード元とチェックサムは `mise.lock` に入っている
- `mise.toml` を変えたら `mise lock` で `mise.lock` も更新してコミットする（CI は `mise lock --check` で古い lock を落とす）
- `mise lock` は CI の mise-action の `version` 以上の mise で実行する（古いバージョンは `--check` がなく、2026.12.2 より前の Homebrew 版は provenance の検証で失敗する）
  - 手元の mise が新しく lock の形式が変わったら、Renovate で CI の `version` も上げてから入れる
  - CI の `version` の patch は自動でマージされるので、手元の mise がそれより古くなっていても人は気づかない、patch の差では `mise lock` が落ちて気づくとは限らないが、害は小さい、落ちたら手元の mise を上げる
- cspell は `tamachi-go/.github` の `tools/_cspell` で固定したものを、`mise.toml` の `[tasks.spell]` の `SPELL_SHA`（そのコミット）で取ってくる（`tools/spell.sh`）<br>
  `SPELL_SHA` は Renovate が `tamachi-go/.github` の main に合わせて上げ、曜日を選ばずに PR を出し、CI が通れば自動でマージする（[dependency-updates.md](dependency-updates.md#spell_sha)）
  - `tamachi-go/.github` が public であることが前提<br>
    private にすると、CI では認証なしの `git fetch` と、このリポジトリの `GITHUB_TOKEN` での `gh api` の compare（`SPELL_SHA` が main にあるかの確かめ）が通らず、必須チェックの `cspell` がすべての PR で落ちる<br>
    同じく必須チェックの `prose` も、Markdown か検査の仕組みを変えた PR で落ちる<br>
    手元でも、`tamachi-go/.github` を読めない人はまだ取っていない `SPELL_SHA` を取れず、lefthook の `make spell` が落ちてコミットできなくなる
- textlint は `[tasks.prose]` の `PROSE_SHA` のコミットの `tools/_textlint` で、`tools/prose.sh` が取ってくる<br>
  上げ方と、`tamachi-go/.github` が public である前提は `SPELL_SHA` と同じ（[dependency-updates.md](dependency-updates.md#prose_sha)）
- govulncheck は `Makefile` の `GOVULNCHECK` のバージョンを `go run` で取ってくる（中身は Go のチェックサムデータベースで確かめられる）<br>
  Renovate も Dependabot も上げないので、上げるときは手で書き換える
  - [dependency-updates.md の待ち期間](dependency-updates.md#待ち期間サプライチェーン攻撃への備え)（公開から 7 日、公開日は `go list -m -json golang.org/x/vuln@<バージョン>` の `Time`）と配布元の確認は、手で上げるときも同じく守る
- `make lint` で TinyGo 向けコードを golangci-lint にかけるための [tinygo-packages-driver](https://github.com/tamachi-go/tinygo-packages-driver) は、`Makefile` の `DRIVER_PKG` のバージョンを `go install` で `build/tools/` に入れる（中身は Go のチェックサムデータベースで確かめられる）<br>
  バージョンは Renovate が上げ、バージョンか `mise.toml` が変わると次の `make lint` で作り直す
- 依存の更新の PR は、Dependabot と Renovate が分担して出す
  - Dependabot（`.github/dependabot.yml`）: GitHub Actions（`uses:` と `.github/workflows/actions.lock`）
  - Renovate（`renovate.json` と、共通設定 `tamachi-go/.github` の `renovate-config.json`）: それ以外<br>
    Go モジュール・`mise.toml`（`SPELL_SHA` と `PROSE_SHA` も）・`Makefile` の `DRIVER_PKG`・mise-action の `version`
  - ワークフローを足したら `gh actions-lock` で `actions.lock` を作り直す
  - patch の更新は、ファームウェアに入る依存と書き込みに使う picotool を除き、チェックがすべて通れば Renovate が自動でマージする（[dependency-updates.md](dependency-updates.md#自動でマージする更新)）
  - 依存の更新の PR を確かめる観点は [dependency-updates.md](dependency-updates.md)

## make のターゲット

| ターゲット       | 内容                                                                                                                            |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| `setup`          | ツールのインストールと Git フックの設定                                                                                         |
| `build`          | `build/<APP>.uf2` をビルドする（`APP=blink`）                                                                                   |
| `build-all`      | `cmd/` 以下のすべてをビルドする（CI と同じ）                                                                                    |
| `flash`          | ビルドして picotool で XIAO RP2040 に書き込む（`APP=blink`、`PORT=<シリアルポート>`）                                           |
| `monitor`        | シリアルモニタ                                                                                                                  |
| `log`            | シリアルの出力を PC の時刻つきで `logs/` に記録する（[logging.md](logging.md)）<br>perl と lsof が要る                          |
| `test`           | ホストで動くパッケージをテストする（並びは毎回変え、キャッシュを使わない）<br>`GO_TEST_FLAGS` で上書きできる                    |
| `lint`           | golangci-lint（ホスト向けと TinyGo 向けを別々に）・doccheck・ignorecheck・shellcheck・shfmt（`shfmt-fallback` も）・actionlint  |
| `doccheck`       | doccheck だけを実行する（Markdown だけを変えたときに）                                                                          |
| `vulncheck`      | govulncheck で既知の脆弱性を探し、Go のバージョンのずれでも落ちる<br>TinyGo 側と drivers・tinyfont は見ない、ネットワークが要る |
| `fmt`            | gofmt / goimports / shfmt で整形する                                                                                            |
| `shfmt-fallback` | `lint` のうち、ユーザーの shfmt の設定で結果が変わらないかの確認だけを実行する（[shfmt を上げたとき](#shfmt-を上げたとき)）     |
| `spell`          | cspell でスペルチェックする（`SPELL_FILES` でファイルを指定）<br>辞書にない単語は `project-words.txt` に足す                    |
| `prose`          | textlint で Markdown の日本語を検査する（[日本語の検査](#日本語の検査)）                                                        |
| `vscode`         | VS Code の Go 拡張向けの `.vscode/settings.json` を作る（[VS Code](#vs-code)）                                                  |
| `clean`          | ビルド成果物を消す                                                                                                              |

- `APP=blink` などの変数は `make flash PORT=<シリアルポート>` のようにコマンドラインで渡したときだけ効く<br>
  同じ名前の環境変数（Web の開発環境の `PORT=3000` など）は拾わない
- `make spell` の中身は `mise.toml` の `spell` のタスクで、初回と `SPELL_SHA` が変わったときはネットワークが要る
- `SPELL_FILES` を指定しなければ、追跡しているファイル全体を見る<br>
  `SPELL_FILES` は名前の単純なファイルを少し指定するためのもの
  - シェルの特殊文字（空白・`$`・`;`・`` ` ``・`\`・引用符・`&`・`|`・`<`・`>`・`(` など）を含む名前は、make のレシピに埋め込まれて別のファイルになったりコマンドとして実行されたりする<br>
    `>` を含む名前は、ファイルを上書きし得る
  - `#` で始まる名前はシェルのコメントになり、そこから後ろの指定が消える（ほかに指定がなければ、全体を見る）
  - glob は cspell ではなく make のシェルが展開するので、`**` は 1 階層しか見ない（`docs/**/*.md` は `docs/*/*.md` と同じになり、`docs/*.md` を含まない）
  - 何にも当たらない指定や打ち間違えたファイル名は、0 ファイルのまま成功に見える
- まとめて指定するときは make を通さず `git ls-files -z --full-name -- ':(top,glob)docs/*.md' | xargs -0 -r mise run spell --` のように実行する
  - `top` と `--full-name` で、サブディレクトリから実行しても直下からのパスを渡す
  - `glob` を付けないと、git のパスの指定の `*` は `/` もまたぐ
  - `-r` を付けないと、1 つも当たらないときに GNU の xargs は引数なしで実行して全体を見る（macOS の xargs は何も実行しない）<br>
    付けても、1 つも当たらなければ何も実行せずに成功で終わるので、`[spell] $ bash tools/spell.sh …` の行が出たかで実行されたかを見る
  - `git ls-files` なので、`git add` する前の新しいファイルは見ない

## 日本語の検査

`make prose` は、Markdown の日本語の言い換えと 100 字を超える文を textlint で検査する

- 引数なしでは main から変更した行だけを検査し、既存の文は検査しない<br>
  PR の CI（`.github/workflows/prose.yml`）も、PR で変更した行だけを検査する
  - 複数行にわたる文は、1 行だけを変えても文全体を検査する
- `make prose PROSE_ARGS=--staged` はステージした行だけを、`make prose PROSE_ARGS=--all` は全体を検査する
- 指摘が出たら、辞書の指摘は `=>` の後ろの言葉に言い換え、長さの指摘は文を分けるか箇条書きにする
  - 言葉そのものを説明する文では、その言葉をインラインコードにすると指摘されない
- 辞書とルールは `tamachi-go/.github` の `tools/_textlint` にあり、このリポジトリには置かない<br>
  誤検知したときは、`tamachi-go/.github` の辞書を直す（[textlint.md](https://github.com/tamachi-go/.github/blob/main/docs/textlint.md#誤検知したとき)）
  - 直した辞書は、Renovate が `PROSE_SHA` を上げる PR がマージされ、それを手元に取り込むまで効かない
  - それまでの間、誤検知だけが残ったコミットは `LEFTHOOK_EXCLUDE=prose git commit` で `prose` のフックだけを飛ばす<br>
    PR では必須チェックの `prose` が同じ指摘で落ちるので、ブランチに main を取り込んで直した辞書が効くまでマージできない<br>
    急ぐときは、誤検知された言葉を使わない文に言い換える
- 初回と `PROSE_SHA` が変わったときはネットワークが要る

## ビルドと書き込み

| APP           | 内容                                                                                                       |
| ------------- | ---------------------------------------------------------------------------------------------------------- |
| `blink`       | 基板上の LED を点滅させる                                                                                  |
| `thermo`      | D1 の 1-Wire バス上の DS18B20 を探し、ROM コードと温度を約1秒ごとに出す                                    |
| `display`     | D4（SDA）/ D5（SCL）の I2C1 につないだ SSD1306 OLED に、約1秒ごとに変わるダミーの温度を出す                |
| `encoder`     | D8/D9 のロータリーエンコーダーを回すたびに、積算した位置と向きを出す                                       |
| `encoderled`  | D6 のエンコーダー内蔵の赤 LED を数回点滅させたあと、PWM で明るさをゆっくり上げ下げする                     |
| `button`      | D10 の決定ボタンを押すと pressed、離すと押していた時間（ms）と押した回数を出す                             |
| `buzzer`      | D2 の圧電ブザーで操作音・目標到達・異常停止の想定のビープと、2〜5kHz の周波数を順に鳴らす                  |
| `heatercheck` | D0 のヒーター出力を時間比例制御で ON/OFF し、出力率を順に変えて、ヒーターの代わりの LED のダミー負荷で確かめる<br>温度を見ないので本体（ヒーターつき）には書き込まない<br>動き・止まり方・つなぎ方は [assembly.md](assembly.md#ダミー負荷でヒーターの出力を確かめる) |
| `kandogo`     | 本体<br>エンコーダーで燗を選び、ボタンで加熱開始、加熱中は経過時間と目標に届くまでの残り時間の見込みを表示、到達でブザーと LED、長押しで中止、保温中の短押しで保温の時間を延長<br>D0 を周期2秒の時間比例で制御し、異常で停止（ボタンで確認）<br>調整用に、温度を測るたびの状態を `level=<重大度> msg=state` で始まる logfmt の行でシリアルに出す |

- `encoder` で時計回りに回して位置が減るときは、`internal/board` の `EncoderPinA` と `EncoderPinB` を入れ替える
- `encoder` のクリック位置の A/B の状態（`internal/board` の `EncoderDetent`）は実機で A/B とも High（`quadrature.PhaseAHighBHigh`）と確認済み
  - 違うと向きを変えた直後の 1 クリックがずれる
- 2回目以降は TinyGo のプログラムが動いていれば `make flash` だけでよい（USB シリアルを 1200 baud で開いて BOOTSEL に切り替える）
  - 失敗したら B+R（[README](../README.md#最短の手順)）をしてから再実行する
- 誤書き込みを防ぐため、書き込み先のボードを1台に決められないとき（Raspberry Pi の USB の VID `2E8A` のボードが複数つながっているなど）は中止する
  - `make flash PORT=<シリアルポート>` で指定できる（`scripts/flash.sh` を直接呼ぶときは `BOARD_PORT=<シリアルポート>`）
  - 空の `PORT=` は指定の誤りとして中止する
- picotool がないとき（mise を有効にしていないシェルで `scripts/flash.sh` を直接呼んだなど）は、ボードに何もせずに中止する
- picotool がボードに接続できないなどで BOOTSEL のボードを数えられないときは、picotool の出力を出して中止する<br>
  BOOTSEL に切り替える前にわかったときは、動作中のボードには何もしない<br>
  切り替えたあとにわかったときはボードが BOOTSEL のまま残っていることがあり、原因を直し、ほかの Raspberry Pi のボードを外してから `PORT=` を付けずに再実行すればそのまま書き込める（書き込まずに戻すには R を押す）<br>
  `PORT=` を付けたままだと、指定したポートとは別に BOOTSEL のボードがあるとして中止する
- Linux では picotool の udev ルールと libusb-1.0 が必要（ないと BOOTSEL でもデバイスが見つからない）
  - udev ルールは picotool の [60-picotool.rules](https://raw.githubusercontent.com/raspberrypi/picotool/master/udev/60-picotool.rules)（raw のファイル）を `/etc/udev/rules.d/` に置き、`sudo udevadm control --reload-rules && sudo udevadm trigger` で読み込み直す
  - このルールは plugdev グループに USB を開かせるので、SSH などデスクトップのログインでないときは `sudo usermod -aG plugdev $USER` も要る
  - libusb-1.0 は Debian / Ubuntu なら `sudo apt install libusb-1.0-0`
  - `make monitor`・`make log`・`make flash` でシリアルポートを開くには、Debian / Ubuntu なら `sudo usermod -aG dialout $USER` で dialout グループに入る（グループを足したらログインし直す）
- macOS では `RPI-RP2` ドライブがマウントされないことがあるが、picotool は USB で直接書き込むので問題ない

## リポジトリの構成

- `cmd/<name>`: 動作確認用プログラムとファームウェア（TinyGo でビルド）
- `internal/...`: 用途ごとのパッケージ
  - `machine` に依存しないものはホストで `go test`、依存するものは TinyGo 向けに lint する
  - `internal/board` は `cmd/` のプログラムの間で同じでなければならないものを 1 か所にまとめる（`machine` に依存する）
    - ピン割り当て（[hardware.md](hardware.md#ピン割り当てseeed-xiao-rp2040) の表と同じ）・ヒーターのゲート・ウォッチドッグ・ブザー
    - ヒーターの時間比例の周期・ボタンのチャタリングの時間・エンコーダーのデテント位置の位相・OLED の I2C のクロックとアドレス
  - 本体の音（`internal/chime`）と画面の寸法（`internal/screen`）は、確認用プログラムも同じものを使う
  - 確認用プログラムが本体と違う値を意図して使うもの（ポーリングの間隔・LED の PWM・設定の誤りで止まったときの出し方など）は、それぞれの `cmd/` に置く
- `scripts/`: Makefile から呼ぶスクリプト
  - `flash.sh` は書き込み先を1台に決められたときだけ BOOTSEL に切り替えて書き込み、`log.sh` はシリアルの出力を PC の時刻つきで `logs/` に記録し、`port.sh` は両方で使うボードのシリアルポートを探し、`packages.sh` はパッケージを TinyGo 向けとホスト向けに分けて出し、`vulncheck.sh` は `make vulncheck` の govulncheck を実行して Go のバージョンを確かめ、`vscode.sh` は VS Code の設定を作り、`shfmt-fallback.sh` は `make shfmt-fallback` でユーザーの shfmt の設定に結果が左右されないかを確かめる
- `tools/spell.sh`: `make spell`（`mise run spell`）から呼ばれ、`tamachi-go/.github` の `SPELL_SHA` のコミットの `tools/_cspell` を取ってきて実行する<br>
  取ってきたものは `XDG_CACHE_HOME`（なければホームの `.cache`）の下の `tamachi-go/cspell` に置き、リポジトリと worktree の間で共有する（`SPELL_CACHE_DIR` で変えられる）<br>
  `tamachi-go/.github` の `tools/spell.sh` を変えずに写したもの
- `tools/prose.sh`: `make prose`（`mise run prose`）から呼ばれ、`PROSE_SHA` のコミットの `tools/_textlint` を取ってきて実行する<br>
  取ってきたものの置き場所は `tamachi-go/textlint`（`PROSE_CACHE_DIR` で変えられる）で、ほかは `tools/spell.sh` と同じ
- `tools/doccheck`: `make lint` で [コメントの規約](conventions.md#コメント)（doc コメントの書き出し・行末の句点・数字と ℃ の間の空白）と Markdown の [文章の書き方](conventions.md#文章の書き方)（句点・段落の中の改行）を確かめるツール
- `tools/ignorecheck`: `make lint` で、`ci.yml` と `govulncheck.yml` の [省くファイルの一覧](#lint-とフック) がずれていないかを確かめるツール
- `docs/`: このドキュメント

## lint とフック

- `make setup` で lefthook の pre-commit フックが入る
  - コミットのたびに、変わったファイルに合わせて次のものが走る
    - Go とシェルスクリプト: `make fmt`（整形した結果もコミットに含める）と `make lint`
    - ワークフローと、lint の結果を変える設定ファイル: `make lint`<br>
      設定ファイルは `.golangci.yml`・`.editorconfig`・`go.mod`・`tools` の下の `go.mod`・`Makefile`・`mise.toml`
    - Markdown: `make doccheck`
    - 毎回: `make spell` と、ステージした行だけを見る `make prose`
- CI は次のものを実行する
  - `.github/workflows/ci.yml`: `make test`・`make lint`・`make build-all`
  - `.github/workflows/cspell.yml`: `make spell`・`make doccheck`
  - `.github/workflows/prose.yml`: `make prose`（PR だけ）<br>
    毎回起動し、Markdown と検査の仕組みが変わっていなければ検査を飛ばして成功になる
  - `ci.yml` は毎回起動し、PR の変更が make の結果に関係しないものだけなら make のジョブを飛ばす
    - 判定は `changes` ジョブで、main への push では常に走らせる
    - 関係しないものは、ルート直下・`docs/`・`case/`・`.claude/` の `*.md`、`case/` の STL、`mise.toml` の `SPELL_SHA` と `PROSE_SHA` の行など
    - ほかの場所の `*.md` は、テストの入力のことがあるので飛ばさない
  - `ci.yml` の `ci-ok` は make のジョブの結果をまとめて報告し、飛ばしたときも成功になる
  - どのジョブも `timeout-minutes` を付けていて、打ち切られたジョブは cancelled か failure になり、必須チェックの `ci-ok`・`cspell`・`prose` が通らずマージできない<br>
    そのときは、ログで止まった所と原因を見てから Re-run する
  - main のルールセットで必須チェックにするのは `ci-ok`・`cspell`・`prose`（確かめ方は [review-checklist.md](review-checklist.md#セキュリティサプライチェーン)）
- `make vulncheck` は `.github/workflows/govulncheck.yml` が PR・main への push・毎日 00:17 UTC（09:17 JST）・手動（workflow_dispatch）で実行する
  - schedule は GitHub の混み具合で数時間遅れることがあるので、朝に見ると `gh run list` の先頭がまだ前日の実行のことがある
  - 新しい勧告が出ただけで関係ない PR がマージできなくならないよう、`ci.yml` と分けて必須チェックにしない
  - PR では `ci.yml` の `changes` で関係ないとする変更だけなら、`paths-ignore` で起動しない<br>
    ただし `mise.toml` の `SPELL_SHA` と `PROSE_SHA` の行だけの変更は、`paths-ignore` ではファイルの中を見分けられないので起動する
  - 省くファイルを変えるときは `paths-ignore` を直して `make lint` を実行し、出た行で `changes` の `ignore='…'` の行を置き換える<br>
    `tools/ignorecheck` が `paths-ignore` から正規表現の 1 行を作り、`ignore='…'` の行と文字列として違うと落ちる
    - `make lint`・`make test`・`make build-all` の結果を変えるファイル（`.golangci.yml`・`scripts/` など）は足さない<br>
      2 つの一覧は同じ内容にするので、足すと必須チェックの `ci-ok` がまとめる make のジョブまで飛ばされる
      - 一覧にある `.md` は例外で、`make lint` の doccheck の結果を変えるが省いてよい<br>
        `cspell.yml` が、変更の内容によらず `make doccheck` を実行するため
    - `paths-ignore` は引用符で囲んで 1 行に 1 パターンで書き、記号は `*` と `**/` だけを使う<br>
      ほかの書き方は、一覧が同じでも落ちる
    - 見るのは `ignore='…'` の行だけで、`ignore` へのほかの代入や、`ignore` を使う `grep` と `git diff` の変更では落ちない
  - 公開リポジトリで 60 日活動がないと GitHub が schedule を無効にし、通知には頼れない（schedule の失敗の通知も cron を最後に変えた人にしか届かない）<br>
    `gh api repos/<owner>/<repo>/actions/workflows/govulncheck.yml --jq .state` が `active` でなければ（止まると `disabled_inactivity`）、Actions の画面の govulncheck のワークフローから有効に戻す<br>
    あわせて `gh run list --workflow govulncheck.yml --branch main --limit 5` の先頭が success かを見る
  - 見ていないもの（TinyGo 側と drivers・tinyfont、呼んでいない箇所）は [review-checklist.md](review-checklist.md#セキュリティサプライチェーン)
- `make vulncheck` は、govulncheck が標準ライブラリの照合に使った Go のバージョン（`-show version` の `Go:`）が `mise.toml` の `go`（ファームウェアとホストが使うバージョン）と違うと落ちる（`scripts/vulncheck.sh`）
  - 3 つの `go.mod` の `go` 行が `X.Y.Z` の形で `mise.toml` と同じでないとき、`toolchain` 行があるときも落ちる（`go.mod` が新しいと `GOTOOLCHAIN=auto` で別のバージョンに切り替わって照合されるため）
  - 直し方は `mise.toml` と 3 つの `go.mod` のバージョンをそろえる（Renovate の `go` グループが一緒に上げる）
  - 環境変数（`GOVERSION`・`GOTOOLCHAIN`・`MISE_GO_VERSION`）でバージョンを上書きしていても落ちるので、そのときは外す
  - Go の修正版で直る標準ライブラリの勧告が出ると、呼び出し経路にあれば `go` グループの PR を入れるまで落ちる（使っているバージョンに残っているので意図どおり）<br>
    Renovate の PR は共通設定（tamachi-go/.github の `renovate-config.json` の `schedule`）で月曜 0〜12 時台（JST）にしか出ないので、それまで最大 7 日、毎日落ちる（cron を最後に変えた人には失敗の通知も毎日届く）<br>
    Renovate の PR がほかに 5 つ開いていると、`prConcurrentLimit`（5）で次の回に持ち越され、さらに遅れ得る<br>
    `go` の PR は自動ではマージしないので、出たら [dependency-updates.md](dependency-updates.md) の観点で見て手でマージする<br>
    勧告のように PR 側でも同じく落ちる原因のときは、govulncheck が落ちている間に CI が実行された `SPELL_SHA` の PR も落ちて、自動ではマージされない（[dependency-updates.md](dependency-updates.md#spell_sha)）<br>
    急ぐなら Dependency Dashboard の issue で PR を出させるか、手で `mise.toml` と 3 つの `go.mod` を上げる<br>
    patch は Awaiting Schedule の `go` の更新にチェックを入れ、修正が新しい minor にしか出ないときは `renovate.json` の `dependencyDashboardApproval` で Pending Approval に並ぶので、TinyGo が対応していることと、新しい minor でビルドされた golangci-lint を先にマージしたことを確かめてから承認する（[dependency-updates.md](dependency-updates.md#ビルドの整合性) の TinyGo と Go、golangci-lint をビルドした Go）<br>
    その golangci-lint は待ち期間を待たずに入れてよい（同じ所）<br>
    TinyGo の対応版が出ていないか、新しい minor でビルドされた golangci-lint をまだマージしていなければ承認できず、そろうまで govulncheck は落ちたまま待つ<br>
    新しいバージョンが一覧に出るのも、チェックや承認のあと PR が出るのも、Renovate が次に動いたとき（数時間かかることがある）
- lint の方針は [conventions.md](conventions.md#lint)

### shfmt を上げたとき

- shfmt は、`.editorconfig` で決めていないプロパティを、ユーザーの設定ディレクトリ（macOS は `~/Library/Application Support`、Linux は `$XDG_CONFIG_HOME` かホームの `.config`）の `shfmt/editorconfig` から `root = true` を越えて埋める<br>
  人によって `make fmt`・`make lint` の結果が変わらないよう、`.editorconfig` に shfmt が読むプロパティをすべて既定と同じ値で書いている
- 上げたら、そのバージョンのタグの `cmd/shfmt/main.go` で次を見る（`cmd/shfmt/shfmt.1.scd` の EXAMPLES の EditorConfig の例は補助に見る）
  - `propsOptions`・`propGet` が読むプロパティの増減と名前の付け替え
    - 増えたら `.editorconfig` の `[*.sh]` に既定と同じ値で足す
    - 名前が付け替わると新しい名前が先に引かれる（3.15.0 の `switch_case_indent` から `case_indent`、`shell_variant` から `language_dialect`）ので、旧名のままだとフォールバックの新しい名前に負ける
  - ディレクトリを走査するときの `ignore` の判定がどのパスに当たるか
    - いまはディレクトリの名前にもかかるので、`.editorconfig` の `[*]` に書いている
  - `language_dialect` に書いた `shebang` がまだ読めない値のままか
    - `auto` のように panic する値を書くと、`make lint`（`make shfmt-fallback`）は panic を出して止まる
    - `auto` と書くと panic するのが直っていれば `auto` に替える<br>
      替えたら、`dialect.sh` のエラーの文言が `via -ln=auto` から `via EditorConfig` に変わって、`make lint`（`make shfmt-fallback`）の既定との比較で落ちないかを見る
- 確かめ方: `make lint` が `scripts/shfmt-fallback.sh` を実行する（それだけを実行するなら `make shfmt-fallback`）<br>
  CI の `make lint` でも毎回実行されるので、Renovate の shfmt の PR の CI でも確かめられる<br>
  ただし、増えたプロパティや付け替わった名前は、スクリプトの `PROPS` の一覧と試験用のスクリプトに足さないと気づけないので、人が見る minor・major では `main.go` を見るのは要る<br>
  名前の付け替えは minor（3.15.0）で起きた、patch は自動でマージされて人が見ないので、patch で起きたら `make lint` が落ちたときなどにあとで気づいて直す<br>
  上げて `make lint` がここで落ちたら、`main.go` を見て `.editorconfig` の値と `PROPS` の値・名前を直す（既定が変わったり名前が消えたりしたときも、`.editorconfig` や試験用のスクリプトの誤りと同じメッセージになる）
  - `./scripts/shfmt-fallback.sh` を素で実行すると、PATH の shfmt が mise の shim（mise 本体への symlink）なら、HOME を差し替える前に止まる<br>
    差し替えた HOME で shim を動かすと、`MISE_TRUSTED_CONFIG_PATHS` など HOME の外から `mise.toml` を信頼させているときは、mise が一時ディレクトリにツールを入れ直すため（`mise trust` の記録は HOME の下にあるので、ふつうは not trusted のエラーで終わる）<br>
    mise 本体を `mise` 以外の名前で置いているときは見分けられない
  - 全部のプロパティが効く試験用のスクリプトに、プロパティを 1 つずつ既定と違う値にしたフォールバックを置いてかけ、置かないときと出力・終了ステータスが同じかを見る<br>
    `scripts/*.sh` には行をまたぐ `&&` や揃えの空白などがなく、プロパティが抜けても差が出ないことがあるので、`scripts/*.sh` にはかけない
  - フォールバックを置かないときの結果が `root = true` だけの `.editorconfig`（shfmt の既定）と違っても落ちる
  - 同じフォールバックで `root = true` だけの `.editorconfig` に差が出ないと、試験用のスクリプトがそのプロパティを試せていないとして落ちる
  - 手で実行するときは、`mise exec -- env HOME=<一時ディレクトリ> shfmt …` の順にする（`HOME=… mise exec` だと mise が一時ディレクトリにツールを入れ直し始める）<br>
    Linux は `HOME` の代わりに `XDG_CONFIG_HOME` に絶対パスを渡す（相対パスだと shfmt は黙ってフォールバックを読まない）

## PR とコミット

ブランチ・コミット・PR の決まりは [CONTRIBUTING.md](../CONTRIBUTING.md#ブランチコミットpr)

## 実機での確認

- 電源・配線・ボタン・ヒーターなどの物理的な操作は人が行う
- コミット済みのプログラムの書き込み（`make flash`）とログの記録（`make log`）は、人がボードをつないで頼んだときに AI が行ってよい
- 加熱を伴うテストは、人がその場にいるときだけ行う

### TinyGo と drivers を上げたとき

TinyGo か `tinygo.org/x/drivers`・`tinygo.org/x/tinyfont` を上げたら、本体（`kandogo`）を書き込んで次の順に確かめる<br>
どれかが違ったら、AC アダプターを抜いてそこで止め、USB だけでつないで元のファームウェアに戻す<br>
USB を抜く確認は最後にする

1. 書き込む前
   - 書き込みと戻すときは、AC アダプターを抜いて、USB だけでつなぐ（[hardware.md の USB と 24V](hardware.md#usb-と-24v)）<br>
     24V が入った基板にもう挿していたら、USB と AC アダプターを抜いてから、USB だけでつなぎ直す
   - 戻せるよう、上げる前のコミットで `make build APP=kandogo` して、`build/kandogo.uf2` を `build/` の外にバージョンの入った名前（`kandogo-tinygo<バージョン>.uf2` など）で写しておく<br>
     上げる PR をマージしたあとの main はもう新しいバージョンなので、`git switch --detach <上げたコミット>^` で戻し、`mise.toml` の `tinygo` と `go.mod` の drivers・tinyfont が元のバージョンなのを確かめてから `make build` する<br>
     上げたコミットは、TinyGo なら `git log -1 --format=%h -G '^tinygo = ' -- mise.toml`、drivers・tinyfont なら `git log -1 --format=%h -G 'tinygo\.org/x/(drivers|tinyfont) ' -- go.mod` で探す<br>
     出たコミットの `git show <コミット> -- mise.toml go.mod` で、確かめる依存が元のバージョンから新しいバージョンに変わっているのを確かめ、違えば `-1` を外してさらに前を探す<br>
     ツールのバージョンはそのチェックアウトの `mise.toml` から mise が選ぶ<br>
     `build/` の中は次の `make build` で上書きされ、`make clean` で消える<br>
     写したら `git switch -` で戻る
   - 上げたブランチで、`mise exec -- tinygo version`（drivers・tinyfont なら `go.mod`）が新しいバージョンなのを確かめてから、`make flash APP=kandogo` で書き込む<br>
     `APP` を付けないと `blink` が書き込まれる
   - 戻すときは、写しておいた uf2 を `env -u BOARD_PORT mise exec -- ./scripts/flash.sh <uf2 のパス>` で書き込む<br>
     ポートを指定するときは `env BOARD_PORT=<シリアルポート> mise exec -- ./scripts/flash.sh <uf2 のパス>`
   - 1200 baud で BOOTSEL に切り替わらないときは、B を押したまま R を押して離し、B を離してから書き込む
2. USB だけでつなぐ（AC アダプターは抜いたまま、24V を入れない）
   - 起動したときも R ボタンを押したときも、`WATCHDOG RESET` を出さずに選択の画面になる
   - 3 秒（ウォッチドッグの時間）より長く置いても再起動しない
   - 2 つの温度・画面・エンコーダー・ブザーが動く
   - どれかが違ったら 24V は入れない
3. 24V を入れて加熱する（順番は [hardware.md の USB と 24V](hardware.md#usb-と-24v) のつなぎ方）
   - 酒タンポを入れないで水マスに線（底から約8cm）まで水を張り、酒タンポに水を 1 合入れて底に置き、2 つのプローブをそれぞれに入れる
   - USB を抜き、AC アダプターをつないで、画面が消えるほうに電源スイッチを倒す
   - USB を挿してから電源スイッチを入れる
   - 30℃ のような低い目標を選ぶと早く終わる<br>
     2 回目からの加熱は、目標を 35℃・40℃ と上げるか水を冷ましてから始める（そのままだとすぐに届いて、加熱中の確認ができない）
   - 加熱を始める前に `make log` を始め、加熱から保温まで途切れずに記録する
   - 決定ボタンの長押しで加熱が止まり、ログに `on=0` が出る
   - 選び直して加熱を始めてから、`make log` を Ctrl+C で止めても再起動せず、加熱を続ける
4. 最後に、`make log` を始め直してから、加熱している間に USB を抜く
   - 10 秒以内に `WATCHDOG RESET` が出て、加熱が止まる<br>
     出なければ、すぐに電源スイッチを切り、確認は失敗とする
   - 上で電源スイッチを切っていなければ、ここで切る<br>
     どちらの場合も画面が消えるのを確かめる（USB を抜いているので、消えなければ OFF の側に倒れていない）
   - つなぎ直すときは、画面が消えたまま酒タンポを出して水が線まであるのを確かめ、足りなければ線まで足し、酒タンポを戻して、USB を挿してから電源スイッチを入れる
5. 使わない確かめ方
   - ポートを開いたまま読まない（`make monitor` を Ctrl+Z で止めるなど）: macOS では CDC のドライバーが受け取り続け、少なくとも数分は止まらなかったので、送信が詰まったときの確認にならない（[logging.md の OS ごとに確かめたこと](logging.md#os-ごとに確かめたこと)）<br>
     Linux では確かめていない
   - 24V を入れたまま USB を抜き挿しする: Mac では、つなぎ直しの手順を踏むまで認識しなかった（[hardware.md の USB と 24V](hardware.md#usb-と-24v)）

まだ確かめていないこと:

- 24V より先に USB を挿して、挿したままウォッチドッグで再起動したとき（PC のスリープなど）に、ポートが戻り、`make log` が `# reconnected` を記録するか

## 開発の段階

1. TinyGo環境構築、XIAOのLED点滅
2. DS18B20 ×2 の読み取り（シリアル出力）
3. OLED表示、エンコーダー・ボタン・ブザー
4. ヒーター出力（まずLED＋抵抗のダミー負荷で確認）
5. 制御ロジックと安全機能
6. 実機（水マス・ヒーター）で調整

組み立てる順と、ヒーターをつないで初めて加熱するまでの確認は [assembly.md](assembly.md)

## AI での作業の補助

リポジトリ直下の `CLAUDE.md` は Claude Code が読み込む入口で、作業のたびに要る docs（[conventions.md](conventions.md)・[development.md](development.md)・[CONTRIBUTING.md](../CONTRIBUTING.md)・[hardware.md](hardware.md)・[control.md](control.md)）を取り込み、AI だけに要る注意を足している<br>
決まりはすべて docs と `CONTRIBUTING.md` に書き、`CLAUDE.md` にだけある決まりは作らない

プロジェクトのスキル（`.claude/skills/`）:

- `review-deps`（`/review-deps <PR番号>`）: Renovate・Dependabot の依存更新 PR を [dependency-updates.md](dependency-updates.md) の観点で確かめ、結論と根拠をまとめる
