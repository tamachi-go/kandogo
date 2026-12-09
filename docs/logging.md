# ログを取る

`kandogo` が温度を測るたびにシリアルへ出す状態の行（logfmt）を、PC の時刻を付けてファイルに記録する

```sh
make log                 # logs/2026-12-06T13-05-12.log に記録（Ctrl+C で終わる）
make log NAME=tobikiri   # logs/2026-12-06T13-05-12-tobikiri.log
make log PORT=/dev/cu.usbmodem1101   # ポートを指定する
```

## 始める前に

- `perl`（時刻を付けて書き出す）と `lsof` を使う（mise では入れない）<br>
  macOS には入っている
- ポートは `make flash` と同じ方法で探し、始めるときに1台に決められないときは中止する<br>
  ほかのプログラム（`make monitor` や `cat` など）がポートを開いているときも、行を取り合って両方の記録が欠けるので中止する（`lsof` で確かめるので、`lsof` がない・`lsof` が失敗したときは始めない）<br>
  確かめるのは始めるときとつなぎ直すときだけなので、記録の途中でほかのプログラムがポートを開いても止められず、記録が黙って欠ける<br>
  `lsof` は誰も開いていないときも終了コード 1 で終わるので、0 で PID を出したときを「使用中」、1 で何も出さなかったときを「誰も開いていない」とし、それ以外は失敗として扱う<br>
  `lsof` に見えるのは自分のユーザーのプロセスだけなので、ほかのユーザー（root など）のプロセスが開いているときは中止できない<br>
  `PORT` はコマンドラインで指定したものだけを使い（環境変数の `PORT` は拾わない）、空の `PORT=` は指定の誤りとして中止する
- 記録中は PC をスリープさせない（スリープでホストが受け取らなくなるとボードの送信が詰まり、ウォッチドッグで再起動するため）<br>
  macOS では `make log` が記録の間 `caffeinate -i` を自動で動かす（`caffeinate` があるときだけ）<br>
  Linux では自動では止めないので、記録の間は自分でスリープを止めておく<br>
  どちらでもノートの蓋を閉じるとスリープし得るので開けたままにする
- 加熱しながら記録するときは、湯を張り、電源スイッチの OFF を確かめてから、USB を挿して電源スイッチを入れる（確かめ方は [hardware.md の USB と 24V](hardware.md#usb-と-24v)）
- 記録中に USB を抜かない（抜くなら先に Ctrl+C で記録を止める）<br>
  24V で動いたまま（電源スイッチが入ったまま）USB を挿し直すと、Mac では認識しなかった（[hardware.md の USB と 24V](hardware.md#usb-と-24v)）<br>
  つなぎ直すときは、湯が線まであるのを確かめてから、USB を抜いたまま、画面が消えるほうに電源スイッチを倒し、USB を挿してから電源スイッチを入れる（[hardware.md の USB と 24V](hardware.md#usb-と-24v) のつなぎ方）<br>
  USB を抜いたまま倒すのは、USB を挿したままでは XIAO の電源が切れず、画面で OFF を確かめられないため<br>
  加熱中・保温中だったときは、USB を挿したまま電源スイッチを切っても XIAO はそのまま動き続ける（[usage.md の終わる](usage.md#終わる)）<br>
  USB を抜いたまま電源スイッチを切ると XIAO の電源がすべて切れるので、USB を挿すと USB の給電で起動して選択の画面から始まる（そのあとの電源スイッチはヒーターに 24V を入れるだけ）<br>
  加熱は選び直して始め、加熱時間の上限と上昇率の判定も 0 から数え直す<br>
  ポートを開いたまま抜くと、24V から給電されている本体はシリアルの送信が詰まってメインループが止まり、ゲートが最大3秒残ったあと `WATCHDOG RESET` で止まる（[control.md](control.md#画面の文言と対処)）
- 画面には記録中のファイル名と、つなぎ直しの知らせだけを出す<br>
  見ながら取るときは別の端末で `tail -f logs/<ファイル>.log`（端末への出力が止まると記録も止まり、Linux ではボードの送信も詰まりうるので、記録とは分けている）
- 同じ名前のファイルがあれば上書きせずに中止する（`logs/` に書けないときも、その理由を出して中止する）<br>
  `NAME` はコマンドラインで指定したものだけを使う（環境変数の `NAME` は拾わない）<br>
  `logs/` は Git で管理しない

## ログの形式

- 各行は「PC の時刻（ミリ秒までのローカル時刻）、空白1つ、シリアルの1行そのまま」<br>
  行末の `\r` は落とす

  ```text
  2026-12-06T13:05:12.101 # connected /dev/cu.usbmodem1101
  2026-12-06T13:05:13.351 level=info msg=state t=83.4 state=heating target=50.0 water=45.2 sake=41.3 water_target=57.1 duty=1000 on=1
  2026-12-06T13:12:28.193 water probe: scratchpad 09 03 4B 46 7F FF 08 10 9E: scratchpad CRC mismatch
  2026-12-06T13:12:28.199 level=info msg=state t=518.3 state=heating target=50.0 water=err sake=45.0 duty=0 on=0
  2026-12-06T13:12:29.195 water probe: scratchpad 08 03 4B 46 7F FF 08 10 9F: scratchpad CRC mismatch
  2026-12-06T13:12:29.201 level=info msg=state t=519.3 state=heating target=50.0 water=err sake=45.0 duty=0 on=0
  2026-12-06T13:12:30.198 water probe: scratchpad 08 03 4B 46 7F FF 08 90 9E: scratchpad CRC mismatch
  2026-12-06T13:12:30.204 stopped: water sensor fault
  2026-12-06T13:12:30.205 level=warn msg=state t=520.3 state=stopped target=50.0 water=err sake=45.0 duty=0 on=0 stop="water sensor fault"
  2026-12-06T13:20:41.002 # disconnected
  2026-12-06T13:20:43.517 # reconnected /dev/cu.usbmodem1101
  2026-12-06T13:20:44.120 level=info msg=state t=1.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:45.118 level=info msg=state t=2.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:46.121 level=info msg=state t=3.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:47.119 level=info msg=state t=4.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:48.122 level=info msg=state t=5.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:49.120 level=info msg=state t=6.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  2026-12-06T13:20:50.118 level=info msg=state t=7.5 state=selecting target=50.0 water=45.9 sake=44.7 duty=0 on=0
  ```

  例は途中の行（止めたあとも毎秒出る `state=stopped` の行など）を省いている<br>
  例の途中は、水温のプローブの読み取りが CRC の不一致で 3 回続けて読めず、止めたところ<br>
  読めない回は `water=err` になり、使えない回（読めない回と、前回使えた値から5℃より跳んだ回）はヒーターを OFF にする<br>
  跳んだ値は `err` にならず、読んだ数値のまま出る<br>
  1 回では止めず、使えない読み取りが3回続くか、使える読み取りが5秒来なければ止める（[control.md](control.md#安全)）<br>
  例の後半の `# disconnected` から `# reconnected` は、つなぎ直したときの行の形を示すための例<br>
  24V を入れたままの再起動でこのように戻るかは、下のとおり確かめていない

- ボードが再起動する（ウォッチドッグ・リセットなど）と USB ごとつなぎ直しになるので、ポートがまた現れるまで待って同じファイルに追記し続ける<br>
  USB が抜けても待ち続け、終わるのは Ctrl+C だけ<br>
  24V が入ったままだと挿し直すだけでは戻らない（記録中に抜かないことと、つなぎ直し方は [始める前に](#始める前に)）
  - つなぎ直しの前後に `# disconnected` と `# reconnected <ポート>` の行を残す（`#` の行は `grep ' msg=state '` には混ざらない）<br>
    記録する側（perl）が途中で異常終了したときは `# recorder exited <終了コード>` を残して開き直す（記録したファイルは消さない）<br>
    ディスクがいっぱいなどで記録に書けないときは、つなぎ直しても書けないので止める
  - ポートの名前が変わってもよいよう、開き直すときは探し直す（`PORT` を指定したときはそのポートを待つ）<br>
    Raspberry Pi のポート（USB の VID が `2E8A` のシリアルポート、TinyGo のプログラムが動いている XIAO RP2040 もこれに当たる）が複数ある・ほかのプログラムが開いている・`lsof` で確かめられないときは、一度知らせてから待ち続ける
  - 再起動の直後、開き直すまで（約1秒）の出力は取れない
  - USB を挿してから 24V を入れ（加熱しながら記録するときのつなぎ方）、挿したままウォッチドッグで再起動したとき（PC のスリープなど）に、ポートが戻って `# reconnected` が記録されるかは確かめていない（[development.md](development.md#tinygo-と-drivers-を上げたとき) の「まだ確かめていないこと」）<br>
    戻らなければ、記録は `# disconnected` で終わる
- ボードの `t` は再起動で 0 に戻るので、前後関係は PC の時刻で見る
- ポートを開いたまま、USB を抜く・PC がスリープするなどでホストが受け取らなくなると、ボードの送信バッファ（512 バイト）が埋まって止まり、3 秒でリセットされる<br>
  ポートを開いたまま USB を抜いたときは、抜いてから 10 秒以内にリセットされる<br>
  ポートを開いていなければ書き込みは捨てられ、リセットされない<br>
  記録中に抜かないことは [始める前に](#始める前に)<br>
  アプリがポートを開いたまま読まないだけなら、macOS では CDC のドライバーが受け取り続け、少なくとも数分は止まらなかった<br>
  Linux では確かめていないが、tty のバッファが埋まるとドライバーが受け取りを止めるので、読まないままだと止まって 3 秒でリセットされうる
- 開き直したときはいつも、直後の行は当てにせず捨てる（状態の行は開き直したあとから 6 行除く、[解析の例](#解析の例)）<br>
  閉じたときに書きかけだった行は残り（改行を含む）が捨てられて途切れ、開き直したあとの最初の行とつながることがある（`… sake=41.3 water_target=56.5 duty=10level=info msg=state …` のように、`grep ' msg=state '` にも当たり、logfmt として正しく読めない）<br>
  閉じたときにボードの送信バッファに残っていた分は次に開いた直後に出ることがあり、付く PC の時刻は合わない<br>
  Ctrl+C のあとに `make log` をし直したときも、記録する側（perl）の異常終了で `make log` が開き直したときも起こりうる

### 状態の行

- 温度を測るたびに 1 行、[logfmt](https://brandur.org/logfmt)（`key=value` を空白で区切る）で出す<br>
  先頭はいつも `level=<重大度> msg=state` で、`msg=state` でほかの出力（`kandogo start`・`stopped: …`・`water probe: …` などのイベント）と見分ける<br>
  止めた回は、イベントの行（`water probe: …`・`stopped: …`）が先に出て、状態の行が後に出る
- キーは次の順に並ぶ<br>
  数値に単位は付けない

  | キー           | 値                                                                            |
  | -------------- | ----------------------------------------------------------------------------- |
  | `level`        | 重大度<br>ふだんは `info`、安全装置が止めている（`stop` がある）ときは `warn` |
  | `msg`          | いつも `state`                                                                |
  | `t`            | 起動からの秒（小数 1 桁、切り捨て）                                           |
  | `state`        | `selecting`・`heating`・`holding`・`stopped`                                  |
  | `target`       | 選んでいる燗の目標の酒温（℃、小数 1 桁）                                      |
  | `water`        | 水温の読み取り（℃、小数 1 桁）<br>読めなかったら `err`                        |
  | `sake`         | 酒温の読み取り（℃、小数 1 桁）<br>読めなかったら `err`                        |
  | `water_target` | 狙っている水温（℃、小数 1 桁）<br>狙っていないときはキーごと出さない          |
  | `duty`         | ヒーターの出力率（‰、0〜1000）                                                |
  | `on`           | そのときのゲート（`1` が ON、`0` が OFF）                                     |
  | `stop`         | 止めた理由<br>止めていないときはキーごと出さない                              |

- 値が空か、空白・`=`・`"`・制御文字（改行など）を含むときは `"` で囲む<br>
  中の `"` と `\` と制御文字は Go の文字列リテラルと同じく `\` でエスケープする（`\n`・`\r`・`\t`、ほかの制御文字は `\u00XX`）<br>
  今は空白を含む `stop` だけが囲まれる
- 温度は丸めて 0 になる負の値も `0.0` と出す（`-0.0` にはならない）

### 古いログ（CSV）

- #29 から、#59 で logfmt に変える前までの `kandogo` のファームウェアは、状態の行を `log,` で始まる CSV で出していた
- 列は `log,t_s,state,target,water,sake,water_target,duty,on,stop` の順（`t_s` は今の `t`）<br>
  起動時に 1 回だけ出る見出しの行は、つなぎ直しのあいだに出るのでたいてい記録に残らない<br>
  空の列は、上の表でキーを出さないときに当たる
- 時刻が付いた CSV にするには `grep ' log,' logs/<ファイル>.log | sed 's/ /,/'`（1列目が PC の時刻、2列目が `log` になる）
- 古いログを CSV にした例は [data/heat_cold_to_55c.csv](data/heat_cold_to_55c.csv)（取ったときの条件とグラフは [control.md](control.md#制御方針)）<br>
  状態の行だけを残して `log` の列を除き、見出しの行を付けている（PC の時刻は付いていない）

## 解析の例

- 状態の行だけにするには `grep ' msg=state ' logs/<ファイル>.log`<br>
  安全装置が止めている行だけなら `grep ' level=warn msg=state '`<br>
  そこから 1 つのキーを抜き出すには `grep -o ' water=[^ ]*'` のようにする
- ウォッチドッグのリセットで再起動して止まっているときは、`state=stopped` でも `level=info` で `stop` も出ない（safety が止めたのではなく、起動時に停止の画面にしているため）<br>
  `grep ' level=warn msg=state '` では拾えないので、`grep ' state=stopped '` で探す<br>
  再起動は、`# disconnected` の前後の状態の行で、`t` の進みが PC の時刻の進みより数秒以上小さい（減った場合を含む）ことで見分ける<br>
  状態の行（`grep ' msg=state '` に当たる行）を、開き直したあとから 6 行数えて除き、7 行目からの状態の行で比べる（イベントの行と `#` の行は数えない）<br>
  除く 6 行は、送信バッファに残っていた古い行に遅い PC の時刻が付いたものかもしれない<br>
  状態の行が 7 行出る前にまた切れたときや記録が終わったときは、この決まりでは判断できないので、`level=info` の `state=stopped` の行や `t` の値を目で見る<br>
  古い行の数は送信バッファ（512 バイト）と行の長さで決まり、いちばん短い状態の行（約85バイト）でも 6 行までしか入らない<br>
  古い行は 1 行だけ遅れて付くこともあるので、PC の時刻が固まっているかでは見分けない<br>
  `t` は 0.1 秒に切り捨てて出し、PC の時刻はミリ秒で付くので、同じ起動の中でも `t` の進みは 1 秒未満だけ小さく見えることがある<br>
  再起動したときは、前の起動からの経過時間（前の行の `t`）ほど小さくなる<br>
  起動から数秒のうちに R ボタンや電源で再起動したときは、差が数秒に満たず見分けられないことがある<br>
  ウォッチドッグのリセットは止まってから 3 秒かかるので、3 秒以上の差が出る<br>
  つなぎ直すまで長く待つと、そのあいだにボードの `t` は進むので、再起動しても `t` が減るとは限らない（例: PC のスリープでリセットされ、30 分後につなぎ直すと `t` は約1800）<br>
  ウォッチドッグのリセットなら、戻ったあとの状態の行は、ボタンを押す前なら `level=info` の `state=stopped`（開き直した直後の古い行と崩れた行は当てにしない、[ログの形式](#ログの形式)）<br>
  `# disconnected`・`# reconnected` の行だけでは見分けない<br>
  記録する側（perl）の異常終了でも `# recorder exited <終了コード>`・`# disconnected`・`# reconnected` が続けて出るが、ボードは再起動しておらず `t` は続く<br>
  `# disconnected` から長く空いて `# reconnected` のあと、`t` が減って `state=selecting` で始まるとき（人が USB と電源をつなぎ直したとき）は、その前にウォッチドッグのリセットがあったかはわからない<br>
  起動直後に出る `restarted by watchdog: …` の行は、開き直すまでに出るのでたいてい記録に残らない
- 記録が `# disconnected` で終わったかは `tail -n 1 logs/<ファイル>.log` か `grep ' # ' logs/<ファイル>.log` で確かめる（`#` の行は `grep ' msg=state '` には出ない）<br>
  USB を挿してから 24V を入れていたときは、再起動のあとポートが戻るかを確かめていない（[ログの形式](#ログの形式)）ので、`# disconnected` で終わっていれば、再起動したかはログからはわからない<br>
  ほかに、`PORT` を指定していてポートの名前が変わったとき・`PORT` を指定せずに Raspberry Pi のポートが複数になったとき・ほかのプログラムがポートを開いたとき・つなぎ直しを待つあいだに `lsof` が失敗したときも、`# disconnected` のまま待ち続ける<br>
  そのわけは `make log` の画面にだけ出て記録には残らず、`PORT` を指定したポートが見つからないときは画面にも出ない
- 時刻が付いた CSV にするには、キーごとに値を拾って並べる<br>
  出ていないキーは空の列になる<br>
  `"` で囲んだ値は外側の `"` と、エスケープの `\` を外す（`\n` などの制御文字は元に戻さない）

  ```sh
  grep ' msg=state ' logs/<ファイル>.log | perl -ne '
    BEGIN { @k = qw(level t state target water sake water_target duty on stop); print join(",", "pc_time", @k), "\n" }
    ($pc) = /^(\S+)/; %v = / (\w+)=("(?:\\.|[^"\\])*"|\S*)/g;
    for (values %v) { s/^"(.*)"$/$1/ and s/\\(.)/$1/g }
    print join(",", $pc, map { $v{$_} // "" } @k), "\n"'
  ```

- 元のシリアルの出力だけに戻すには `cut -d ' ' -f 2-`
- OpenTelemetry に流すときは、OTel Collector の filelog receiver で読み、先頭の PC の時刻を regex_parser で切り出してから、残りを key_value_parser（既定の `=` と空白で区切る）にかければ属性にできる見込み（まだ試していない）<br>
  key_value_parser は `=` のないイベントの行でエラーになるので、先に ` msg=state ` を含む行だけに絞る<br>
  `level` は severity_parser で OTel の severity に割り当てられる<br>
  key_value_parser は外側の `"` を外すだけで、エスケープの `\` は戻さない（今の値には `\` も `"` もないので困らない）
