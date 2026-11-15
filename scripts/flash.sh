#!/bin/sh
# Usage: flash.sh <uf2>
#
# 別のボードに書き込まないよう、書き込み先を次のように1台に決められたときだけ書き込む。
#   - 動作中の TinyGo ボードは Raspberry Pi の USB VID (2E8A) のシリアルポートとして見える（PORT で指定も可）
#   - ポートが1つ: BOOTSEL のボードが他にないことを確かめてから 1200 baud で開いて BOOTSEL に切り替え、
#     現れた1台に書き込む。TinyGo の USB シリアルにはシリアル番号がなく picotool --ser では紐付けられないため
#   - ポートが複数: どれか決められないので中止する
#   - ポートなし: 手動で BOOTSEL にした1台に書き込む
# picotool load -f は TinyGo にリセット用 USB インターフェースがないため使えず、1200 baud で切り替えている。
# picotool は BOOTSEL のボードが複数あると書き込みを拒否するので、確認後に別のボードが現れても誤書き込みしない。
set -eu

uf2=$1
bb_hint="B を押したまま R を押して離し、B を離してから再実行してください。"

# BOOTSEL モードのボード数を 0 / 1 / many で返す。
# picotool info は複数台でも成功し、見出しに "Multiple RP-series devices" を出すだけなので文言で数える。
bootsel_count() {
	if ! out=$(picotool info 2>&1); then
		echo 0
	elif echo "$out" | grep -q "Multiple RP-series devices"; then
		echo many
	else
		echo 1
	fi
}

if [ "${PORT+set}" = set ]; then
	port=$PORT
else
	# パイプラインにすると tinygo ports の失敗が「ボードなし」に化けて、BOOTSEL の別ボードに書き込み得る。
	if ! list=$(tinygo ports); then
		echo "tinygo ports が失敗したため書き込み先を特定できません。PORT=<ポート> で指定してください。" >&2
		exit 1
	fi
	ports=$(echo "$list" | awk '$2 ~ /^2E8A:/ { print $1 }')
	if [ "$(echo "$ports" | grep -c .)" -gt 1 ]; then
		echo "Raspberry Pi のシリアルポートが複数あります。PORT=<ポート> で指定してください:" $ports >&2
		exit 1
	fi
	port=$ports
fi

if [ -n "$port" ]; then
	if [ "$(bootsel_count)" != 0 ]; then
		echo "$port とは別に BOOTSEL モードのボードがあり、書き込み先を特定できません。そのボードを外してから再実行してください。" >&2
		exit 1
	fi
	stty -F "$port" 1200 2>/dev/null || stty -f "$port" 1200 2>/dev/null || {
		echo "$port を 1200 baud で開けません（権限など）。$bb_hint" >&2
		exit 1
	}
	for _ in $(seq 20); do
		[ "$(bootsel_count)" != 0 ] && break
		sleep 0.25
	done
fi

case $(bootsel_count) in
1) ;;
many)
	echo "BOOTSEL モードのボードが複数あります。書き込むボード以外を外してから再実行してください。" >&2
	exit 1
	;;
*)
	echo "BOOTSEL モードのボードが見つかりません。$bb_hint" >&2
	exit 1
	;;
esac

picotool load -v -x "$uf2"
