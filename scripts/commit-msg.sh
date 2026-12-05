#!/bin/sh
# Usage: commit-msg.sh <メッセージのファイル>
#
# コミットメッセージの1行目が Conventional Commits の形「<type>(<scope>)?!?: <説明>」かを確かめる（lefthook の commit-msg）
#   - type は履歴で使っているもの（feat・fix・docs・refactor・test・chore・ci）に build・perf・style・revert を足したもの
#   - Renovate（:semanticCommitTypeAll(chore)）と Dependabot（履歴から推測）は「chore(deps): ...」になるのでそのまま通る
#   - git が自動で作るマージ（Merge ...）・取り消し（Revert "..."）と、git rebase でまとめる印の fixup!・squash!・amend! は通す
#   - 説明の言語は見ない
#   - フックはエディタで書いた直後のファイルを受け取るので、# で始まる行と空行を飛ばした最初の行を1行目とする
#     1行もなければ git が空のメッセージとして中止するので、ここでは通す
set -eu

if [ $# -ne 1 ]; then
	echo "usage: $0 <commit-msg-file>" >&2
	exit 2
fi

# 読めないファイルを空のメッセージとして通さない
if [ ! -f "$1" ] || [ ! -r "$1" ]; then
	echo "コミットメッセージのファイルを読めません: $1" >&2
	exit 2
fi

types='feat|fix|docs|refactor|test|chore|ci|build|perf|style|revert'

subject=$(grep -v -e '^#' -e '^[[:space:]]*$' "$1" | head -n 1) || true
if [ -z "$subject" ]; then
	exit 0
fi

case $subject in
'Merge '* | 'Revert "'* | 'fixup! '* | 'squash! '* | 'amend! '*)
	exit 0
	;;
esac

# scope は空白と括弧を含まない1語、説明はコロンの後の半角スペースに続く空白でない文字から始まる
if printf '%s\n' "$subject" | grep -Eq "^($types)(\([^()[:space:]]+\))?!?: [^[:space:]]"; then
	exit 0
fi

cat >&2 <<EOF
コミットメッセージの1行目が Conventional Commits の形になっていません: $subject
「<type>: <説明>」または「<type>(<scope>): <説明>」の形にしてください（コロンは半角で、後ろに半角スペースを1つ）。
  type: $(echo "$types" | sed 's/|/・/g')
  例: feat: 燗のプリセットを選べるようにする
      chore(deps): update module tinygo.org/x/drivers to v0.33.0
書いたメッセージは git commit -e -F "\$(git rev-parse --git-dir)/COMMIT_EDITMSG" で開き直して直せます。
EOF
exit 1
