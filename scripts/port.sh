#!/bin/sh
# Usage: port.sh
#
# 動作中の TinyGo ボードのシリアルポートを1つ出す（flash.sh と log.sh で共通）
#   - BOARD_PORT が設定されていればそれをそのまま出す（make の PORT=<ポート> はこの名前で渡る）
#     環境変数の PORT は Web の開発環境などで別の用途に使われるので見ない
#     空なら指定の誤りとして失敗する（ポートなしとして扱うと、flash.sh が動作中のボードを確かめずに BOOTSEL の別のボードへ書き込み得るため）
#     使うときは標準エラーに知らせる（環境に残った BOARD_PORT が黙って効かないように）
#   - TinyGo ボードは Raspberry Pi の USB VID (2E8A) のシリアルポートとして見える
#   - 見つからなければ何も出さずに成功する（flash.sh は手動で BOOTSEL にしたボードに書き込むため）
#   - 複数あれば別のボードを触らないよう失敗する
set -eu

if [ "${BOARD_PORT+set}" = set ]; then
	if [ -z "$BOARD_PORT" ]; then
		echo "ポートの指定（PORT / BOARD_PORT）が空です。PORT=<ポート>（scripts を直接呼ぶときは BOARD_PORT=<ポート>）で指定するか、指定せずに自動で探させてください。" >&2
		exit 1
	fi
	echo "指定されたポート（PORT / BOARD_PORT）を使います: $BOARD_PORT" >&2
	echo "$BOARD_PORT"
	exit 0
fi

# パイプラインにすると tinygo ports の失敗が「ボードなし」に化けて、flash.sh が BOOTSEL の別ボードに書き込み得る
if ! list=$(tinygo ports); then
	echo "tinygo ports が失敗したためポートを特定できません。PORT=<ポート>（scripts を直接呼ぶときは BOARD_PORT=<ポート>）で指定してください。" >&2
	exit 1
fi
ports=$(echo "$list" | awk '$2 ~ /^2E8A:/ { print $1 }')
if [ "$(echo "$ports" | grep -c .)" -gt 1 ]; then
	echo "Raspberry Pi のシリアルポートが複数あります。PORT=<ポート>（scripts を直接呼ぶときは BOARD_PORT=<ポート>）で指定してください: $(echo "$ports" | paste -sd ' ' -)" >&2
	exit 1
fi
echo "$ports"
