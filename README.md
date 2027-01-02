# kandogo

TinyGoで熱燗をつける湯煎マシン（燗銅壺）<br>
XIAO RP2040 で、酒温と水温を測りながらヒーターを制御する個人開発プロジェクト

発表: Go Connect Day 2026-12-12「熱燗をdeferするな - TinyGoで作る熱燗マシン」（[スライド](https://speakerdeck.com/rymiyamoto/20261212-go-connect-day-kandogo)）

- 酒タンポに入れた酒 1 合を湯煎し、日向燗 30℃ から飛びきり燗 55℃ までのプリセットの酒温まで温め、届いたらブザーで知らせて保温する
- 画面とつまみとボタンで燗を選び、加熱中は経過時間と、見積もれたときは目標に届くまでの残りの見込みを出す
- 空焚き・センサーの異常・上限温度・時間の上限で止める（仕組みと限界は [docs/control.md](docs/control.md)）

![完成品の写真: 左はステンレスの水マス、右は黒いケースの本体（内容は下の一覧）](docs/images/overview.jpg)

左が湯煎する水マス、右が制御する本体

- 水マス: 側面にポリイミドフィルムヒーターを貼って台座に乗せ、湯煎カバーから酒温プローブを差している
- 本体: 赤い銘板 kandogo・OLED・エンコーダーのつまみ・決定ボタンが付いている

## 注意

**作るのも使うのも自己責任で**<br>
24V のヒーターで湯を沸かすので、やけど・火災・感電・部品の焼損のおそれがある<br>
このリポジトリのプログラム・回路・ドキュメントは無保証で、使って起きたことに作者は責任を負わない（[LICENSE](LICENSE)）

- 使う手順と、手順ごとの注意は [docs/usage.md](docs/usage.md)
- 動かしている間は目を離さない
- ソフトの安全機能だけに頼らない<br>
  ヒーターの配線に直列の温度ヒューズ（99℃）と、電源側のヒューズ（5A）を必ず入れる<br>
  温度ヒューズは取り付けの位置も [docs/hardware.md](docs/hardware.md) のとおりにしないと、空焚きのときに切れるのが遅れたり、効かなかったりする
- 安全装置で止まったとき（画面に `STOPPED` が出てブザーが鳴ったとき）は、画面で原因を読んでから電源スイッチ（背面のロッカースイッチ）を切る<br>
  使い終わったとき（長押しで中止したあと・保温の上限で止まったあとも）と、使わないときも電源スイッチを切っておく<br>
  電源スイッチを切るのは、MOSFET が壊れて ON のまま（ドレインとソースがつながったまま）になると、プログラムがゲートを OFF にしてもヒーターの電流は止まらないため<br>
  このときは、電源側のヒューズ（5A）も AC アダプターの過電流保護も働かない（[docs/control.md](docs/control.md#安全) の限界）<br>
  選択の画面や停止の画面では安全の判定をしないので、水温が上がり続けても知らせない<br>
  電源スイッチは 24V の経路にあるので、MOSFET が ON のまま壊れていても、切ればヒーターは止まる<br>
  見分け方は [docs/usage.md の MOSFET が ON のまま壊れたら](docs/usage.md#mosfet-が-on-のまま壊れたら)、電源スイッチの切り方と確かめ方は [docs/usage.md の終わる](docs/usage.md#終わる)<br>
  長く使わないときは AC アダプターを抜く<br>
  画面の文言と、そのときにすることは [docs/usage.md の止まったとき](docs/usage.md#止まったとき)
- AC 100V 側は自作せず、市販の AC アダプター（24V 2.5A）を使う<br>
  別のアダプターにするなら、ヒューズ（5A）を見直す
- 湯面がヒーターより下がるのはプログラムで検知できない<br>
  水マスの内側に湯面の線を付け、酒タンポを置く前に線まで湯を張ったのを自分で確かめてから燗を選んで加熱を始める（[docs/usage.md の使う前に](docs/usage.md#使う前に)）
- 酒に浸けるプローブは食品に触れてよいものを選び、使ったら洗う<br>
  作者が使ったプローブ（[docs/parts.md](docs/parts.md#部品) の温度センサー）も別の製品も、買うときに、酒に触れ得る所（プローブの先、先とケーブルのつなぎ目、ケーブル）の材質を販売ページで確かめる<br>
  販売ページで確かめられないときは、別の製品を選ぶ<br>
  別の製品で合わせる条件:
  - DS18B20 の防水プローブで、3 線（外部給電）でつなげるもの（[docs/hardware.md の部品の取り付けと使い方](docs/hardware.md#部品の取り付けと使い方)）
  - ケーブルが背面の切り欠き（幅 4.6mm）を通る太さ<br>
    作者のプローブのケーブルは φ4mm（[case/README.md の合わせた部品と寸法](case/README.md#合わせた部品と寸法)）
  - 先の管が、酒温プローブの筒（ホルダーと湯煎カバー）と水温プローブの筒（酒たんぽリング）に合う太さ<br>
    酒温プローブの筒は、管が先端の穴（内径 6.6mm）を通り、管とケーブルのつなぎ目が穴に引っかかって止まるかを確かめる<br>
    そのつなぎ目が筒（内径 9.5mm）に入るかも確かめる（[case/README.md の合わせた部品と寸法](case/README.md#合わせた部品と寸法)）<br>
    水温プローブの筒（酒たんぽリング）は寸法を載せていないので、買ったあとに、刷ったリングの筒に差す<br>
    湯を張る前に、酒タンポを置かずにケーブルをリングのフックに掛け、先が湯面の線（水マスの目盛りの 700ml の高さ）より下にあるかを見る<br>
    続けて、斜め上から（暗ければ照らして）見るか、先を指で動かして、水マスの側面の壁と底に触れていないかを確かめる<br>
    作者のプローブでは、リングの筒が先を壁から離して支えるが、管が長いプローブや、つなぎ目が先端の穴を通るほど細いプローブでは、先が傾いたり底まで下がったりし得る<br>
    先がヒーターを貼った側面の壁に当たると、加熱中に湯より高い温度を読み得るので、リング以外で支えるときも当たらないようにする

### 値は作者の環境が前提

制御と安全の値（空焚き・上がらない判定・上限・加熱と保温の時間・制御の係数）は、次の環境を前提に、実測と計算で決めた

- ヒーター: 24V・約 38W（計算値、ポリイミドフィルムヒーター 3 枚並列）を、ステンレスの水マス 1000cc の側面に貼る
- 湯は約 700ml（酒タンポを入れない状態で湯面の線まで張った量）、酒器は前川金属の酒タンポ（品名「1号」）で、酒は 1 合（180ml）
- 室温は約 20〜22℃ の屋内

ヒーター・容器・湯や酒の量が違うと、値が合わずに誤って止まったり、止まるべきときに止まらなかったりする<br>
部品を変えたら、[docs/logging.md](docs/logging.md) の手順でログを取り、[docs/control.md](docs/control.md) の値を確かめ直してから使う

## 必要なもの

- macOS または Linux と [mise](https://mise.jdx.dev/)（ツールはすべて mise で入れる）
  - 確かめているのは Apple Silicon の macOS と x64 の Linux（CI）だけで、`mise.lock` もこの 2 つのプラットフォームの分しかない
  - Linux では `curl https://mise.run | sh` などで入れる（[mise の導入方法](https://mise.jdx.dev/getting-started.html)）
- 初回の `make setup` では、mise が `mise.toml` を信頼するか聞くので確かめて許可する（`mise trust`）
- Linux では picotool の udev ルールと libusb-1.0 も要る（[docs/development.md](docs/development.md#ビルドと書き込み)）
- `make log` には perl と lsof も要る（macOS には入っている）
- VS Code で開くなら `make vscode` で設定を作る（[docs/development.md](docs/development.md#vs-code)）
- Seeed XIAO RP2040 と USB ケーブル
  - 本体を組むときの部品は [docs/parts.md](docs/parts.md)、取り付けと配線は [docs/hardware.md](docs/hardware.md)

## 最短の手順

```sh
brew install mise      # 未導入の場合
make setup             # ツールのインストールと Git フックの設定
make build APP=blink   # build/blink.uf2 を生成
make flash APP=blink   # ビルドして XIAO RP2040 に書き込む（まずは LED の点滅で確かめる）

make flash APP=thermo  # プローブの ROM コードを読み、cmd/kandogo/probes.go に合わせる（docs/hardware.md）
make flash APP=kandogo # 本体のファームウェアを書き込む
make log               # 本体のシリアルの出力を PC の時刻つきで logs/ に記録する
make monitor           # シリアルの出力を記録せずに見る
```

- 書き込みは AC アダプターを抜いて、USB だけでつなぐ（[docs/hardware.md の USB と 24V](docs/hardware.md#usb-と-24v)）
- 初回（工場出荷時のファームウェア）は BOOTSEL モードにしてから `make flash` する
  - B ボタンを押したまま R ボタンを押して離し、B を離す
- `make flash APP=kandogo` の前に、`cmd/kandogo/probes.go` のプローブの ROM コードを自分のプローブに合わせる（手順は [docs/hardware.md](docs/hardware.md#プローブの-rom-コード)）
  - 作者のプローブの ROM コードのままだと、プローブが読めずに異常として止まる
- `APP` に指定できるプログラムと書き込みの注意は [docs/development.md](docs/development.md#ビルドと書き込み)
  - `heatercheck` は本体（ヒーターつき）には書き込まない
- ログの形式と解析は [docs/logging.md](docs/logging.md)
  - 加熱しながら `make log` を取るときは、湯を張り、電源スイッチの OFF を確かめてから、USB を挿して電源スイッチを入れる（確かめ方は [docs/hardware.md の USB と 24V](docs/hardware.md#usb-と-24v)）
- `make monitor` の注意
  - `make log` の途中で開かない（`make log` がほかのプログラムを調べるのは、始めるときとつなぎ直すときだけなので、行を取り合って記録が黙って欠ける）
  - 加熱中に見るなら、`make log` で記録して別の端末で `tail -f` する（[docs/logging.md の始める前に](docs/logging.md#始める前に)）<br>
    `make monitor` は PC のスリープを止めないので、スリープでシリアルの出力が詰まると、加熱中でも `WATCHDOG RESET` で止まりうる（[docs/logging.md のシリアルの出力が詰まるとき](docs/logging.md#シリアルの出力が詰まるとき)）<br>
    `make log` がスリープを止めるのは macOS で `caffeinate` があるときだけで、蓋を閉じたときや手動のスリープは止めない（[docs/logging.md の始める前に](docs/logging.md#始める前に)）

## ドキュメント

### 作る・使う人向け

| ファイル                                   | 内容                                                                                                          |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------- |
| [docs/usage.md](docs/usage.md)             | 使い方の手順と手順ごとの注意・止まったときの原因ごとの対処・MOSFET が ON のまま壊れたときの見分け方とすること |
| [docs/hardware.md](docs/hardware.md)       | 部品の取り付けと使い方・配線図・プローブの ROM コード・電源・USB と 24V のつなぎ方・ピン割り当て              |
| [docs/parts.md](docs/parts.md)             | 部品の型番・購入先・定格、工具と材料                                                                          |
| [docs/assembly.md](docs/assembly.md)       | 組み立ての順・通電前の確認・ダミー負荷でのヒーター出力の確認・ヒーターをつないで初めて加熱する                |
| [docs/control.md](docs/control.md)         | 燗のプリセット・制御方針・状態の移り変わり・安全の仕組みと限界                                                |
| [docs/logging.md](docs/logging.md)         | `make log` の使い方・シリアルの出力が詰まるとき・ログの形式・解析の例                                         |
| [docs/data/README.md](docs/data/README.md) | 実測データ（冷えた状態から 55℃ までの加熱）と列の意味・古い形式のログを CSV にする方法                        |
| [case/README.md](case/README.md)           | ケースと湯煎まわりの 3D プリント部品・印刷の設定・組み立て・合わせた部品と寸法                                |
| [docs/development.md](docs/development.md) | ビルドと書き込み（`APP` の一覧、Linux の udev と dialout）                                                    |

### 開発に加わる人向け

| ファイル                                                 | 内容                                                                                                                                                               |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [docs/development.md](docs/development.md)               | 開発環境・VS Code・ツールとバージョンの上げ方・make のターゲット・日本語の検査・ビルドと書き込み・リポジトリの構成・lint とフック・実機での確認・AI での作業の補助 |
| [CONTRIBUTING.md](CONTRIBUTING.md)                       | 受け付けるもの・準備・決まりの要点・出す前に実行するもの・ブランチとコミットと PR・実機に関わる変更                                                                |
| [docs/conventions.md](docs/conventions.md)               | コーディング規約（Go のスタイル・コメント・文章の書き方・グローバル変数とマジックナンバー・テスト・lint）                                                          |
| [docs/review-checklist.md](docs/review-checklist.md)     | 全体の点検の項目（最初に実行するもの・安全・コード・テスト・コメントとドキュメント・セキュリティとサプライチェーン・CI とツール）                                  |
| [docs/dependency-updates.md](docs/dependency-updates.md) | 依存の更新の PR の確かめ方（依存の地図・`SPELL_SHA`・`PROSE_SHA`・自動でマージする更新・既存が壊れないか・待ち期間・ビルドの整合性・結論の出し方）                 |

## 使用しているフォント

- `cmd/display` と `cmd/kandogo` の OLED 表示には [tinyfont](https://github.com/tinygo-org/tinyfont) の `proggy` フォント（ProggyTinySZ, Tristan Grimmer, MIT License）を使っている

## Issue と Pull Request

不具合の報告や提案は Issue で、修正は Pull Request で受け付ける<br>
受け付けるものと開発の決まりは [CONTRIBUTING.md](CONTRIBUTING.md)<br>
セキュリティの問題は Issue に書かず、[SECURITY.md](https://github.com/tamachi-go/.github/blob/main/SECURITY.md) の方法で知らせる
