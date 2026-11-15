#!/bin/sh
# Usage: packages.sh <host|tinygo>
#
# モジュール内のパッケージを ./ 始まりのディレクトリで1行ずつ出す（golangci-lint はディレクトリ指定が必要）。
#   - tinygo: machine などの TinyGo 専用パッケージに（間接的にでも）依存するもの。TinyGo の環境で lint する
#   - host:   それ以外。ホストの go test / golangci-lint で扱う
# go list の失敗を空の一覧として扱うと test / lint が黙って素通りするので、失敗したら非ゼロで終わる。
set -eu

case ${1-} in
host) want=0 ;;
tinygo) want=1 ;;
*)
	echo "usage: $0 <host|tinygo>" >&2
	exit 2
	;;
esac

# パスに空白があっても分割されないようタブ区切りにする。
list=$(go list -e -f '{{.Dir}}{{range .Deps}}{{"\t"}}{{.}}{{end}}' ./...)
echo "$list" | awk -F '\t' -v want="$want" -v root="$PWD" \
	-v re='^(machine|device(/.*)?|runtime/(volatile|interrupt))$' '
	NF == 0 { next }
	{
		tinygo = 0
		for (i = 2; i <= NF; i++)
			if ($i ~ re) tinygo = 1
		if (tinygo == want) print "." substr($1, length(root) + 1)
	}'
