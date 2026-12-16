# herdr-memo

[English](README.md)

[Herdr](https://herdr.dev) のタブごとに貼れる付箋です。ショートカットキーでタブの右に細いメモペインを出し、同じキーで隠します。Claude Code や Codex を動かしながら、作業内容や次にやることを横に置いておけます。

![prefix+m でメモペインを表示・非表示する](docs/images/toggle.gif)

herdr-memo は個人開発の非公式プラグインで、Herdr 公式とは関係ありません。

## 特徴

- タブごとに 1 つのメモ。プレーンな Markdown のファイルで保存します
- 作業中のペインからフォーカスを奪いません。隠すとタブのレイアウトが元に戻ります
- 打つたびに自動で保存し、Herdr を再起動しても戻ります
- 幅をタブごとに記憶します。画面が狭いときは popup で開きます
- [vim のキー](#vim-のキー)で編集できます（設定でオン。Vim や Neovim は要りません）
- `append` でコマンドラインから追記できます（エージェントの hook からなど）
- 常駐プロセスはありません

## インストール

Herdr 0.9.5 以降（macOS・Linux）と Go 1.24 以降が必要です。

```sh
herdr plugin install YoshitsuguFujii/herdr-memo
```

Herdr がリポジトリをクローンし、`go build` を実行します。手元のクローンを使うときは、次のようにします。

```sh
git clone https://github.com/YoshitsuguFujii/herdr-memo
cd herdr-memo
go build -o bin/herdr-memo ./cmd/herdr-memo
herdr plugin link .
```

### キーバインド

Herdr を起動した状態で、`init` を 1 回実行します。Herdr の `config.toml` に `prefix+m`・`prefix+i`・`prefix+f` を足し、設定を読み込み直します。`config.toml` がすでにあれば、書く前にバックアップを取ります。すでに使われているキーは飛ばします。`prefix` は Herdr の prefix キーで、既定は `Ctrl-B` です。

```sh
herdr plugin action invoke init --plugin herdr-memo
```

<details>
<summary>うまくいったかを確かめる</summary>

結果はプラグインのログに残ります。

```sh
herdr plugin log list --plugin herdr-memo --limit 200 | jq -r '[.result.logs[] | select(.action_id == "init")] | last | .status, (.error, .stdout, .stderr | values)'
```

1 行目が状態です。`succeeded` なら、足したキー・飛ばしたキー・バックアップの場所が続きます。`failed` なら理由が続きます。`running` はまだ終わっていないので、読み直してください。`null` は、ログに `init` の記録が無いことを表します。

</details>

<details>
<summary><code>init</code> が足す設定（キーを変えるときは <code>~/.config/herdr/config.toml</code> を直します）</summary>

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

</details>

## 使い方

| キー | 操作 | 内容 |
|---|---|---|
| `prefix+m` | `herdr-memo.toggle` | メモペインを表示・非表示 |
| `prefix+i` | `herdr-memo.edit` | メモペインを表示し、フォーカスを移す。メモペインで押すと元のペインに戻る |
| `prefix+f` | `herdr-memo.popup` | 幅に関係なく、メモを popup で開く |
| `Esc` | | メモペインでは元のペインに戻り、popup では閉じる（vim のキーがオンなら、ノーマルモードのときだけ） |
| | `herdr-memo.show` / `herdr-memo.hide` | 表示だけ / 非表示だけ |

popup は `Esc` のほか、`toggle`・`popup`・`hide`・`edit` に割り当てたキー（既定では `prefix+m`・`prefix+f`・`prefix+i`）でも閉じます。

![prefix+i でメモを編集し、Esc で戻る](docs/images/edit.gif)

![prefix+f でメモを popup で開く](docs/images/popup.gif)

### 編集

- `Enter`・`Backspace`・`Delete`・矢印キー・`Home` / `End`・`PageUp` / `PageDown` が使えます。Emacs 風の `Ctrl-A` `Ctrl-E` `Ctrl-B` `Ctrl-F` `Ctrl-P` `Ctrl-N` `Ctrl-D` も使えます。`Tab` は空白 2 つを入れます。[vim のキー](#vim-のキー)がオンのとき、ノーマルモードと visual モードの `Ctrl-D` は半画面ずつ動き、`Ctrl-A` は `Home` になりません
- メモペインでは、Herdr の prefix キーは Herdr が受け取ります。メモに送るには 2 回押します
- 見出しは青の太字で、チェック済みの項目（`- [x]`）は薄く表示します
- クリックでカーソルが動き、ホイールで本文が動きます。ドラッグで文字を選ぶときや、Linux の端末で中クリックで貼り付けるときは、端末がマウスの報告を飛ばすキー（多くの端末では Shift、iTerm2 では Option）を押しながら操作します
- 日本語入力（IME）に対応しています

入力中にメモが外から変わったときや、保存に失敗したときも、入力した文は失われません。細かい動きは [docs/behavior_jp.md](docs/behavior_jp.md) にあります。

## vim のキー

[設定](#設定)で `vim = true` にすると使えます。

- メモはノーマルモードで始まります。最下行に `-- INSERT --` などのモードを出します
- `Esc` と `Ctrl-C` でノーマルモードに戻ります。ノーマルモードの `Esc` では元のペインに戻ります（popup では閉じます）。`Ctrl-C` はメモから出ません

| 種類 | キー |
|---|---|
| 入力 | `i` `a` `I` `A` `o` `O` `s` `S` `C` |
| 移動 | `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G`、`f` `F` `t` `T` と `;` `,`、半画面ずつの `Ctrl-D` `Ctrl-U` |
| 検索 | `/` のあとに文字を打って `Enter`。次と前は `n` `N`、カーソルの語は `*` |
| 操作 | `d` `c` `y` `>` `<`。後ろに移動かテキストオブジェクトを続けるか、2 つ重ねて行全体（`dd` `cc` `yy` `>>` `<<`） |
| テキストオブジェクト | `iw` `aw` `iW` `aW` `i"` `a"` `i'` `a'` `i(` `a(` `i[` `a[` `i{` `a{` |
| 編集 | `x` `X` `D` `Y` `p` `P` `r` `J` `~`、数を増減する `Ctrl-A` `Ctrl-X` |
| 取り消し | `u`、やり直しは `Ctrl-R`、直前の変更のくり返しは `.` |
| visual モード | 文字単位の `v`、行単位の `V`、矩形の `Ctrl-V`。直前の範囲を選び直す `gv` |
| コマンドライン | `:q` はメモから出る（メモペインだけのタブでは、`:q!` で閉じられることを案内するだけ）。`:q!` は横にあなたのペインがあればメモペインを隠し、メモペインだけのタブではタブを閉じる。`:wq` `:x` `:qa` なども `:q` と同じで、`!` を付けると `:q!` と同じ。`:w` は何もしない（打つたびに保存されるため） |

- 回数を指定できます: `3j`、`2dd`、`d2w`、`3.`
- `/` は正規表現ではなく、打った文字列をそのまま探します
- yank した文字は、システムのクリップボードにも入ります（OSC 52）
- 使えないもの: 終了と `:w` のほかの `:` のコマンド、名前付きのレジスタ、マクロ、マーク
- `Esc` のすぐ後に `O`・`^`・`[` を打つと、そのキーと続けて打ったキーが届かないことがあります。`Esc` のあとは少し間を空けてください

vim との違いや細かい動きは [docs/behavior_jp.md](docs/behavior_jp.md#vim-のキー) にあります。

## メモペインだけが残ったとき

ほかのペインが閉じてタブにメモペインだけが残ると、隠す操作をしても閉じません。閉じると Herdr がタブごと閉じ、メモも消えるためです。このときメモペインの最下行に案内が出ます。

- 作業を続けるなら、ペインを分けます
- 要らなければ、右上の `[x] Close tab` を 2 回クリックするか、vim のキーで `:q!` を打ってタブを閉じます。メモも消えます
- 最後のペインを閉じたら自動でタブも閉じたいときは、[設定](#設定)の `close_tab_when_only_memo_left` をオンにします

![メモだけ残ったタブを :q! で閉じる](docs/images/close.gif)

Herdr も通知を出しますが、出るかどうかは Herdr の `[ui.toast] delivery` の設定に従います（既定は off）。`close_tab_when_only_memo_left` がオンのときは、ペインが閉じたときの通知は出ません。詳しくは[タブの最後のペイン](docs/behavior_jp.md#タブの最後のペイン)を見てください。

## エージェントが書く欄

`pin` は、メモの一番上に、エージェントやスクリプトが書く欄を置きます。たとえば、そのタブで何をしているかを書いておけば、エージェントのセッションをいくつも開いていても、メモを開けば見分けられます。欄の終わりの行は、ペインの幅いっぱいの罫線で描きます。

```
## Task
ログインの不具合: トークンの更新をやり直す
<!-- end of pin -->
（ここから下のメモは、pin では変わりません）
```

| コマンド | すること |
|---|---|
| `pin` | 欄を出す。欄が無ければ標準出力には何も出さず、終了コード 3 で終わる。3 はほかの失敗では使わない |
| `pin <text>`・`pin -` | 欄を丸ごと、文か標準入力で置き換える。欄が無ければメモの上に作る。空の文なら欄を消す。`-` だけの文は、`--` の後ろでも標準入力から読む |
| `pin --clear` | 欄を消す |

herdr-memo は欄の中身を見ません。一部を変えたいときは、読んで、その部分を変えて、丸ごと書き戻します。そうすれば、欄に手で書き足した分も残ります。エージェントの hook から、セッションの最初のプロンプトやエージェントの計画で書き換えれば、作業に合わせて保てます。

欄は、`<!-- end of pin -->` の行より上のすべてです。この行が無ければ欄は無いものとし、新しい欄をメモの上に作ります。

例: 作者は Claude Code の hook で、欄をこう保っています。

```
## Task
ログインの不具合: トークンの更新をやり直す

Dir: ~/source/app

## タスクリスト
- [x] 1-1 再現する
- [ ] 1-2 直す
<!-- end of pin -->
```

- セッションの最初のプロンプトで、hook がプロンプトと作業ディレクトリを書き、プロンプトを短い要約に書き換えるよう Claude に頼みます。Claude は欄をファイルに書いて `pin - < ファイル` を実行します。
- その作業のチェックリストのファイルが編集されると、hook が `## タスクリスト` の節を、ファイルのチェックの行で置き換えます。

前の版では、`pin` の代わりに `task` と `task-hook` のコマンドがありました。`herdr-memo task-hook` を実行する Claude Code の hook が残っていると、プロンプトのたびに失敗するので、Claude Code の設定から外してください。前の欄の `<!-- end of task -->` の行はただの文として残ります。欄として使い続けるには、その行を `<!-- end of pin -->` に書き換えてください。更新の前から開いていたメモのペインは、閉じて開き直してください。前の版の画面は、入力中に外から欄が書かれると、入力した文を欄に入れてしまい、次の `pin` でその文が置き換わります。

## 設定

herdr-memo の設定は、`herdr plugin config-dir herdr-memo` が出すフォルダの `config.toml` に書きます。

```toml
vim = true
close_tab_when_only_memo_left = true
```

| 設定 | 既定 | 内容 | 効くとき |
|---|---|---|---|
| `vim` | `false` | [vim のキー](#vim-のキー)で編集する | 次にメモペインか popup を開いたとき |
| `close_tab_when_only_memo_left` | `false` | タブであなたの最後のペインが閉じたら、メモペインがタブを閉じる（[メモペインだけが残ったとき](#メモペインだけが残ったとき)） | 保存してすぐ |

> [!WARNING]
> `close_tab_when_only_memo_left = true` にすると、メモペインを出しているタブでも、最後のペインを閉じたときに、そのタブのメモが確認や通知なしに消えます。

キーの割り当て（[キーバインド](#キーバインド)）と通知の出し方（`[ui.toast]`）は、Herdr の `config.toml` で決めます。

## コマンドライン

実行ファイルは、プラグインのフォルダにある `bin/herdr-memo` です。Herdr のペインの中で実行すると、そのペインのタブのメモを対象にします。別のタブは `--tab <tab_id>` で指定します。

```sh
alias herdr-memo="$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo"
herdr-memo append "レビュー待ち"
```

| コマンド | 内容 |
|---|---|
| `toggle`、`show`、`hide`、`edit`、`popup` | 同じ名前の操作と同じ |
| `append <text>` | メモの末尾に 1 行足す。`--` より後ろの文字は書いたとおりに扱う |
| `pin [<text> \| - \| --clear]` | [メモの一番上の欄](#エージェントが書く欄)を出す・置き換える。`--` より後ろの文字は書いたとおりに扱う。ただし `-` だけの文は標準入力から読む |
| `clear` | メモを空にする |
| `list` | この Herdr のセッションのメモを最初の行（欄があればその中身）と一緒に一覧にし、未保存データのバックアップも並べる |
| `path` | メモのファイルのパスを出す（ほかのエディタで開くため） |
| `purge` | すべてのセッションのメモとバックアップを消す。消す前に確認し、`--yes` で確認を省く |

![append でコマンドラインからメモに追記する](docs/images/append.gif)

## データの保存先

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   （既定は ~/.local/state/herdr/plugins/herdr-memo/）
  memos/<session>/<workspace>_<tab>.md      メモ
  memos/<session>/.<workspace>_<tab>.unsaved-*.md   保存できなかった文のバックアップ
  tabs/<session>/<workspace>_<tab>.json     メモペインの ID と幅
```

- `<session>` は `default` か、名前付きの Herdr のセッションの名前です
- ファイルは `0600`、フォルダは `0700` で作ります。保存の途中で落ちても、壊れたファイルは残りません

メモは次のときに消えます。保存できなかった文のバックアップも一緒に消えます（`clear` を除く）。

- タブ、またはそのタブを含むワークスペースが閉じたとき。メモペインを隠している間に、タブの最後のペインを閉じたときや、そのシェルが終わったときも含みます
- Herdr の起動時に、そのタブが復元されなかったとき
- `clear` か `purge` を実行したとき

Herdr を終了して起動し直しても、復元されたタブのメモは残ります。

## 制限

- popup は常に画面の中央に出ます。Herdr 0.9.5 には popup の位置を決める手段がありません
- Herdr が保存したセッションを失って一から起動すると、以前の最初のタブのメモが、新しい最初のタブに出ることがあります。Herdr には、再起動をまたいでタブを見分ける値がないためです
- Windows には対応していません

## アンインストール

Herdr はプラグインをアンインストールしても状態のフォルダを残すので、メモを残したくなければ先に消してください。`purge` は、開いているかもしれないメモペインの記録（ペインの ID と幅）を残すので、何も残したくなければ、その前にメモペインを隠します。

```sh
bin/herdr-memo purge
herdr plugin uninstall herdr-memo
```

最後に、Herdr の `config.toml` からキーバインドを外します。

## 開発

```sh
go test ./...
```

`scripts/` には、隔離した Herdr のサーバーで動かす検証用スクリプトがあります。実行のしかたは各スクリプトの先頭にあります。渡したラッパーが、サーバーのソケットをラッパー自身のフォルダの中に置いていない場合、スクリプトは何もせずに終わります。

## ライセンス

MIT
