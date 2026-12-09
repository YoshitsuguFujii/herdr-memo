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
- vim のキーでも編集できます（設定でオン。Claude Code の vim モードと同じ操作）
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

`init` を 1 回実行します。Herdr の `config.toml` に `prefix+m`・`prefix+i`・`prefix+f` を書き足し、設定を読み込み直します。`config.toml` がすでにあれば、書く前にバックアップを取ります。すでに使われているキーは書かず、どれを飛ばしたかを表示します。

```sh
"$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo" init
```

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
| `Esc` | | メモペインでは、元のペインにフォーカスを戻す。popup では閉じる（vim のキーではノーマルモードから） |
| `prefix+f` | `herdr-memo.popup` | 幅に関係なく、メモを popup で表示 |
| | `herdr-memo.show` / `herdr-memo.hide` | 表示だけ / 非表示だけ |

![prefix+i でメモを編集し、Esc で戻る](docs/images/edit.gif)

![prefix+f でメモを popup で開く](docs/images/popup.gif)

### 編集

- 文字を打つとそのまま入り、少しあとにバックグラウンドで保存します
- `Enter`、`Backspace`、`Delete`（`Ctrl-D`）、矢印キー（`Ctrl-B` / `Ctrl-F` / `Ctrl-P` / `Ctrl-N`）、`Home` / `End`（`Ctrl-A` / `Ctrl-E`）、`PageUp` / `PageDown` は通常どおりに動きます。`Tab` は空白 2 つを入れます
- 見出しは太字、チェック済みの項目（`- [x]`）は薄く表示します。それ以外は書いたとおりに表示します
- 日本語入力（IME）に対応しています。端末のカーソルは入力している位置にあります
- popup は、`Esc` か、`toggle`・`popup`・`hide`・`edit` に割り当てたキーで閉じます

入力中にメモが外から変わったときや、保存に失敗したときも、入力した文は失われません。詳しくは [docs/behavior_jp.md](docs/behavior_jp.md) にあります。

### vim のキー

Claude Code の vim モードと同じように、メモを vim のキーで編集できます。既定ではオフです。オンにするには、`herdr plugin config-dir herdr-memo` が出すフォルダの `config.toml` に `vim = true` と書きます。次にメモペインか popup を開いたときから効きます。

- メモはノーマルモードで始まります。別のアプリから戻ってきたときも、ノーマルモードになります。インサートモードで `Esc` を押すとノーマルモードに、ノーマルモードで `Esc` を押すと元のペインに戻ります（popup では閉じます）
- インサートモードの間は、最下行に `-- INSERT --` を出します
- 使えるキー: `i` `a` `I` `A` `o` `O`、`h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G`、`x` `dd` `D` `dw` `cw` `cc` `C`、`yy` `p` `P`、`u`
- 使えないもの: 検索、ビジュアルモード、`.`、回数の指定（`3dd`）、`:` のコマンド
- `Esc` のすぐ後に `O`・`^`・`[` を打つと、端末の制御コードの始まりとして読まれ、そのキーと続けて打ったキーが届かないことがあります。`Esc` のあとは少し間を空けて打ってください

### 幅

- メモペインの初期幅は 36 桁です。Herdr のリサイズのキーで変えると、タブはその幅を記憶し、次もその幅で開きます
- メモペインは、いま使っている行にあるペインのうち、いちばん右のものの右に開きます。そうすると隣のペインが 40 桁より狭くなる場合は、代わりに popup で開きます
- popup の大きさは、画面の幅の 60%、高さの 70% です。ただし、メモペインより狭くはなりません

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

- タブを閉じたとき、またはそのタブを含むワークスペースを閉じたとき
- Herdr の起動時に、そのタブが復元されなかったとき（Herdr が異常終了し、セッションを復元できなかった場合など）。Herdr からどのタブがあるかを受け取れないときは、何も消しません
- `clear`（空にする）または `purge` を実行したとき

未保存データのバックアップもメモと一緒に消します。ただし `clear` では消しません。Herdr を終了して起動し直しても、復元されたタブのメモは残ります。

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
