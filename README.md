# kandogo

TinyGoで熱燗をつける湯煎マシン（燗銅壺）

## 開発環境

ツールのバージョンは [mise](https://mise.jdx.dev/) で固定している（`mise.toml`）。Docker は使わない（macOS の Docker からは USB に書き込めないため）。

```sh
brew install mise   # 未導入の場合
make setup          # go / tinygo / golangci-lint / lefthook / node を入れ、Git フックを設定
make help           # コマンド一覧
```

## ビルドと書き込み

```sh
make build APP=blink   # build/blink.uf2 を生成
make build-all         # cmd/ 以下のすべてをビルドする（CI と同じ）
make flash APP=blink   # ビルドして picotool で XIAO RP2040 に書き込む
make monitor           # シリアルモニタ
```

| APP           | 内容                                                                                                       |
| ------------- | ---------------------------------------------------------------------------------------------------------- |
| `blink`       | 基板上の LED を点滅させる                                                                                  |
| `thermo`      | D1 の 1-Wire バス上の DS18B20 を探し、ROM コードと温度を約1秒ごとに出す                                    |
| `display`     | D4（SDA）/ D5（SCL）の I2C1 につないだ SSD1306 OLED に、約1秒ごとに変わるダミーの温度を出す                |
| `encoder`     | D8/D9 のロータリーエンコーダーを回すたびに、積算した位置と向きを出す                                       |
| `encoderled`  | D6 のエンコーダー内蔵の赤 LED を数回点滅させたあと、PWM で明るさをゆっくり上げ下げする                     |
| `button`      | D10 の決定ボタンを押すと pressed、離すと押していた時間（ms）と押した回数を出す                             |
| `buzzer`      | D2 の圧電ブザーで操作音・目標到達・異常停止の想定のビープと、2〜5kHz の周波数を順に鳴らす                  |
| `heatercheck` | D0 のヒーター出力を周期2秒の時間比例制御で ON/OFF し、出力率を 25% 刻みで変える（LED のダミー負荷で確認）  |
| `kandogo`     | 本体。エンコーダーで燗を選び、ボタンで加熱開始、到達でブザーと LED、長押しで中止、保温中の短押しで保温の時間を延長。D0 を周期2秒の時間比例で制御し、異常で停止（ボタンで確認）。調整用に、温度を測るたびの状態を `log,` で始まる CSV 行でシリアルに出す |

- `encoder` で時計回りに回して位置が減るときは、`cmd/encoder` の A 相と B 相のピンを入れ替える
- `encoder` のクリック位置の A/B の状態（`cmd/encoder` の `detentPhase`）は実機で hh と確認済み。違うと向きを変えた直後の 1 クリックがずれる
- 初回（工場出荷時のファームウェア）は BOOTSEL モードにしてから `make flash` する。B ボタンを押したまま R ボタンを押して離し、B を離す
- 2回目以降は TinyGo のプログラムが動いていれば `make flash` だけでよい（USB シリアルを 1200 baud で開いて BOOTSEL に切り替える）。失敗したら上の B+R をしてから再実行する
- 誤書き込みを防ぐため、書き込み先のボードを1台に決められないとき（Raspberry Pi のボードが複数つながっているなど）は中止する。`make flash PORT=<シリアルポート>` で指定できる
- Linux では picotool の udev ルールと libusb-1.0 が必要（ないと BOOTSEL でもデバイスが見つからない）
- macOS では `RPI-RP2` ドライブがマウントされないことがあるが、picotool は USB で直接書き込むので問題ない

## 構成

- `cmd/<name>`: 動作確認用プログラムとファームウェア（TinyGo でビルド）
- `internal/...`: 用途ごとのパッケージ。`machine` に依存しないものはホストで `go test`、依存するものは TinyGo 向けに lint する
- `scripts/`: Makefile から呼ぶスクリプト。`flash.sh` は書き込み先を1台に決められたときだけ BOOTSEL に切り替えて書き込み、`packages.sh` はパッケージを TinyGo 向けとホスト向けに分けて出す
- `tools/tinygo-packages-driver`: `make lint` で TinyGo 向けコードを golangci-lint にかけるための補助ツール

## 使用しているフォント

- `cmd/display` と `cmd/kandogo` の OLED 表示には [tinyfont](https://github.com/tinygo-org/tinyfont) の `proggy` フォント（ProggyTinySZ, Tristan Grimmer, MIT License）を使っている
