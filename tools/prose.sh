#!/usr/bin/env bash
# Usage: PROSE_SHA=<40 桁の sha> tools/prose.sh [--staged | --all]
#
# 今いるリポジトリの日本語の Markdown を、tamachi-go/.github のコミット PROSE_SHA の tools/_textlint で検査する
# tamachi-go/.github の tools/prose.sh を変えずに写す。置き方と仕組みは https://github.com/tamachi-go/.github/blob/main/docs/textlint.md
# フックが渡す GIT_INDEX_FILE などは相対パスのことがあり、検査でも使うので、cd せず、取得のときだけ外す
# cspell:words esac tamachi textlint

set -eu -o pipefail

# 終了コード 1 は指摘があるときだけにし、準備の失敗はすべて 2 にする
work=
trap 'rm -rf "$work" || :; exit 2' EXIT

die() {
	echo "prose: $1" >&2
	exit 2
}

fetch_git() (
	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR
	GIT_TERMINAL_PROMPT=0 git "$@"
)

origin=https://github.com/tamachi-go/.github.git
url=${PROSE_URL:-$origin}
sha=${PROSE_SHA:-}
if [ "${#sha}" -ne 40 ] || case $sha in *[!0123456789abcdef]*) true ;; *) false ;; esac; then
	die "PROSE_SHA ($sha) が 40 桁の小文字の sha ではありません。mise.toml の [tasks.prose] の env を確認してください"
fi

# PROSE_SHA だけを変える PR で、main にないコミットのコードを実行させない
# tamachi-go/.github だけは、マージ前のコミットを自分の CI で試せるように除く
if [ "${GITHUB_ACTIONS:-}" = true ] && [ "${GITHUB_REPOSITORY:-}" != tamachi-go/.github ]; then
	[ "$url" = "$origin" ] || die "CI では PROSE_URL ($url) を $origin から替えられません"
	command -v gh >/dev/null 2>&1 || die "PROSE_SHA ($sha) が tamachi-go/.github の main にあるかを確認する gh がありません"
	status=$(gh api "repos/tamachi-go/.github/compare/$sha...main" --jq .status) ||
		die "PROSE_SHA ($sha) を tamachi-go/.github の main と比べられませんでした。GH_TOKEN と sha を確認してください"
	case $status in
	ahead | identical) ;;
	*) die "PROSE_SHA ($sha) は tamachi-go/.github の main にないコミットです (compare: $status)" ;;
	esac
fi
# textlint と npm の依存には渡さない
unset GH_TOKEN GITHUB_TOKEN

cache=${PROSE_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/tamachi-go/textlint}
mkdir -p "$cache/tmp" || die "$cache にキャッシュを作れません"
PROSE_CACHE_DIR=$(CDPATH='' cd -- "$cache" && pwd)
export PROSE_CACHE_DIR
dir=$PROSE_CACHE_DIR/$sha
run=$dir/tools/_textlint/run.sh

if [ ! -d "$dir" ]; then
	# ファイルや壊れた symlink が残っていたら、取り直す。同時に実行した別のプロセスが公開した直後なら、ディレクトリなので失敗する
	rm -f "$dir" 2>/dev/null || :
	work=$(mktemp -d "$PROSE_CACHE_DIR/tmp/XXXXXX")
	tree=$work/${work##*/}
	mkdir "$tree"
	# 利用者の設定で改行が CRLF に変わると、壊れたものが共有のキャッシュに残る
	# 30 秒続けて 1000 B/s を下回ったら諦める
	if ! fetch_git init -q --bare "$work/repo" ||
		! fetch_git --git-dir="$work/repo" -c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30 fetch -q --no-tags --depth 1 "$url" "$sha" ||
		! fetch_git --git-dir="$work/repo" -c core.autocrlf=false -c core.attributesFile=/dev/null archive "$sha" tools/_textlint tools/_cspell/clean.sh | tar -x -C "$tree" ||
		[ ! -f "$tree/tools/_textlint/run.sh" ]; then
		die "$url から $sha の tools/_textlint を取得できませんでした"
	fi
	# 同時に実行した別のプロセスが先に公開していたら、mv は失敗するか $dir の中に入れる。どちらも公開済みのものを使う
	if ! mv "$tree" "$dir" 2>/dev/null && [ ! -f "$run" ]; then
		die "$dir に置けませんでした"
	fi
	rm -rf "${dir:?}/${tree##*/}" "$work"
	work=
fi
[ -f "$run" ] || die "$run がありません。$dir を消して実行し直してください"
# run.sh が呼ぶ clean.sh は、30 日使っていない sha を消す。-c は、消された直後に空のファイルを作らないため
touch -c "$dir" 2>/dev/null || :

exec bash "$run" "$@"
