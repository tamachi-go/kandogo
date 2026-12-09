#!/bin/sh
# Usage: log.sh
#
# ボードのシリアル出力を、各行の先頭に PC の時刻を付けて logs/<日時>[-<LOG_NAME>].log に記録する（Ctrl+C で終わる）
#   - ポートの決め方は port.sh と同じ（make の PORT=<ポート>、直接呼ぶときは BOARD_PORT で指定も可）
#     始めるときに見つからなければ中止する
#   - 行の形式は「<PC の時刻> <シリアルの1行そのまま>」
#     時刻はミリ秒までのローカル時刻（例 2026-12-06T13:05:12.345）
#     ボードの t（起動からの秒）は再起動で 0 に戻るので、前後関係は PC の時刻で見る
#   - ボードが再起動すると USB ごとつなぎ直しになりポートが一度消えるので、また現れるまで待って同じファイルに追記し続ける
#     ウォッチドッグなどによる再起動こそ記録に残したいため
#     前後に「<時刻> # disconnected」「<時刻> # reconnected <ポート>」の行を残す
#   - 記録中は caffeinate -i で PC をスリープさせない（スリープでホストが受け取らなくなるとボードの送信が詰まり、ウォッチドッグで再起動するため）
#   - 画面には流さない
#     端末への出力が止まる（スクロールの一時停止など）と読み取りも止まり、記録が止まり、Linux ではボードの送信も詰まりうるため
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
baud=115200
# つなぎ直しを待つあいだにポートを探す間隔（秒）
reconnect_poll=1

# 書き込みに失敗した（ディスクがいっぱいなど）ときの perl の終了コード（BSD の慣例で入出力エラーを表す 74）
# 読み続けてもデータを捨てるだけなので、このときはつなぎ直さずに止める
write_failed_status=74

# 引数の印の行を出してから、標準入力の各行に時刻を付けてすぐ書き出す（$| = 1）
# TinyGo は改行に \r\n を出すので \r を落とす
# shellcheck disable=SC2016 # perl のコードなのでシェルに展開させない
stamp='
	use POSIX qw(strftime);
	use Time::HiRes qw(time);
	$| = 1;
	sub stamped {
		my $now = time;
		printf("%s.%03d %s\n", strftime("%Y-%m-%dT%H:%M:%S", localtime $now), ($now - int $now) * 1000, $_[0])
			or exit '"$write_failed_status"';
	}
	stamped($_) for @ARGV;
	while (my $line = <STDIN>) {
		$line =~ s/\r?\n\z//;
		stamped($line);
	}
'

name=${LOG_NAME-}
case $name in
*[!A-Za-z0-9_-]*)
	echo "NAME には英数字・-・_ だけを使ってください: $name" >&2
	exit 1
	;;
esac

# macOS のシリアルポートは複数のプログラムで同時に開けてしまい、行を取り合って両方の記録が欠けるので、開く前に lsof で確かめる
# 確かめられないまま黙って記録を始めないよう、lsof がなければ始めない（つなぎ直しを待つあいだもこの前提で lsof を使う）
if ! command -v lsof >/dev/null 2>&1; then
	echo "lsof がないので、ほかのプログラムがポートを使っていないか確かめられません。lsof を入れてから再実行してください。" >&2
	exit 1
fi

# held_by <ポート>: ポートを開いているプロセスの PID を空白区切りで holders に入れる
# lsof は誰も開いていないときも 1 で終わるので、「誰も開いていない」は 1 で何も出さなかったときだけとし、ほかは失敗とする
# -t では標準出力に PID だけを出すので、数字だけの行を PID、それ以外をエラーの文として分ける（-w で警告を黙らせる）
# 確かめられないときは 1 を返し、エラーの最初の行を lsof_err に入れる
# 見えるのは自分のユーザーのプロセスだけ（ほかのユーザーのプロセスが開いていても、誰も開いていないと同じに見える）
held_by() {
	lsof_status=0
	lsof_raw=$(lsof -w -t "$1" 2>&1) || lsof_status=$?
	# CR が混ざると PID の行に見えず、理由の文言も端末で上書きされるので落とす
	# 空かどうかは落とす前の出力で見る（CR だけの出力を「何も出さなかった」としないため）
	# LC_ALL=C は、ロケールに合わない不正なバイトで tr・grep が残りを捨てたり binary 扱いしたりしないため
	lsof_out=$(printf '%s\n' "$lsof_raw" | LC_ALL=C tr -d '\r')
	holders=$(printf '%s\n' "$lsof_out" | LC_ALL=C grep -E '^[0-9]+$' | paste -sd ' ' -)
	lsof_err=$(printf '%s\n' "$lsof_out" | LC_ALL=C grep -avE '^([0-9]+)?$' | head -n 1)
	case $lsof_status in
	0) [ -n "$holders" ] ;;
	1) [ -z "$lsof_raw" ] ;;
	*) false ;;
	esac || {
		lsof_err=${lsof_err:-"終了コード ${lsof_status}"}
		return 1
	}
}

# start_recording <印の行> <画面に出す知らせ>: port を開いて設定し、記録する perl をバックグラウンドで動かす（PID は child）
# 開いたまま stty する（stty -f で開いて閉じると、最後に閉じたときに設定が戻ることがあり \r が改行になる）
# 開けない・設定できないときは perl を動かさず、知らせも出さずに 0 以外で終わる
start_recording() {
	(
		exec 3>&2 2>/dev/null
		exec <"$port" || exit 1
		exec 2>&3 3>&-
		stty "$baud" raw -echo 2>/dev/null || exit 1
		echo "$2" >&2
		exec perl -e "$stamp" "$1"
	) >>"$root/$file" &
	child=$!
}

# mark <印の行>: 時刻を付けた印の行を記録に足す
mark() {
	perl -e "$stamp" "$1" </dev/null >>"$root/$file"
}

# write_failed: 記録に書けないので止める（つなぎ直しても書けないため）
# 記録したところまでのファイルは残す
write_failed() {
	echo "$file に書けません（ディスクがいっぱいなど）。記録を止めます。" >&2
	stop 1
}

# record <印の行> <画面に出す知らせ>: 記録して、ポートが消えるなどで perl が終わるまで待つ
# 記録が始まらなかった（開けない・設定できない）ときは 1 を返す
# 始まったかは、最初に印の行を書いてファイルが伸びたかで見る
# （perl の終了コードでは、開けなかったのか記録の途中で異常終了したのかを区別できないため）
record() {
	size_before=$(wc -c <"$root/$file" | tr -d ' ')
	start_recording "$1" "$2"
	status=0
	wait "$child" || status=$?
	child=
	# 書けないときは印の行も書けず、ファイルも伸びないので、開けなかったのと取り違えないよう先に見る
	[ "$status" != "$write_failed_status" ] || write_failed
	[ "$(wc -c <"$root/$file" | tr -d ' ')" != "$size_before" ] || return 1
	if [ "$status" != 0 ]; then
		mark "# recorder exited $status" || write_failed
		echo "記録が止まりました（終了コード ${status}）。開き直します。" >&2
	fi
}

port_missing() {
	reason=missing
	if [ -n "${BOARD_PORT-}" ]; then
		message="指定されたポート（PORT / BOARD_PORT）の $port が見つかりません。"
	else
		message="ボードのシリアルポートが見つかりません。"
	fi
}

# find_port [verbose]: 開いてよいポートを port に入れる
# 使えないときは 1 を返し、理由を reason（missing / ambiguous / held / lsof）と message に入れる
# verbose なら port.sh のエラー（複数あるときの候補のポートなど）をそのまま出す
# つなぎ直しを待つあいだは毎回出ないよう黙らせる
find_port() {
	if [ "${1-}" = verbose ]; then
		port_err=/dev/stderr
	else
		port_err=/dev/null
	fi
	if ! port=$("$root/scripts/port.sh" 2>"$port_err"); then
		reason=ambiguous
		message="ポートを1つに決められません（Raspberry Pi のポートが複数ある・tinygo ports が失敗したなど）。"
		return 1
	fi
	if [ -z "$port" ] || [ ! -e "$port" ]; then
		port_missing
		return 1
	fi
	if ! held_by "$port"; then
		# 確かめる間にポートが消えた（ボードの再起動など）ときは、見つからないのと同じに扱う
		if [ ! -e "$port" ]; then
			port_missing
			return 1
		fi
		reason=lsof
		message="lsof で $port をほかのプログラムが開いていないか確かめられません（${lsof_err}）。"
		return 1
	fi
	if [ -n "$holders" ]; then
		reason=held
		message="$port はほかのプログラムが開いています（PID: ${holders}）。"
		return 1
	fi
}

if ! find_port verbose; then
	# 決められないときは port.sh が理由（候補のポートなど）を出しているので重ねない
	[ "$reason" = ambiguous ] && exit 1
	if [ "$reason" = lsof ]; then
		echo "${message}lsof が動くことを確かめてから再実行してください。" >&2
		exit 1
	fi
	echo "${message}つなぐ・閉じるなどしてから再実行するか、PORT=<ポート>（scripts を直接呼ぶときは BOARD_PORT=<ポート>）で指定してください。" >&2
	exit 1
fi

mkdir -p "$root/logs"
file=logs/$(date +%Y-%m-%dT%H-%M-%S)${name:+-$name}.log
# 同じ秒に2回始めても前の記録を上書きしない
set -C
if ! create_err=$({ : >"$root/$file"; } 2>&1); then
	if [ -e "$root/$file" ]; then
		echo "$file がすでにあります。少し待ってから再実行してください。" >&2
	else
		echo "$file を作れません（logs/ に書き込めないなど）: $create_err" >&2
	fi
	exit 1
fi
set +C

child=
caffeinate_pid=
# 子はバックグラウンドで動かして wait し、止めるときに trap から kill する
# フォアグラウンドの子を待っている間は trap が動かず、シェルだけに送られたシグナルでは子が残るため
# （非対話のシェルではバックグラウンドの子は SIGINT を無視するので、Ctrl+C でもここで止める）
stop() {
	trap - INT HUP TERM
	for pid in $child $caffeinate_pid; do
		kill "$pid" 2>/dev/null || true
	done
	exit "$1"
}
trap 'stop 130' INT
trap 'stop 129' HUP
trap 'stop 143' TERM
trap 'echo "記録を終えました: $file"' EXIT

# caffeinate は macOS にしかないので、なければ付けずに動かす
# -w でこのシェルが終われば一緒に終わる
if command -v caffeinate >/dev/null 2>&1; then
	caffeinate -i -w $$ &
	caffeinate_pid=$!
fi

if ! record "# connected $port" "記録中: ${file}（${port}、Ctrl+C で終了。見るには別の端末で tail -f ${file}）"; then
	echo "$port を開いて設定できません（権限など）。" >&2
	# 記録が始まらず空のままのときだけ消す（中身のある記録は消さない）
	[ -s "$root/$file" ] || rm -f "$root/$file"
	trap - EXIT
	stop 1
fi

# ここに来るのはポートが消えたとき（ボードの再起動・USB を抜いたなど）か perl が止まったとき
# 止めるのは Ctrl+C だけ
while :; do
	mark "# disconnected" || write_failed
	echo "ポートが消えました（ボードの再起動など）。つなぎ直すのを待っています。USB を抜いたなら、24V が入ったままでは挿し直しても戻りません（docs/logging.md の「始める前に」）。" >&2

	# 決められない・使用中のときも、止めるとその後の記録が残らないので待ち続ける（同じ知らせは1回だけ出す）
	last_reason=
	while :; do
		sleep "$reconnect_poll"
		if ! find_port; then
			# 見つからないのはつなぎ直しを待っているいつもの状態なので知らせない
			if [ "$reason" != missing ] && [ "$reason" != "$last_reason" ]; then
				echo "${message}このまま待ちます（止めるには Ctrl+C、ポートは PORT=<ポート>（scripts を直接呼ぶときは BOARD_PORT=<ポート>）で指定できる）。" >&2
			fi
			last_reason=$reason
			continue
		fi
		# 開けなかったとき（現れた直後でまだ使えないなど）は待ち続ける
		record "# reconnected $port" "つなぎ直しました: $port" && break
	done
done
