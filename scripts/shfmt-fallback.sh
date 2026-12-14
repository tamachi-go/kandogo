#!/bin/sh
# Usage: shfmt-fallback.sh
#
# ユーザーの設定ディレクトリの shfmt/editorconfig（フォールバック）で、.editorconfig を使った shfmt の結果が変わらないかを確かめる
#   - shfmt の読むプロパティを 1 つずつ既定と違う値にしたフォールバックを置き、置かないときと出力・終了ステータスが同じかを見る
#     まとめて置くと minify などがほかのプロパティの差を覆い隠すので 1 つずつ置く
#   - scripts/*.sh には行をまたぐ && や揃えの空白などがなく、プロパティが抜けても差が出ないことがあるので、全部のプロパティが効く試験用のスクリプトにかける
#   - フォールバックを置かないときの結果を root = true だけの .editorconfig（shfmt の既定）と比べ、.editorconfig の値が既定と違えば落とす
#   - 同じフォールバックで root = true だけの .editorconfig だと差が出ることも見て、試験用のスクリプトがそのプロパティを試せているか、フォールバックが読まれているかを確かめる
#   - フォールバックは macOS（HOME の Library/Application Support）と Linux（XDG_CONFIG_HOME）の両方に置く
#     XDG_CONFIG_HOME が相対パスだと shfmt は黙って読まないので、mktemp の絶対パスを渡す
#   - HOME を差し替えるので、mise の shim から流すと差し替えた HOME で mise が動く
#     mise trust の記録は HOME の下にあるのでふつうは not trusted のエラーで終わるが、MISE_TRUSTED_CONFIG_PATHS など HOME の外から信頼させていると一時ディレクトリにツールを入れ直す
#     HOME を差し替える前に shim（mise 本体への symlink）なら止めるので、mise exec -- か make shfmt-fallback で、shfmt の実体を PATH に入れて流す
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
[ -f "$root/scripts/shfmt-fallback.sh" ] || {
	echo "$0 の 1 つ上がリポジトリ直下ではありません。リポジトリの scripts/ から流してください。" >&2
	exit 2
}

shfmt_path=$(command -v shfmt) || {
	echo "shfmt が見つかりません。make shfmt-fallback か mise exec -- ./scripts/shfmt-fallback.sh で流してください。" >&2
	exit 2
}

# mise の shim は mise 本体への symlink なので、symlink をたどって名前が mise のものがあれば shim とみなす
# 循環した symlink で回り続けないよう 40 段で打ち切る
# readlink がなければたどらず、下の版の確認に任せる（HOME の外から信頼させていると、そこでも止まらない）
link=$shfmt_path
hops=0
while :; do
	case ${link##*/} in
	mise)
		echo "shfmt が mise の shim です（${shfmt_path}）。HOME を差し替えると、MISE_TRUSTED_CONFIG_PATHS など HOME の外から mise.toml を信頼させているときは mise が一時ディレクトリにツールを入れ直すので、make shfmt-fallback か mise exec -- ./scripts/shfmt-fallback.sh で流してください。" >&2
		exit 2
		;;
	esac
	command -v readlink >/dev/null && [ -L "$link" ] && [ "$hops" -lt 40 ] || break
	target=$(readlink -- "$link")
	case $target in
	/*) link=$target ;;
	*) link=${link%/*}/$target ;;
	esac
	hops=$((hops + 1))
done

# dash は EXIT の trap をシグナルでは動かさないので、シグナルでも exit を通して一時ディレクトリを消す
tmp=
trap '[ -z "${tmp:-}" ] || rm -rf "$tmp"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
tmp=$(mktemp -d)
mkdir "$tmp/none"

if ! version=$(HOME=$tmp/none XDG_CONFIG_HOME=$tmp/none/xdg shfmt --version 2>&1) || [ -z "$version" ]; then
	echo "HOME を差し替えると shfmt が動きません。make shfmt-fallback か mise exec -- ./scripts/shfmt-fallback.sh で流してください。" >&2
	printf '%s\n' "$version" >&2
	exit 2
fi

# make_project <ディレクトリ> <.editorconfig>: 試験用のスクリプトを置いたプロジェクトを作る
make_project() {
	mkdir -p "$1/sub"
	cp "$2" "$1/.editorconfig"
	cat >"$1/sub/probe.sh" <<'PROBE'
#!/bin/sh
f() {
	echo  a   b >/dev/null
}
if true &&
	false; then
	echo $((${n} + 1))
fi
for x in a b; do
	echo "$x" |
		cat
done
case $1 in
a) echo a ;;
esac
PROBE
	cat >"$1/sub/dialect.sh" <<'PROBE'
#!/bin/sh
[[ -n $1 ]]
PROBE
	cat >"$1/sub/dialect-bash.sh" <<'PROBE'
#!/bin/bash
[[ -n $1 ]]
PROBE
}

printf 'root = true\n' >"$tmp/bare.editorconfig"
make_project "$tmp/repo" "$root/.editorconfig"
make_project "$tmp/bare" "$tmp/bare.editorconfig"

# run <プロジェクト> <フォールバックの置き場所>: Makefile と同じくファイルを名指しする呼び方と、ディレクトリを渡す呼び方で流す
run() {
	(
		cd "$1"
		for args in '-d sub/probe.sh' '-d sub/dialect.sh' '-d sub/dialect-bash.sh' '-f .'; do
			# shellcheck disable=SC2086 # args はオプションとファイル名に分けて渡す
			HOME=$2 XDG_CONFIG_HOME=$2/xdg shfmt $args 2>&1 || echo "exit $?"
		done
	)
}

want_repo=$(run "$tmp/repo" "$tmp/none")
want_bare=$(run "$tmp/bare" "$tmp/none")

case $want_repo$want_bare in
*panic*)
	echo "shfmt が panic しました。.editorconfig の値（language_dialect = auto など）を見直してください。" >&2
	printf '%s\n' "$want_repo" >&2
	exit 1
	;;
esac

status=0
if [ "$want_repo" != "$want_bare" ]; then
	echo ".editorconfig の値が shfmt の既定と違います。[*] と [*.sh] の値を既定に戻してください（shfmt を上げたなら、既定が変わっていないかも見てください）。" >&2
	status=1
fi

total=0
unread=0
unread_msgs=
while IFS= read -r prop; do
	total=$((total + 1))
	home=$tmp/home$total
	mkdir -p "$home/Library/Application Support/shfmt" "$home/xdg/shfmt"
	printf '[*]\n%s\n' "$prop" >"$home/xdg/shfmt/editorconfig"
	cp "$home/xdg/shfmt/editorconfig" "$home/Library/Application Support/shfmt/editorconfig"
	if [ "$(run "$tmp/bare" "$home")" = "$want_bare" ]; then
		unread=$((unread + 1))
		unread_msgs="$unread_msgs$prop: root = true だけの .editorconfig でも差が出ません。試験用のスクリプトがこのプロパティを試せているか、shfmt が読まなくなった名前や既定と同じ値になっていないかを見てください。
"
	fi
	if [ "$(run "$tmp/repo" "$home")" != "$want_repo" ]; then
		echo "$prop: フォールバックで結果が変わります。.editorconfig に新しい名前のプロパティを既定と同じ値で書いてください。" >&2
		status=1
	fi
done <<'PROPS'
language_dialect = bash
shell_variant = bash
indent_style = space
binary_next_line = true
case_indent = true
switch_case_indent = true
space_redirects = true
keep_padding = true
function_next_line = true
block_next_line = true
simplify = true
minify = true
ignore = true
PROPS

if [ "$unread" = "$total" ]; then
	echo "どのフォールバックでも差が出ず、フォールバックが読まれていません（shfmt が 3.15.0 より古いか、Linux で TMPDIR が相対パスです）。" >&2
	status=1
elif [ "$unread" -gt 0 ]; then
	printf '%s' "$unread_msgs" >&2
	status=1
fi

if [ "$status" = 0 ]; then
	echo "shfmt のフォールバックで結果が変わるプロパティはありません。"
fi
exit "$status"
