# kandogo

TinyGoで熱燗をつける湯煎マシン（燗銅壺）

## 開発環境

ツールのバージョンは [mise](https://mise.jdx.dev/) で固定している（`mise.toml`）。ダウンロード元とチェックサムは `mise.lock` に固定しているので、ツールを上げたら `mise lock` で `mise.lock` も更新する（mise は CI の mise-action の `version` 以上で。cspell は `tools/_cspell` の `package-lock.json`）。Docker は使わない（macOS の Docker からは USB に書き込めないため）。

```sh
brew install mise   # 未導入の場合
make setup          # go / tinygo / golangci-lint / lefthook / node / shellcheck / shfmt / actionlint を入れ、Git フックを設定
make help           # コマンド一覧
```

## ビルドと書き込み

```sh
make build APP=blink   # build/blink.uf2 を生成
make build-all         # cmd/ 以下のすべてをビルドする（CI と同じ）
make flash APP=blink   # ビルドして picotool で XIAO RP2040 に書き込む
make monitor           # シリアルモニタ
make log               # シリアルの出力を PC の時刻つきで logs/ に記録する（下の「ログを取る」）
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
| `heatercheck` | D0 のヒーター出力を周期2秒の時間比例制御で ON/OFF し、出力率を 25% 刻みで変える（LED のダミー負荷で確認）。温度を見ないので本体（ヒーターつき）には書き込まない。約72秒で D0 を Low にして止まる |
| `kandogo`     | 本体。エンコーダーで燗を選び、ボタンで加熱開始、加熱中は経過時間と目標に届くまでの残り時間の見込みを表示、到達でブザーと LED、長押しで中止、保温中の短押しで保温の時間を延長。D0 を周期2秒の時間比例で制御し、異常で停止（ボタンで確認）。調整用に、温度を測るたびの状態を `log,` で始まる CSV 行でシリアルに出す |

- `encoder` で時計回りに回して位置が減るときは、`cmd/encoder` の A 相と B 相のピンを入れ替える
- `encoder` のクリック位置の A/B の状態（`cmd/encoder` の `detentPhase`）は実機で hh と確認済み。違うと向きを変えた直後の 1 クリックがずれる
- 初回（工場出荷時のファームウェア）は BOOTSEL モードにしてから `make flash` する。B ボタンを押したまま R ボタンを押して離し、B を離す
- 2回目以降は TinyGo のプログラムが動いていれば `make flash` だけでよい（USB シリアルを 1200 baud で開いて BOOTSEL に切り替える）。失敗したら上の B+R をしてから再実行する
- 誤書き込みを防ぐため、書き込み先のボードを1台に決められないとき（Raspberry Pi のボードが複数つながっているなど）は中止する。`make flash PORT=<シリアルポート>` で指定できる
- Linux では picotool の udev ルールと libusb-1.0 が必要（ないと BOOTSEL でもデバイスが見つからない）
- macOS では `RPI-RP2` ドライブがマウントされないことがあるが、picotool は USB で直接書き込むので問題ない

## ログを取る

`kandogo` が温度を測るたびにシリアルへ出す `log,` の CSV 行を、PC の時刻を付けてファイルに記録する。

```sh
make log                 # logs/2026-12-06T13-05-12.log に記録（Ctrl+C で終わる）
make log NAME=tobikiri   # logs/2026-12-06T13-05-12-tobikiri.log
make log PORT=/dev/cu.usbmodem1101   # ポートを指定する
```

- 各行は「PC の時刻（ミリ秒までのローカル時刻）、空白1つ、シリアルの1行そのまま」。行末の `\r` は落とす

  ```text
  2026-12-06T13:05:12.101 # connected /dev/cu.usbmodem1101
  2026-12-06T13:05:12.345 log,t_s,state,target,water,sake,water_target,duty,on,stop
  2026-12-06T13:05:13.351 log,83.4,heating,50.0,58.6,41.3,56.5,1000,1,
  2026-12-06T13:20:41.002 # disconnected
  2026-12-06T13:20:43.517 # reconnected /dev/cu.usbmodem1101
  2026-12-06T13:20:44.120 log,1.5,selecting,50.0,61.2,49.8,,0,0,
  ```

- ボードが再起動する（ウォッチドッグ・リセットなど）と USB ごとつなぎ直しになるので、ポートがまた現れるまで待って同じファイルに追記し続ける。USB を抜いても待ち続け、終わるのは Ctrl+C だけ
  - つなぎ直しの前後に `# disconnected` と `# reconnected <ポート>` の行を残す（`#` の行は `grep ' log,'` には混ざらない）。記録する側（perl）が途中で異常終了したときは `# recorder exited <終了コード>` を残して開き直す（記録したファイルは消さない）。ディスクがいっぱいなどで記録に書けないときは、つなぎ直しても書けないので止める
  - ポートの名前が変わってもよいよう、開き直すときは探し直す（`PORT` を指定したときはそのポートを待つ）。Raspberry Pi のポートが複数ある・ほかのプログラムが開いているときは、一度知らせてから待ち続ける
  - 再起動の直後、開き直すまで（約1秒）の出力は取れない。起動時に1回だけ出る見出しの行も、たいてい取れない
- ボードの `t_s` は再起動で 0 に戻るので、前後関係は PC の時刻で見る
- 時刻が付いた CSV にするには `grep ' log,' logs/<ファイル>.log | sed 's/ /,/'`（1列目が PC の時刻になる。見出しの行の1列目も時刻なので、読み込むときに列名を付け直す）。元のシリアルの出力だけに戻すには `cut -d ' ' -f 2-`
- ポートは `make flash` と同じ方法で探し、始めるときに1台に決められないときは中止する。ほかのプログラム（`make monitor` や `cat` など）がポートを開いているときも、行を取り合って両方の記録が欠けるので中止する（`lsof` で確かめるので、`lsof` がなければ始めない）
- 記録中は `caffeinate -i` で PC をスリープさせない（読み取りが止まるとボードの送信が詰まり、ウォッチドッグで再起動するため）。ノートの蓋を閉じるとスリープするので開けたままにする
- 画面には記録中のファイル名と、つなぎ直しの知らせだけを出す。見ながら取るときは別の端末で `tail -f logs/<ファイル>.log`（端末への出力が止まると読み取りも止まるので、記録とは分けている）
- 同じ名前のファイルがあれば上書きせずに中止する。`NAME` はコマンドラインで指定したものだけを使う（環境変数の `NAME` は拾わない）。`logs/` は Git で管理しない

## 構成

- `cmd/<name>`: 動作確認用プログラムとファームウェア（TinyGo でビルド）
- `internal/...`: 用途ごとのパッケージ。`machine` に依存しないものはホストで `go test`、依存するものは TinyGo 向けに lint する
- `scripts/`: Makefile から呼ぶスクリプト。`flash.sh` は書き込み先を1台に決められたときだけ BOOTSEL に切り替えて書き込み、`log.sh` はシリアルの出力を PC の時刻つきで `logs/` に記録し、`port.sh` は両方で使うボードのシリアルポートを探し、`packages.sh` はパッケージを TinyGo 向けとホスト向けに分けて出す
- `tools/tinygo-packages-driver`: `make lint` で TinyGo 向けコードを golangci-lint にかけるための補助ツール
- `tools/doccheck`: `make lint` で CLAUDE.md のコメントの規約（doc コメントの書き出し・行末の句点・数字と ℃ の間の空白）を確かめるツール

## 使用しているフォント

- `cmd/display` と `cmd/kandogo` の OLED 表示には [tinyfont](https://github.com/tinygo-org/tinyfont) の `proggy` フォント（ProggyTinySZ, Tristan Grimmer, MIT License）を使っている
