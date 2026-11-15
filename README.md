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
make flash APP=blink   # XIAO RP2040 に書き込む
make monitor           # シリアルモニタ
```

`make flash` で書き込めないときは、BOOT ボタンを押しながら USB を接続して UF2 モード（`RPI-RP2` ドライブ）にしてから再実行する。`build/*.uf2` をそのドライブへコピーしてもよい。

## 構成

- `cmd/<name>`: 動作確認用プログラムとファームウェア（TinyGo でビルド）
- `internal/...`: 用途ごとのパッケージ。`machine` に依存しないものはホストで `go test`、依存するものは TinyGo 向けに lint する
- `tools/tinygo-packages-driver`: `make lint` で TinyGo 向けコードを golangci-lint にかけるための補助ツール
