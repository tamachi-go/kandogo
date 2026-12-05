# kandogo

作業の決まりはすべて docs/ にある。ここは Claude Code 向けの入口で、作業のたびに要るものを取り込み、AI だけに要る注意を足す。

@docs/conventions.md
@docs/development.md
@docs/hardware.md
@docs/control.md

必要なときに読むもの: ログの解析は [docs/logging.md](docs/logging.md)、全体の点検は [docs/review-checklist.md](docs/review-checklist.md)。

## AI だけに要る注意

- 実機には触れない。`make flash`・`make monitor`・`make log` は流さず、書き込みや実機での確認は人に頼む
- 決まりを足すときは docs/ に書き、ここにだけある決まりを作らない
