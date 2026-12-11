#!/usr/bin/env bash
# Usage: SPELL_SHA=<40 桁の sha> tools/spell.sh [<file>...]
#
# このリポジトリを cspell で調べる (mise run spell から呼び、SPELL_SHA は mise.toml の [tasks.spell] の env で渡す)。tamachi-go/.github の tools/spell.sh を変えずに写す
# 中身は SPELL_URL (既定は tamachi-go/.github) のコミット SPELL_SHA の tools/_cspell にあり、ここはそれを取ってきて run.sh を流すだけ
#   SPELL_SHA は Renovate が .github の main に合わせて上げる。取りに行くのは初回と SPELL_SHA が変わったときだけで、一度取った sha はオフラインでも動く
#   取ってきたものは SPELL_CACHE_DIR (既定は ${XDG_CACHE_HOME:-$HOME/.cache}/tamachi-go/cspell) の <sha>/ に置き、どのリポジトリ・worktree からも共有する
# tmp/ の一時ディレクトリに展開してから <sha>/ に mv して公開する。同時に走っても (lefthook の parallel、複数のリポジトリ・worktree)、作りかけを読まないため
#   同時に走った別の実行が先に公開していたら、mv は行き先の中に入れてしまうか、行き先が空でないと失敗する
#   どちらも先に公開されたものを使い、中に入ってしまった自分のもの (一時ディレクトリと同じ名前) は消す
# <sha>/ の時刻を使うたびに進め、30 日使っていないものは run.sh から呼ぶ clean.sh が消す
#   時刻は touch -c で進める。clean.sh が消した直後に touch すると、<sha> という空のファイルができてしまうため
#   それでも <sha> がディレクトリでないもの (ファイル、壊れた symlink) になっていたら、消して取り直す
# GitHub Actions では、取りに行く前に SPELL_SHA が tamachi-go/.github の main にあるコミットかを gh api の compare で確かめ、なければ落とす (GH_TOKEN が要る)
#   mise.toml ではなく実際に使う値を見るのは、mise.toml の書き方やタスクの上書きで、確かめた値と使う値が食い違わないようにするため
#   SPELL_URL を既定から替えられるのも、PR の版を自分のパスから取る tamachi-go/.github (cspell-consumers) だけにする。手元では確かめない
#   防ぐのは mise.toml の SPELL_SHA の値だけが変わる差分 (Renovate の更新と同じ形) で main にない sha を入れること。この確かめは PR で変えられる設定
#   (ワークフローとそこから呼ぶ action・スクリプト、このファイル、mise の設定の env・run、mise の [env] が読み込む .env などのファイル (_.file・_.source) など)
#   の中で動くので、それらを変える PR は防げない。cspell の設定の import で読み込む設定やプラグインも、この確かめとは別に前からある危険として、レビューで見る
# GH_TOKEN・GITHUB_TOKEN は確かめにだけ使い、cspell と npm の依存には環境変数として渡さない
#   隠せるわけではない (同じユーザーで走るコードからは親の mise の環境が読める)。token は contents: read

set -eu -o pipefail

# 受け継いだ GIT_DIR などがあると、一時リポジトリではなく別のリポジトリに作用するため外す (linked worktree のフックの中では GIT_DIR が渡される)
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR
export GIT_TERMINAL_PROMPT=0
origin=https://github.com/tamachi-go/.github.git
url=${SPELL_URL:-$origin}
sha=${SPELL_SHA:-}
if [ "${#sha}" -ne 40 ] || case $sha in *[!0123456789abcdef]*) true ;; *) false ;; esac then
	echo "spell: SPELL_SHA ($sha) が 40 桁の小文字の sha ではありません。mise.toml の [tasks.spell] の env を確かめてください" >&2
	exit 1
fi
if [ "${GITHUB_ACTIONS:-}" = true ] && [ "${GITHUB_REPOSITORY:-}" != tamachi-go/.github ]; then
	if [ "$url" != "$origin" ]; then
		echo "spell: CI では SPELL_URL ($url) を $origin から替えられません" >&2
		exit 1
	fi
	if ! command -v gh >/dev/null 2>&1; then
		echo "spell: SPELL_SHA ($sha) が tamachi-go/.github の main にあるか確かめる gh がありません" >&2
		exit 1
	fi
	if ! status=$(gh api "repos/tamachi-go/.github/compare/$sha...main" --jq .status); then
		echo "spell: SPELL_SHA ($sha) を tamachi-go/.github の main と比べられませんでした (GH_TOKEN を渡しているか、そのリポジトリにあるコミットかを確かめてください)" >&2
		exit 1
	fi
	if [ "$status" != ahead ] && [ "$status" != identical ]; then
		echo "spell: SPELL_SHA ($sha) は tamachi-go/.github の main にないコミットです (compare: $status)" >&2
		exit 1
	fi
fi
cache=${SPELL_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/tamachi-go/cspell}
mkdir -p "$cache/tmp"
SPELL_CACHE_DIR=$(CDPATH='' cd -- "$cache" && pwd)
export SPELL_CACHE_DIR
dir=$SPELL_CACHE_DIR/$sha
run=$dir/tools/_cspell/run.sh

if [ ! -d "$dir" ] && { [ -e "$dir" ] || [ -L "$dir" ]; }; then
	rm -f "$dir" 2>/dev/null || :
fi
if [ ! -d "$dir" ]; then
	work=$(mktemp -d "$SPELL_CACHE_DIR/tmp/XXXXXX")
	trap 'rm -rf "$work"' EXIT
	tree=$work/${work##*/}
	mkdir "$tree"
	# 遅い回線で止まったままにならないよう、転送が始まってから 30 秒続けて 1000 B/s を下回ったら諦める (接続の段階は OS の時間切れまで待つ)
	if ! git init -q --bare "$work/repo" ||
		! git --git-dir="$work/repo" -c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30 fetch -q --no-tags --depth 1 "$url" "$sha" ||
		! git --git-dir="$work/repo" archive "$sha" tools/_cspell | tar -x -C "$tree" ||
		[ ! -f "$tree/tools/_cspell/run.sh" ]; then
		echo "spell: $url から $sha の tools/_cspell/run.sh を取れませんでした" >&2
		exit 1
	fi
	if ! mv "$tree" "$dir" 2>/dev/null && [ ! -f "$run" ]; then
		echo "spell: $dir に置けませんでした" >&2
		exit 1
	fi
	rm -rf "${dir:?}/${tree##*/}" "$work"
	trap - EXIT
fi
if [ ! -f "$run" ]; then
	echo "spell: $run がありません。$dir を消して流し直してください" >&2
	exit 1
fi
touch -c "$dir" 2>/dev/null || :

cd -- "$(dirname -- "$0")"
unset GH_TOKEN GITHUB_TOKEN
exec bash "$run" "$@"
