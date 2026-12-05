# kandogo

TinyGoで熱燗をつける湯煎マシン（燗銅壺）<br>
XIAO RP2040 で、酒温と水温を測りながらヒーターを制御する個人開発プロジェクト

## 必要なもの

- macOS または Linux と [mise](https://mise.jdx.dev/)（ツールはすべて mise で入れる）
  - Linux では `curl https://mise.run | sh` などで入れる（[mise の導入方法](https://mise.jdx.dev/getting-started.html)）
- 初回の `make setup` では、mise が `mise.toml` を信頼するか聞くので確かめて許可する（`mise trust`）
- Linux では picotool の udev ルールと libusb-1.0 も要る（[docs/development.md](docs/development.md#ビルドと書き込み)）
- `make log` には perl と lsof も要る（macOS には入っている）
- Seeed XIAO RP2040 と USB ケーブル
  - 本体を組むときの部品と配線は [docs/hardware.md](docs/hardware.md)

## 最短の手順

```sh
brew install mise      # 未導入の場合
make setup             # ツールのインストールと Git フックの設定
make build APP=blink   # build/blink.uf2 を生成
make flash APP=blink   # ビルドして XIAO RP2040 に書き込む（まずは LED の点滅で確かめる）

make flash APP=thermo  # プローブの ROM コードを読み、cmd/kandogo/probes.go に合わせる（docs/hardware.md）
make flash APP=kandogo # 本体のファームウェアを書き込む
make log               # 本体のシリアルの出力を PC の時刻つきで logs/ に記録する
```

- 初回（工場出荷時のファームウェア）は BOOTSEL モードにしてから `make flash` する
  - B ボタンを押したまま R ボタンを押して離し、B を離す
- `make flash APP=kandogo` の前に、`cmd/kandogo/probes.go` のプローブの ROM コードを自分のプローブに合わせる（手順は [docs/hardware.md](docs/hardware.md#プローブの-rom-コード)）
  - 作者のプローブの ROM コードのままだと、プローブが読めずに異常として止まる
- `APP` に指定できるプログラムと書き込みの注意は [docs/development.md](docs/development.md#ビルドと書き込み)
  - `heatercheck` は本体（ヒーターつき）には書き込まない
- ログの形式と解析は [docs/logging.md](docs/logging.md)

## ドキュメント

| ファイル                                                 | 内容                                                                  |
| -------------------------------------------------------- | --------------------------------------------------------------------- |
| [docs/hardware.md](docs/hardware.md)                     | 部品・配線・ピン割り当て・電源                                        |
| [docs/control.md](docs/control.md)                       | 燗のプリセット・制御方針・安全の仕組みと限界                          |
| [docs/development.md](docs/development.md)               | 開発環境・ツールの版・make のターゲット・lint とフック・PR とコミット |
| [docs/conventions.md](docs/conventions.md)               | コーディング規約                                                      |
| [docs/logging.md](docs/logging.md)                       | `make log` の使い方・ログの形式・解析の例                             |
| [docs/review-checklist.md](docs/review-checklist.md)     | 点検の項目                                                            |
| [docs/dependency-updates.md](docs/dependency-updates.md) | 依存の更新の PR の確かめ方                                            |

## 使用しているフォント

- `cmd/display` と `cmd/kandogo` の OLED 表示には [tinyfont](https://github.com/tinygo-org/tinyfont) の `proggy` フォント（ProggyTinySZ, Tristan Grimmer, MIT License）を使っている
