---
name: review-deps
description: Renovate・Dependabot の依存更新 PR を docs/dependency-updates.md の観点で確かめ、結論と根拠をまとめ、ユーザーの確認を取ってから PR にコメントする（依存更新 PR のレビューや、マージしてよいかを聞かれたときに使う）
argument-hint: "[PR番号 ...]"
---

# 依存更新 PR の確認

観点・待ち期間・版の組・結論の出し方はすべて `docs/dependency-updates.md` にある
最初に読み、その観点と形で確かめてまとめる

## 対象

- 引数の PR 番号: $ARGUMENTS
- 引数がなければ `gh pr list --label dependencies --state open` で開いている依存更新 PR をすべて
- `gh` が PATH になければ Homebrew の場所（`/opt/homebrew/bin/gh` など）のものを使う

## PR ごとの手順

1. 集める
   - `gh pr view <番号> --json number,title,state,author,labels,createdAt,body,files,comments`
   - `gh pr diff <番号>`・`gh pr checks <番号>`
   - 上がった依存ごとの公開日（docs の表のコマンド）とリリースノート・CHANGELOG（`gh release view`・`gh api`）、飛ばした版も含める
2. docs の 3 つの観点ごとに確かめる
   - 手元でコマンドを流すときは、PR のブランチを別の worktree に取り出して流し、作業中のツリーを変えない
   - 実機には書き込まない
     実機の確認が要るなら、結論の「マージの前にすること」に書く
   - 確かめられなかった観点は、確かめられなかったと書く
3. 結論と根拠を日本語で、docs の「結論の出し方」の形でまとめてユーザーに示す
4. PR が開いていれば、コメントを投稿するか聞く
   - 投稿する本文をそのまま見せ、ユーザーの確認を取ってから `gh pr comment <番号> --body-file <ファイル>` で投稿する
   - 本文の先頭に `<!-- review-deps -->` を入れ、次からこのスキルのコメントを見分けられるようにする
   - 同じ PR にこの印のコメントがすでにあれば、新しく足さずに更新する（`gh api -X PATCH repos/{owner}/{repo}/issues/comments/<id> -F body=@<ファイル>`）か、足すかをユーザーに聞く
   - 閉じた・マージ済みの PR には投稿せず、まとめを示すだけにする

PR が複数なら、最後に PR ごとの結論を一覧にする
