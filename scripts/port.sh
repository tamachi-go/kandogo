#!/bin/sh
# Usage: port.sh
#
# 動作中の TinyGo ボードのシリアルポートを1つ出す（flash.sh と log.sh で共通）
#   - PORT が設定されていればそれをそのまま出す
#   - TinyGo ボードは Raspberry Pi の USB VID (2E8A) のシリアルポートとして見える
#   - 見つからなければ何も出さずに成功する（flash.sh は手動で BOOTSEL にしたボードに書き込むため）
#   - 複数あれば別のボードを触らないよう失敗する
set -eu

if [ "${PORT+set}" = set ]; then
	echo "$PORT"
	exit 0
fi

# パイプラインにすると tinygo ports の失敗が「ボードなし」に化けて、flash.sh が BOOTSEL の別ボードに書き込み得る
if ! list=$(tinygo ports); then
	echo "tinygo ports が失敗したためポートを特定できません。PORT=<ポート> で指定してください。" >&2
	exit 1
fi
ports=$(echo "$list" | awk '$2 ~ /^2E8A:/ { print $1 }')
if [ "$(echo "$ports" | grep -c .)" -gt 1 ]; then
	echo "Raspberry Pi のシリアルポートが複数あります。PORT=<ポート> で指定してください: $(echo "$ports" | paste -sd ' ' -)" >&2
	exit 1
fi
echo "$ports"
