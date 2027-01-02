---
name: review-deps
description: Renovate・Dependabot の依存更新 PR を docs/dependency-updates.md の観点で確かめ、結論と根拠をまとめ、ユーザーの確認を取ってから PR にコメントする（依存更新 PR のレビューや、マージしてよいかを聞かれたときに使う）
argument-hint: "[PR番号 ...]"
---

# 依存更新 PR の確認

観点・待ち期間・バージョンの組・結論の出し方はすべて `docs/dependency-updates.md` にある<br>
最初に読み、その観点と形で確かめてまとめる

## 対象

- 引数の PR 番号: $ARGUMENTS
- 引数がなければ `gh pr list --label dependencies --state open` で開いている依存更新 PR をすべて<br>
  Dependabot の PR（本文に `**Automerge**:` の行がなく、ラベルは `dependencies`・`github_actions`）は自動でマージされないので、すべて確かめる対象<br>
  Renovate の PR は本文の `**Automerge**:` の行で分ける
  - `Enabled.` で、チェックがまだ実行中か、すべて通ってから 6 時間ほどたっていないものは、確かめずに一覧で自動でマージされる見込みとだけ書く
  - `Enabled.` でチェックが落ちたものと、`gh pr checks <番号>` がすべて通ってから 6 時間ほど過ぎても開いているものは確かめる対象にする<br>
    人が push したなどで、Renovate が自動でマージしないことがある<br>
    Renovate はおよそ 4 時間ごとに動き、PR の作成からマージまで 5 時間ほどかかることもある
  - `Disabled` で始まるもの（`Disabled by config.`: ファームウェアに入る依存・picotool・minor・major・脆弱性の修正、`Disabled because a matching PR was automerged previously.`: 前に同じバージョンの PR がマージされた）はすべて確かめる対象

## PR ごとの手順

1. 集める
   - `gh pr view <番号> --json number,title,state,author,labels,createdAt,commits,body,files`
   - `gh pr diff <番号>`・`gh pr checks <番号>`
   - 上がった依存ごとの公開日（docs の表のコマンド）とリリースノート・CHANGELOG（`gh release view`・`gh api`）
2. docs の 3 つの観点ごとに確かめる
   - 手元でコマンドを実行するときは、作業中のツリーを変えないよう、リポジトリの外の一時ディレクトリに PR のブランチの worktree を作って実行する（`git fetch origin pull/<番号>/head:review-deps/<番号>` と `git worktree add "$(mktemp -d)/pr-<番号>" review-deps/<番号>`）
   - ツールのバージョンを上げる PR では、その worktree で make や `mise exec` を実行すると、新しいバージョンのツールが手元に入る<br>
     docs の待ち期間の節にある待ち期間と配布元の確認が済むまでは、どちらも実行せず、コミットもせず、ほかの方法でも新しいバージョンを入れたり動かしたりしない<br>
     それまでは CI の結果で見る<br>
     コミットもしないのは、Git のフックが `mise exec` を使うため
   - 終わったら `git worktree remove <worktree>` と `git branch -D review-deps/<番号>` で片付ける
   - 実機の確認は [development.md](../../../docs/development.md#実機での確認) に従い、このスキルの中では行わず、マージの前にすることとして書く
3. 結論と根拠を日本語で、docs の「結論の出し方」の形でまとめてユーザーに示す
4. PR が開いていれば、コメントを投稿するか聞く
   - 投稿する本文をそのまま見せ、ユーザーの確認を取ってから `gh pr comment <番号> --body-file <ファイル>` で投稿する
   - 本文の先頭に `<!-- review-deps -->` を入れ、次からこのスキルのコメントを見分けられるようにする
   - 前のコメントの id は `gh api 'repos/{owner}/{repo}/issues/<番号>/comments' --jq '.[] | select(.body | startswith("<!-- review-deps -->")) | .id'` で取る（`gh pr view` の id は PATCH に使えない）
   - 前のコメントがあれば、新しく足さずに更新する（`gh api -X PATCH 'repos/{owner}/{repo}/issues/comments/<id>' -F body=@<ファイル>`）か、足すかをユーザーに聞く
   - 閉じた・マージ済みの PR には投稿せず、まとめを示すだけにする

PR が複数なら、最後に PR ごとの結論を一覧にする
