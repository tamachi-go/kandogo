#!/bin/sh
# Usage: log.sh
#
# ボードのシリアル出力を、各行の先頭に PC の時刻を付けて logs/<日時>[-<NAME>].log に記録する（Ctrl+C か USB を抜くと終わる）
#   - ポートの決め方は port.sh と同じ（PORT で指定も可）。見つからないときは記録するものがないので中止する
#   - 行の形式は「<PC の時刻> <シリアルの1行そのまま>」。時刻はミリ秒までのローカル時刻（例 2026-12-06T13:05:12.345）
#     ボードの t_s は再起動で 0 に戻るので、前後関係は PC の時刻で見る
#   - 記録中は caffeinate -i で PC をスリープさせない（読み取りが止まるとボードの送信が詰まり、ウォッチドッグで再起動するため）
#   - 画面には流さない。端末への出力が止まる（スクロールの一時停止など）と読み取りも止まり、同じ詰まりが起き得るため
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
baud=115200

name=${NAME-}
case $name in
*[!A-Za-z0-9_-]*)
	echo "NAME には英数字・-・_ だけを使ってください: $name" >&2
	exit 1
	;;
esac

port=$("$root/scripts/port.sh")
if [ -z "$port" ]; then
	echo "ボードのシリアルポートが見つかりません。つないでから再実行するか、PORT=<ポート> で指定してください。" >&2
	exit 1
fi

# macOS のシリアルポートは複数のプログラムで同時に開けてしまい、行を取り合って両方の記録が欠けるので、先に確かめる
if command -v lsof >/dev/null 2>&1 && holders=$(lsof -t "$port" 2>/dev/null); then
	echo "$port はほかのプログラムが開いています（PID: $(echo "$holders" | paste -sd ' ' -)）。閉じてから再実行してください。" >&2
	exit 1
fi

if [ ! -r "$port" ]; then
	echo "$port を開けません（抜けている・権限がないなど）。" >&2
	exit 1
fi
# 開いたまま設定して読む（stty -f で開いて閉じると、最後に閉じたときに設定が戻ることがあり \r が改行になる）
exec 3<"$port"
if ! stty "$baud" raw -echo <&3; then
	echo "$port の設定を変えられません。" >&2
	exit 1
fi

mkdir -p "$root/logs"
file=logs/$(date +%Y-%m-%dT%H-%M-%S)${name:+-$name}.log
# 同じ秒に2回始めても前の記録を上書きしない
set -C
if ! { : >"$root/$file"; } 2>/dev/null; then
	echo "$file がすでにあります。少し待ってから再実行してください。" >&2
	exit 1
fi
set +C

echo "記録中: ${file}（${port}、Ctrl+C で終了。見るには別の端末で tail -f ${file}）"
# Ctrl+C や USB を抜いたとき（SIGHUP）にも、どこに記録したかを最後に出す
trap 'echo "記録を終えました: $file"' EXIT
trap 'exit 130' INT
trap 'exit 129' HUP
trap 'exit 143' TERM

# caffeinate は macOS にしかないので、なければ付けずに動かす
if command -v caffeinate >/dev/null 2>&1; then
	set -- caffeinate -i
else
	set --
fi

# 行ごとに時刻を付けてすぐ書き出す（$| = 1）。TinyGo は改行に \r\n を出すので \r を落とす
# shellcheck disable=SC2016 # perl のコードなのでシェルに展開させない
"$@" perl -e '
	use POSIX qw(strftime);
	use Time::HiRes qw(time);
	$| = 1;
	while (my $line = <STDIN>) {
		$line =~ s/\r?\n\z//;
		my $now = time;
		printf "%s.%03d %s\n", strftime("%Y-%m-%dT%H:%M:%S", localtime $now), ($now - int $now) * 1000, $line;
	}
' <&3 3<&- >>"$root/$file"
