#!/bin/sh
# Usage: flash.sh <uf2>
#
# 別のボードに書き込まないよう、書き込み先を次のように1台に決められたときだけ書き込む
#   - 動作中の TinyGo ボードは Raspberry Pi の USB VID (2E8A) のシリアルポートとして見える（make の PORT=<ポート>、直接呼ぶときは BOARD_PORT で指定も可）
#   - ポートが1つ: BOOTSEL のボードが他にないことを確かめてから 1200 baud で開いて BOOTSEL に切り替え、
#     現れた1台に書き込む（TinyGo の USB シリアルにはシリアル番号がなく picotool --ser では紐付けられないため）
#   - ポートが複数: どれか決められないので中止する
#   - ポートなし: 手動で BOOTSEL にした1台に書き込む
# picotool load -f は TinyGo にリセット用 USB インターフェースがないため使えず、1200 baud で切り替えている
# picotool は BOOTSEL のボードが複数あると書き込みを拒否するので、確認後に別のボードが現れても誤書き込みしない
set -eu

uf2=$1
bb_hint="B を押したまま R を押して離し、B を離してから再実行してください。"

# なければ bootsel_count が「BOOTSEL のボードなし」と区別できず、動作中のボードを BOOTSEL に落としてしまうので先に止める
if ! command -v picotool >/dev/null 2>&1; then
	echo "picotool が見つかりません。make setup で入れてから make flash で書き込んでください（scripts/flash.sh を直接呼ぶときは mise exec -- ./scripts/flash.sh <uf2>）。" >&2
	exit 1
fi

# BOOTSEL モードのボード数を count に 0 / 1 / many で入れる
# 数えられないとき（権限がない・libusb の失敗など）は error を入れ、picotool の出力を out・終了コードを status に残す
# picotool info は複数台でも成功し、見出しに "Multiple RP-series devices" を出すだけなので文言で数える
# BOOTSEL のボードがないときは ERROR_NO_DEVICE（-7）で終わるので終了コードは 249 になり、"No accessible RP-series devices" を出す
# 開けない RP-series のボード（Linux で udev ルールがないなど）があっても同じく 249 で、"but picotool was unable to connect" を足すだけなので文言で分ける
# 開けないのが動作中のボード（USB シリアル）でも失敗とするのは、BOOTSEL に切り替えたあとも開けないことが多く、書き込めないまま BOOTSEL に残すのを避けるため
# 出力は 80 桁で折り返されるので、改行を空白にしてから探す
bootsel_count() {
	status=0
	out=$(picotool info 2>&1) || status=$?
	flat=$(printf '%s\n' "$out" | tr '\n' ' ' | tr -s ' ')
	count=error
	if [ "$status" = 0 ]; then
		case $flat in
		*"Multiple RP-series devices"*) count=many ;;
		*) count=1 ;;
		esac
	elif [ "$status" = 249 ]; then
		case $flat in
		*"but picotool was unable to connect"*) ;;
		*"No accessible RP-series devices in BOOTSEL mode were found"*) count=0 ;;
		esac
	fi
}

# picotool_failed <ボードの状態と次の手>: bootsel_count が数えられなかったときに、picotool の出力と原因を出して止める
picotool_failed() {
	printf '%s\n' "$out" >&2
	udev_hint=
	if [ "$(uname -s)" = Linux ]; then
		udev_hint="Linux では picotool の udev ルールが要ります（docs/development.md の「ビルドと書き込み」）。"
	fi
	echo "picotool info が失敗したため（終了コード ${status}）、BOOTSEL モードのボードを確かめられません。${udev_hint}${1}" >&2
	exit 1
}

# 失敗（ポートが複数など）は port.sh がエラーを出すので、そのまま止まる
port=$("$(dirname "$0")/port.sh")

if [ -n "$port" ]; then
	bootsel_count
	case $count in
	0) ;;
	error) picotool_failed "ボードには何もしていません。原因を直してから再実行してください。" ;;
	*)
		echo "$port とは別に BOOTSEL モードのボードがあり、書き込み先を特定できません。そのボードを外してから再実行してください。" >&2
		exit 1
		;;
	esac
	stty -F "$port" 1200 2>/dev/null || stty -f "$port" 1200 2>/dev/null || {
		echo "$port を 1200 baud で開けません（権限など）。$bb_hint" >&2
		exit 1
	}
	# 切り替わる途中の一時的な失敗で止めないよう、ここでは数えられなくても待ち、最後の確認で判断する
	for _ in $(seq 20); do
		bootsel_count
		case $count in
		1 | many) break ;;
		esac
		sleep 0.25
	done
fi

bootsel_count
case $count in
1) ;;
many)
	echo "BOOTSEL モードのボードが複数あります。書き込むボード以外を外してから再実行してください。" >&2
	exit 1
	;;
error)
	if [ -n "$port" ]; then
		picotool_failed "ボードは BOOTSEL モードに切り替わっていることがあります。原因を直し、ほかの Raspberry Pi のボードを外してから、PORT（scripts を直接呼ぶときは BOARD_PORT）を付けずに再実行すると、BOOTSEL モードのまま書き込めます（書き込まずに戻すには R を押してください）。"
	fi
	picotool_failed "原因を直してから再実行してください。"
	;;
*)
	echo "BOOTSEL モードのボードが見つかりません。$bb_hint" >&2
	exit 1
	;;
esac

picotool load -v -x "$uf2"
