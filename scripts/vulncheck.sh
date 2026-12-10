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

# mise.toml を自前で読まず、mise が PATH に置く版をそのまま聞く（go が書かれていないときは空になる）
# MISE_GO_VERSION などで上書きされると mise.toml と違う値になるので、メッセージでは mise.toml ではなく mise current go の値として出す
rc=0
want=$(mise current go) || rc=$?
if [ "$rc" = 127 ]; then
	echo "mise が見つかりません。README の「必要なもの」の手順で mise を入れ、make setup を流してから make vulncheck で再実行してください。" >&2
	exit 1
elif [ "$rc" != 0 ]; then
	echo "mise current go が失敗したため（終了コード ${rc}）、mise の Go の版がわかりません。mise.toml の go を確かめてから再実行してください。" >&2
	exit 1
fi
if ! is_xyz "$want"; then
	echo "mise current go の Go の版が X.Y.Z の形ではありません: '${want}'。mise.toml の go を 1.27.5 のような X.Y.Z で書いてください（MISE_GO_VERSION などで上書きしていれば外してください）。" >&2
	exit 1
fi
files="mise.toml の go と、リポジトリ直下と tools/ の下の go.mod の go 行を同じ X.Y.Z にそろえてください"
fix="${files}（MISE_GO_VERSION などで mise の go を上書きしていれば外してください）"

# check <ディレクトリ> <パターン>...: 呼び出し側の if や || の中で set -e が効かないので、失敗は戻り値で返す
check() (
	printf '+ cd %s\n' "$1" >&2
	cd "$1" || return 1
	shift
	ng=0
	mod=$(go list -m -f '{{.GoVersion}}') || return 1
	if ! is_xyz "$mod"; then
		echo "${PWD}/go.mod の go 行が X.Y.Z の形ではありません: '${mod}'。${fix}。" >&2
		ng=1
	elif [ "$mod" != "$want" ]; then
		echo "${PWD}/go.mod の go 行（${mod}）が mise の go（mise current go: ${want}）と違います。${fix}。" >&2
		ng=1
	fi
	json=$(go mod edit -json) || return 1
	case $json in
	*'"Toolchain":'*)
		echo "${PWD}/go.mod に toolchain 行があります。toolchain 行を消し、${fix}。" >&2
		ng=1
		;;
	esac
	status=0
	out=$(
		set -x
		go run "$tool" -show version "$@"
	) || status=$?
	[ -z "$out" ] || printf '%s\n' "$out"
	got=$(printf '%s\n' "$out" | sed -n 's/^Go: //p')
	# 版を出す前に落ちたとき（モジュールが取れないなど）は、そちらの失敗だけを出す
	if [ "$got" != "go$want" ] && { [ -n "$got" ] || [ "$status" = 0 ]; }; then
		echo "${PWD}: govulncheck が照合に使った Go の版（'${got}'）が mise の go（mise current go: go${want}）と違います。環境変数 GOVERSION・GOTOOLCHAIN・MISE_GO_VERSION で版を指定していれば外し、そのうえで、${files}。" >&2
		ng=1
	fi
	[ "$status" = 0 ] && [ "$ng" = 0 ]
)

failed=
if ! dirs=$(./scripts/packages.sh host); then
	failed=" ."
elif [ -z "$dirs" ]; then
	echo "scripts/packages.sh host がホスト向けのパッケージを1つも出しませんでした。scripts/packages.sh の振り分けと go list ./... の結果を確かめてください。" >&2
	failed=" ."
else
	# shellcheck disable=SC2086 # packages.sh は空白を含まない ./ 始まりのディレクトリを1行ずつ出す
	check . $dirs || failed=" ."
fi
for dir in "$@"; do
	check "$dir" ./... || failed="$failed $dir"
done
if [ -n "$failed" ]; then
	echo "govulncheck か Go の版の確認で落ちたもの:${failed}" >&2
	exit 1
fi
