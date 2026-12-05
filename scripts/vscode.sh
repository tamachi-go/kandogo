#!/bin/sh
# Usage: vscode.sh <TinyGo のターゲット> [--force]
#
# VS Code の Go 拡張（gopls）が TinyGo のパッケージ（machine など）を解決できるよう .vscode/settings.json を作る
#   - GOROOT・GOOS・GOARCH・GOARM・ビルドタグは tinygo info から取る
#     GOROOT のキャッシュの場所は TinyGo と Go の版で変わり、go のパスにも Go の版が入るので、TinyGo か Go を上げたら（mise.toml の版を変えたら）流し直す
#   - 既にあれば上書きせず、作る中身を標準出力に出す（--force のときだけ上書きする）
#   - jq なしで動くよう、tinygo info -json の整形済みの出力を awk で読む
set -eu

usage() {
	echo "usage: $0 <target> [--force]" >&2
	exit 2
}

[ $# -ge 1 ] || usage
target=$1
force=0
case ${2-} in
'') ;;
--force) force=1 ;;
*) usage ;;
esac

root=$(cd "$(dirname "$0")/.." && pwd)
out=$root/.vscode/settings.json

info=$(tinygo info -json -target "$target")

# 最上位（字下げ 2 つ）のキーだけを見る（target の下にも goos などがあるため）
# 値は JSON の文字列のまま取り出すので、エスケープはそのまま JSON に戻せる
top() {
	if ! printf '%s\n' "$info" | awk -v key="$1" '
		$0 ~ "^  \"" key "\": \"" {
			sub("^  \"" key "\": \"", "")
			sub("\",?$", "")
			print
			found = 1
		}
		END { if (!found) exit 1 }'; then
		echo "tinygo info -json の出力に $1 が見つかりません。" >&2
		exit 1
	fi
}

goroot=$(top goroot)
goos=$(top goos)
goarch=$(top goarch)
goarm=$(top goarm)
tags=$(printf '%s\n' "$info" | awk '
	/^  "build_tags": \[/ { in_tags = 1; next }
	in_tags && /^  \]/ { exit }
	in_tags {
		gsub(/^ *"|",?$/, "")
		printf "%s%s", sep, $0
		sep = ","
	}')
if [ -z "$tags" ]; then
	echo "tinygo info -json の出力に build_tags が見つかりません。" >&2
	exit 1
fi

# mise の shim は mise の go の GOROOT を入れ直して起動するため、go.toolsEnvVars の GOROOT（TinyGo の）が効かなくなる
# そのため shim ではなく mise が入れた go 本体を渡す
go_bin=$(mise which go)
go_bin=$(printf '%s\n' "$go_bin" | sed 's/[\\"]/\\&/g')

settings=$(
	cat <<EOF
{
  "go.toolsEnvVars": {
    "GOROOT": "$goroot",
    "GOOS": "$goos",
    "GOARCH": "$goarch",
    "GOARM": "$goarm",
    "GOFLAGS": "-tags=$tags"
  },
  "go.alternateTools": {
    "go": "$go_bin"
  },
  "gopls": {
    "build.directoryFilters": ["-build"]
  },
  "search.exclude": {
    "build": true
  }
}
EOF
)

if [ -e "$out" ] && [ "$force" -eq 0 ]; then
	echo "$out は既にあるので上書きしません。下の中身と見比べて手で合わせるか、make vscode FORCE=1 で上書きしてください。" >&2
	printf '%s\n' "$settings"
	exit 0
fi

mkdir -p "$root/.vscode"
printf '%s\n' "$settings" >"$out"
echo "$out を作りました。" >&2
