# herdr-memo

[English](README.md)

[Herdr](https://herdr.dev) のタブごとに貼れる、出し入れ自由な付箋です。ショートカットキーでタブの右に細いメモペインを表示し、同じキーで隠します。Claude Code や Codex を並行して動かしながら、作業内容や次にやることを横に置いておけます。

![prefix+m でメモペインを表示・非表示する](docs/images/toggle.gif)

herdr-memo は個人開発の非公式プラグインであり、Herdr 公式とは関係ありません。

## 特徴

- タブごとに独立したメモ。プレーンな Markdown のファイルで保存します
- ショートカットキーで表示・非表示。隠すとタブのレイアウトが元に戻ります
- 作業中のペインからフォーカスを奪いません
- 入力するたびに自動保存し、Herdr を再起動しても復元します
- リサイズしたペイン幅を、タブごとに記憶します
- ポップアップ表示にも対応。画面幅が足りない場合は自動で切り替わります
- 内蔵の vim キーで編集できます（設定でオン）。Vim や Neovim は要りません
- `append` でコマンドラインから追記できます（エージェントの hook からなど）
- 常駐プロセスはありません。必要なときだけプロセスが起動します

## インストール

Herdr 0.9.5 以降（macOS または Linux）と、Go 1.24 以降が必要です。

```sh
herdr plugin install YoshitsuguFujii/herdr-memo
```

Herdr がリポジトリをクローンし、`go build` を実行します。手元にクローンしたものを使う場合は、次のようにします。

```sh
git clone https://github.com/YoshitsuguFujii/herdr-memo
cd herdr-memo
go build -o bin/herdr-memo ./cmd/herdr-memo
herdr plugin link .
```

### キーバインド

`prefix` は Herdr の prefix キーで、既定は `Ctrl-B` です。

Herdr を起動した状態で、`init` を 1 回実行します。Herdr の `config.toml` に `prefix+m`・`prefix+i`・`prefix+f` を書き足し、設定を読み込み直します。`config.toml` がすでにあれば、書く前にバックアップを取ります。すでに使われているキーは書きません。

```sh
herdr plugin action invoke init --plugin herdr-memo
```

`init` はプラグインのアクションとして動きます。コマンドはすぐに戻り、`init` の結果は、Herdr がメモリに持つプラグインのログに残ります。次のコマンドで見られます。

```sh
herdr plugin log list --plugin herdr-memo --limit 200 | jq -r '[.result.logs[] | select(.action_id == "init")] | last | .status, (.error, .stdout, .stderr | values)'
```

1 行目は状態です。`running` なら `init` はまだ終わっていないので、もう一度読みます。`succeeded` のあとには、書き足したキー、飛ばしたキー、バックアップの場所が続きます。`failed` のあとには理由が続きます。`null` は、ログに `init` の記録が無いことを表します。

あとからキーを変えるときは、`~/.config/herdr/config.toml` を直接直します。`init` が書き足す設定は次のとおりです。

```toml
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"
description = "toggle memo"

[[keys.command]]
key = "prefix+i"
type = "plugin_action"
command = "herdr-memo.edit"
description = "edit memo"

[[keys.command]]
key = "prefix+f"
type = "plugin_action"
command = "herdr-memo.popup"
description = "memo popup"
```

`m` は memo、`i` は insert（書き込む）、`f` は floating（浮かぶ窓）の頭文字です。

## 使い方

| キー | 操作 | 内容 |
|---|---|---|
| `prefix+m` | `herdr-memo.toggle` | いまのタブのメモペインを表示・非表示 |
| `prefix+i` | `herdr-memo.edit` | メモペインを表示し、フォーカスを移す。メモペインで押すと、元のペインに戻す |
| `Esc` | | メモペインでは元のペインにフォーカスを戻し、popup では閉じる。vim のキーがオンのときは、どちらもノーマルモードで押したときだけ |
| `prefix+f` | `herdr-memo.popup` | 幅に関係なく、メモを popup で表示 |
| | `herdr-memo.show` / `herdr-memo.hide` | 表示だけ / 非表示だけ |

![prefix+i でメモを編集し、Esc で戻る](docs/images/edit.gif)

![prefix+f でメモを popup で開く](docs/images/popup.gif)

### 編集

- 文字を打つとそのまま入り、少しあとにバックグラウンドで保存します
- `Enter`、`Backspace`、`Delete`（`Ctrl-D`）、矢印キー（`Ctrl-B` / `Ctrl-F` / `Ctrl-P` / `Ctrl-N`）、`Home` / `End`（`Ctrl-A` / `Ctrl-E`）、`PageUp` / `PageDown` は通常どおりに動きます。`Tab` は空白 2 つを入れます。[vim のキー](#vim-のキー)がオンのときは、ノーマルモードと visual モードの `Ctrl-D` は半画面ずつ動き、`Ctrl-A` は `Home` になりません
- メモペインでは、Herdr の prefix にしているキー（既定は `Ctrl-B`）は Herdr が受け取り、メモには届きません。メモに送るには 2 回押します
- 見出しは端末のテーマの青の太字、チェック済みの項目（`- [x]`）は薄く表示します。それ以外は書いたとおりに表示します
- メモペインでも popup でも、クリックでカーソルが動き、ホイールで本文が動きます。ドラッグで文字を選ぶときや、Linux の端末で中クリックで貼り付けるときは、端末がマウスの報告を飛ばすためのキー（多くの端末では Shift、iTerm2 では Option）を押しながら操作してください
- 日本語入力（IME）に対応しています。端末のカーソルは入力している位置にあります
- popup は、`Esc` か、`toggle`・`popup`・`hide`・`edit` に割り当てたキーで閉じます

入力中にメモが外から変わったときや、保存に失敗したときも、入力した文は失われません。詳しくは [docs/behavior_jp.md](docs/behavior_jp.md) にあります。

### vim のキー

メモを vim のキーで編集できます。既定ではオフです。オンにするには、`herdr plugin config-dir herdr-memo` が出すフォルダの `config.toml` に `vim = true` と書きます。次にメモペインか popup を開いたときから効きます。

- メモはノーマルモードで始まります。別のアプリから戻ってきたときも、ノーマルモードになります。インサートモードと visual モードで `Esc` を押すとノーマルモードに戻り、検索の入力中に押すと検索を閉じます。ノーマルモードで `Esc` を押すと元のペインに戻ります（popup では閉じます）
- `Ctrl-C` は `Esc` と同じくノーマルモードに戻ります。ただし、メモから出ることはありません
- 最下行に `-- INSERT --`・`-- VISUAL --`・`-- VISUAL LINE --`・`-- VISUAL BLOCK --` を出します

| 種類 | キー |
|---|---|
| 入力 | `i` `a` `I` `A` `o` `O` `s` `S` `C` |
| 移動 | `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G`、文字を探す `f` `F` `t` `T` と探し直す `;` `,`、半画面ずつの `Ctrl-D` `Ctrl-U` |
| 検索 | `/` のあとに文字を打って `Enter`。次と前は `n` `N`、カーソルの語は `*` |
| 操作 | `d` `c` `y` `>` `<`。後ろに移動（`dw` `de` `db` `d$` `dG` `dt)`）かテキストオブジェクトを続けるか、2 つ重ねて行全体（`dd` `cc` `yy` `>>` `<<`） |
| テキストオブジェクト | `iw` `aw` `iW` `aW` `i"` `a"` `i'` `a'` `i(` `a(` `i[` `a[` `i{` `a{` |
| 編集 | `x` `X` `D` `Y` `p` `P` `r` `J` `~`、数に 1 を足す `Ctrl-A` と 1 を引く `Ctrl-X` |
| 取り消し | `u`、やり直しは `Ctrl-R`、直前の変更のくり返しは `.` |
| visual モード | 文字単位は `v`、行単位は `V`、矩形は `Ctrl-V`。移動で範囲を広げ、`d` `x` `y` `c` `>` `<` が範囲に効きます。矩形に効くのは `d` `x` `y` `>` `<` です。ノーマルモードの `gv` は直前の範囲を選び直します |
| コマンドライン | `:q`（`:quit` `:wq` `:x` `:qa` `:wqa` `:xa` も同じ）はノーマルモードの `Esc` と同じくメモから出ます。タブにメモだけが残っているときは、`:q!` でタブを閉じ、`:q` は閉じ方を案内するだけです。`:w` と `:w!` は何もしません（メモは打つたびに保存されます） |

- 回数を指定できます: `3j`、`2dd`、`d2w`、`3.`
- `>>` と `<<` は空白 2 つ分ずつ字下げします
- visual モードの `>` と `<` は範囲を選んだままにします。続けて `>` を打つと、もう 1 段字下げします
- 矩形は、各行の同じ表示の桁を取ります。矩形の端が全角文字の途中を通るときは、その文字を丸ごと含めます。矩形の `>` と `<` は、その行を字下げします。矩形の `y` は、各行を改行でつないでコピーします
- `Ctrl-A` と `Ctrl-X` は、カーソルの下の数か、同じ行でカーソルより後ろにある最初の数を変えます。10 進の数だけです。vim と同じく、数字のすぐ前の `-` は負の数の符号として扱います
- Herdr の prefix を `Ctrl-A` にしていると、メモペインの `Ctrl-A` は Herdr に届きます。メモに送るには 2 回押します
- `/` は打った文字列をそのまま探します（正規表現ではありません）。メモの端まで行くと反対の端から探します
- 探している文字列は、メモの中で当たるところすべてが光ります。`/` のあとに打っている間も、`Enter`・`n`・`N`・`*` のあとも光ります。本文が変わると消え、`n` を打つとまた光ります
- yank（`y`、`yy`、`Y`、visual モードの `y`）した文字は、端末を通して（OSC 52）システムのクリップボードにも入ります。Herdr はこれをクリップボードへ渡します。消した文字・書き換えた文字（`d`、`x`、`c`）は入りません
- 使えないもの: `:` のコマンド、名前付きのレジスタ、マクロ、マーク。visual モードの `Ctrl-A` と `Ctrl-X`、16 進・8 進・2 進の数への `Ctrl-A` と `Ctrl-X`。矩形への `c` と、矩形の各行への `I` `A`。yank した矩形を矩形のまま貼り付けること（`p` は各行を文字として貼り付けます）
- `Esc` のすぐ後に `O`・`^`・`[` を打つと、端末の制御コードの始まりとして読まれ、そのキーと続けて打ったキーが届かないことがあります。`Esc` のあとは少し間を空けて打ってください

### 幅

- メモペインの初期幅は 36 桁です。Herdr のリサイズのキーで変えると、タブはその幅を記憶し、次もその幅で開きます
- メモペインは、いま使っている行にあるペインのうち、いちばん右のものの右に開きます。そうすると隣のペインが 40 桁より狭くなる場合は、代わりに popup で開きます
- popup の大きさは、画面の幅の 60%、高さの 70% です。ただし、メモペインより狭くはなりません

### メモペインだけが残ったとき

ほかのペインが閉じてタブにメモペインだけが残ると、隠す操作をしても閉じません。閉じると Herdr がタブを閉じ、メモも一緒に消えるためです。このときメモペインの最下行に短い案内が出て、Herdr も通知します。そのタブで作業を続けるならペインを分け、要らなければタブを閉じてください。タブを閉じるとメモも消えます。メモから閉じるときは、右上の `[x] Close tab` のボタンを 2 回クリックします。vim のキーがオンなら `:q!` でも閉じられます。通知が出るか・どこに出るかは、Herdr の `[ui.toast]` の設定に従います（`delivery` の既定は off）。最下行の案内は設定にかかわらず出ます。詳しくは[タブの最後のペイン](docs/behavior_jp.md#タブの最後のペイン)を見てください。

![メモだけ残ったタブを :q! で閉じる](docs/images/close.gif)

## コマンドライン

実行ファイルは、プラグインのフォルダにある `bin/herdr-memo` です。Herdr のペインの中で実行すると、そのペインのタブを対象にします。別のタブを対象にするときは `--tab <tab_id>` を付けます。

プラグインのフォルダは `herdr plugin list --json` で分かります。alias を作っておくと、どこからでも打てます。

```sh
alias herdr-memo="$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo"
herdr-memo append "レビュー待ち"
herdr-memo list
herdr-memo clear
```

| コマンド | 内容 |
|---|---|
| `toggle`、`show`、`hide`、`edit`、`popup` | 同じ名前の操作と同じ |
| `append <text>` | メモの末尾に 1 行足す。`--` より後ろの文字は、書いたとおりに扱う |
| `clear` | メモを空にする |
| `list` | この Herdr のセッションのメモを、タブ・最終更新日時・最初の行で一覧にする。未保存データのバックアップは 1 つにつき 1 行で、タブ・`unsaved copy`・ファイルのパスを出す |
| `path` | メモのファイルのパスを出す（ほかのエディタで開くため） |
| `purge` | すべてのセッションのメモを、未保存データのバックアップと一緒に消す。消す前に確認し、`--yes` で確認を省く |

![append でコマンドラインからメモに追記する](docs/images/append.gif)

## データの保存先と削除

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   （既定は ~/.local/state/herdr/plugins/herdr-memo/）
  memos/<session>/<workspace>_<tab>.md      書いたとおりのメモ
  memos/<session>/.<workspace>_<tab>.unsaved-*.md   メモとして保存できなかった文のバックアップ
  tabs/<session>/<workspace>_<tab>.json     メモペインの ID と幅
```

- `<session>` は `default` か、名前付きの Herdr のセッションの名前です。セッションどうしでメモが混ざることはありません
- ファイルは `0600`、フォルダは `0700` で作ります
- 保存の途中で落ちても、壊れたファイルは残りません。メモは前の内容か新しい内容のどちらかです

メモは次のときに消します。

- タブ、またはそのタブを含むワークスペースが閉じたとき。タブの最後のペインを閉じたときや、そのペインのシェルが終わってタブが閉じたときも含みます
- Herdr の起動時に、そのタブが復元されなかったとき（Herdr が異常終了し、セッションを復元できなかった場合など）
- `clear`（空にする）または `purge` を実行したとき

未保存データのバックアップもメモと一緒に消します。ただし `clear` では消しません。Herdr を終了して起動し直しても、復元されたタブのメモは残ります。ペインが閉じたときや Herdr の起動時に、Herdr からどのタブがあるかを受け取れなかったときは、何も消しません。

## 制限

- popup は常に画面の中央に出ます。Herdr 0.9.5 には popup の位置を決める手段がありません。
- Herdr は再起動のあと、閉じたタブの ID を使い回します。herdr-memo は、起動時と新しいタブができたときに、もう無いタブのメモを消します。ただし、Herdr が保存したセッションを失って一から起動すると、以前の最初のタブのメモが、新しい最初のタブに出ることがあります。Herdr には、再起動をまたいでタブを見分ける値がないためです。
- Windows には対応していません。

## アンインストール

Herdr はプラグインをアンインストールしても、その状態のフォルダを残します。メモを残したくない場合は、先にメモを消してください。`purge` は、開いているかもしれないメモペインの記録（ペインの ID と幅）を残します。何も残したくない場合は、先にメモペインを隠してください。

```sh
bin/herdr-memo purge
herdr plugin uninstall herdr-memo
```

`config.toml` からキーバインドも外してください。

## 開発

```sh
go test ./...
```

`scripts/` には、隔離した Herdr のサーバーで動かす検証用スクリプトがあります。実行のしかたは各スクリプトの先頭に書いてあります。渡したラッパーが、サーバーのソケットをラッパー自身のフォルダの中に置いていない場合、スクリプトは何もせずに終わります。

## ライセンス

MIT
