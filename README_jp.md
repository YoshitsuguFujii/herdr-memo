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

## タブで何をしているかを書く

`task` は、そのタブで何の対応をしているかを、メモの一番上の欄に書きます。エージェントのセッションをいくつも開いていても、メモを開けば見分けられます。欄の最後の行は、ペインの幅いっぱいの罫線で描きます。

```
## Task
ログインの不具合: トークンの更新をやり直す
Dir: ~/source/app
- [x] 1-1 再現する
- [ ] 1-2 直す
<!-- end of task -->
（ここから下のメモは、task では変わりません）
```

欄として扱うのは、メモの 1 行目が `## Task`（前の版が書いた `## Task: <ディレクトリ>` も）で、`<!-- end of task -->` の行があるときだけです。そうでなければ、メモの上に欄を足し、メモは何も置き換えません。

Claude Code の hook にすると、欄がセッションに合わせて変わります。

- `UserPromptSubmit`: セッションの最初のプロンプトをそのまま欄に書き、その下の `Dir:` の行にセッションの作業ディレクトリを書きます。Claude には、プロンプトを 1〜2 行の要約で書き換えるよう伝えます。同じセッションの 2 回目からのプロンプトでは欄を変えず、新しいセッション（`/clear` のあとも含む）で欄をまるごと置き換えます
- `PostToolUse`（`Edit`・`Write`・`MultiEdit`）: Claude が `tasklist.md` という名前のファイルを書き換えると、その中のチェックリストをディレクトリの下に写します。写すのは行頭の `- [ ]`・`- [x]` の行で、字下げした行とコードブロックの中は除きます。ファイルでチェックを付けると、メモでも付きます

`task` は文だけを書き換え、ディレクトリとチェックリストは残します。`~/.claude/settings.json` に次を足します。

```json
{
  "hooks": {
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "[ -z \"$HERDR_PANE_ID\" ] || \"$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo\" task-hook || exit 1"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit",
        "hooks": [
          {
            "type": "command",
            "command": "[ -z \"$HERDR_PANE_ID\" ] || \"$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo\" task-hook || exit 1"
          }
        ]
      }
    ]
  }
}
```

Herdr の外では、hook は何もしません。`|| exit 1` は、hook が失敗してもプロンプトを止めないためのものです。Claude Code は終了コード 2 の hook でプロンプトを捨てますが、herdr-memo は知らないコマンドに 2 を返します。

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
| `task <text>` | [メモの一番上の欄](#タブで何をしているかを書く)を書き換える。`--` より後ろの文字は書いたとおりに扱う |
| `task-hook` | 標準入力から Claude Code の hook のイベントを読み、セッションの最初のプロンプトか、書き換えた `tasklist.md` のチェックリストを欄に書く |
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
