#!/bin/sh
# Usage: commit-msg-test.sh
#
# commit-msg.sh が通すべきメッセージを通し、止めるべきメッセージを止めるかを確かめる（make test）
#   - 各ケースは「ok か ng」と「メッセージ」。メッセージの \n は改行（printf %b）
#   - 失敗したケースをすべて出してから非ゼロで終わる
set -eu

dir=$(cd "$(dirname "$0")" && pwd)
msg=$(mktemp)
trap 'rm -f "$msg"' EXIT

failed=0

check() {
	want=$1
	printf '%b\n' "$2" >"$msg"
	if "$dir/commit-msg.sh" "$msg" 2>/dev/null; then
		got=ok
	else
		got=ng
	fi
	if [ "$got" != "$want" ]; then
		echo "FAIL: want $want, got $got: $2" >&2
		failed=$((failed + 1))
	fi
}

# 履歴にある形
check ok 'feat: 燗のプリセットを選べるようにする'
check ok 'fix: ヒーターを切る順番を直す'
check ok 'docs: README に配線を書く'
check ok 'refactor: メインループの 1 周を cmd/kandogo から出す'
check ok 'test: 空焚きの検知を確かめる'
check ok 'chore: add dependabot'
check ok 'ci: make lint を CI で回す'
# 足した type と、scope・破壊的変更の !
check ok 'build: TinyGo を上げる'
check ok 'perf: 表示の書き換えを減らす'
check ok 'style: 整形する'
check ok 'revert: feat: プリセットを戻す'
check ok 'feat(bath): 積分を足す'
check ok 'feat!: 設定の形を変える'
check ok 'feat(bath)!: 設定の形を変える'
# Renovate・Dependabot
check ok 'chore(deps): update module tinygo.org/x/drivers to v0.33.0'
check ok 'chore(deps): bump jdx/mise-action from 5.2.9 to 5.3.0 (#27)'
# git が作るメッセージ
check ok "Merge pull request #8 from tamachi-go/chore/use_renovate_preset"
check ok "Merge remote-tracking branch 'origin/main' into chore/lint_default_all"
check ok "Merge branch 'main' into feat/x"
check ok 'Revert "feat: 燗のプリセットを選べるようにする"'
check ok 'fixup! feat: 燗のプリセットを選べるようにする'
check ok 'squash! feat: 燗のプリセットを選べるようにする'
check ok 'amend! feat: 燗のプリセットを選べるようにする'
# エディタで書いたときのコメント・空行、本文と trailer
check ok '# Please enter the commit message\n\nfeat: x\n\n# Changes to be committed:'
check ok 'fix: x\n\n本文\n\nCo-Authored-By: Claude <noreply@anthropic.com>'
# 空のメッセージは git が中止するのでここでは止めない
check ok '# コメントだけ\n'

check ng 'WIP'
check ng 'fix 何か'
check ng 'feat:'
check ng 'feat: '
check ng 'feat:  '
check ng 'feat:説明'
check ng 'feat：説明'
check ng 'feature: 説明'
check ng 'wip: 説明'
check ng 'Feat: 説明'
check ng 'feat(): 説明'
check ng 'feat(a b): 説明'
check ng 'feat (bath): 説明'
check ng ' feat: 先頭に空白'
check ng 'Initial commit'
check ng 'Merged x'
check ng 'fixup!x'
# 1行目だけを見る（2行目以降が正しくても通さない）
check ng 'update\nfeat: x'

# 読めないファイルは空のメッセージとして通さない
if "$dir/commit-msg.sh" "$msg.missing" 2>/dev/null; then
	echo "FAIL: want ng, got ok: ファイルがない" >&2
	failed=$((failed + 1))
fi

if [ "$failed" -ne 0 ]; then
	echo "commit-msg.sh: $failed 件のケースが期待と違います。" >&2
	exit 1
fi
echo "commit-msg.sh: ok"
