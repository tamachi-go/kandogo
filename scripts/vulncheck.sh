#!/bin/sh
# Usage: vulncheck.sh <govulncheck のモジュール@版> <tools の Go のモジュールのディレクトリ>...
#
# リポジトリ直下（scripts/packages.sh host のパッケージ）と、引数のディレクトリ（./...）を govulncheck にかける
#   - リポジトリ直下の ./... は TinyGo のパッケージ（machine など）を読めずに止まるので、ホスト向けのパッケージだけを渡す
#     packages.sh の出力が空のときは、govulncheck の使い方の誤り（no package patterns provided）ではそれとわかりにくいので、空だったと出して落とす
#   - govulncheck が標準ライブラリの照合に使った Go の版（-show version の Go: の行）が、mise.toml の go と違えば落とす
#     ファームウェア（TinyGo）とホストが使うのは mise.toml の Go なので、別の版で照合して通ると、使っている版の勧告を見逃す
#     govulncheck は環境変数 GOVERSION が空でなければそれを、なければ go env GOVERSION を使い、go.mod の go 行や toolchain 行が
#     mise.toml の Go より新しいと GOTOOLCHAIN=auto でその版に切り替わるので、決め方をまねず govulncheck の出力を見る
#   - 各 go.mod の go 行が X.Y.Z の形で mise.toml の go と同じでないとき、toolchain 行があるときも落とす（切り替わらない古い版でもずれを残さない）
#   - 1つ落ちても残りを流し、落ちたものをまとめて出す
set -eu

[ $# -ge 1 ] || {
	echo "usage: $0 <module@version> <dir>..." >&2
	exit 2
}
tool=$1
shift

is_xyz() {
	case $1 in
	'' | *[!0-9.]*) return 1 ;;
	esac
	printf '%s\n' "$1" | grep -Eqx '[0-9]+\.[0-9]+\.[0-9]+'
}

# mise.toml を自前で読まず、mise が PATH に置く版をそのまま聞く（go が書かれていない・読めないときは空になり、下で落ちる）
want=$(mise current go)
if ! is_xyz "$want"; then
	echo "mise current go が X.Y.Z の形ではない: '$want'" >&2
	exit 1
fi

# check <ディレクトリ> <パターン>...: 呼び出し側の if や || の中で set -e が効かないので、失敗は戻り値で返す
check() (
	printf '+ cd %s\n' "$1" >&2
	cd "$1" || return 1
	shift
	ng=0
	mod=$(go list -m -f '{{.GoVersion}}') || return 1
	if ! is_xyz "$mod"; then
		echo "$PWD/go.mod の go 行が X.Y.Z の形ではない: '$mod'" >&2
		ng=1
	elif [ "$mod" != "$want" ]; then
		echo "$PWD/go.mod の go 行 $mod が mise.toml の go $want と違う" >&2
		ng=1
	fi
	json=$(go mod edit -json) || return 1
	case $json in
	*'"Toolchain":'*)
		echo "$PWD/go.mod に toolchain 行がある" >&2
		ng=1
		;;
	esac
	status=0
	out=$(
		set -x
		go run "$tool" -show version "$@"
	) || status=$?
	printf '%s\n' "$out"
	got=$(printf '%s\n' "$out" | sed -n 's/^Go: //p')
	if [ "$got" != "go$want" ]; then
		echo "$PWD: govulncheck は '$got' として照合したが、mise.toml の go は go$want" >&2
		ng=1
	fi
	[ "$status" = 0 ] && [ "$ng" = 0 ]
)

failed=
if ! dirs=$(./scripts/packages.sh host); then
	failed=" ."
elif [ -z "$dirs" ]; then
	echo "no host packages from scripts/packages.sh" >&2
	failed=" ."
else
	# shellcheck disable=SC2086 # packages.sh は空白を含まない ./ 始まりのディレクトリを1行ずつ出す
	check . $dirs || failed=" ."
fi
for dir in "$@"; do
	check "$dir" ./... || failed="$failed $dir"
done
if [ -n "$failed" ]; then
	echo "vulncheck failed:$failed" >&2
	exit 1
fi
