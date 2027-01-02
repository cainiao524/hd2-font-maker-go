<p align="center"><a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <strong>日本語</strong> | <a href="README.ko.md">한국어</a> | <a href="README.en.md">English</a></p>

<p align="center">
  <img src="native_go/mygoapp/icons/app.png" width="96" height="96" alt="">
</p>

<h1 align="center">HD2 Font Maker</h1>

<p align="center">
  自分のフォントで、ヘルダイバー2 のフォント置換 Mod を作ります。<br>
  Windows ネイティブアプリ · 表示言語 14 種類 · Python 不要
</p>

<p align="center">
  <a href="https://github.com/cainiao524/hd2-font-maker-go/releases/latest"><img src="https://img.shields.io/github/v/release/cainiao524/hd2-font-maker-go?label=%E4%B8%8B%E8%BD%BD" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cainiao524/hd2-font-maker-go" alt="MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-0078d4" alt="Windows x64">
</p>

<p align="center">
  <img src="docs/screenshot.png" width="760" alt="HD2 Font Maker 2.1.0 の画面例（デモ用のパスとフォント）">
</p>

## ダウンロードと使い方

[Windows x64 用 HD2FontMaker.exe](https://github.com/cainiao524/hd2-font-maker-go/releases/latest/download/HD2FontMaker.exe) を、ゲームの外にある書き込み可能なフォルダーに置いてください。2.2.8 以降の Windows 版はこの EXE 一本で動作します。DLL、補助ツール、Python、Go は不要です。ゲームのデータと使用するフォントはご自身で指定してください。設定とフォントは終了時に破棄されます。

1. ゲームのインストール先または `data` を選び、TTF、OTF、TTC、OTC を追加します。複数ファイルをドラッグできます。リストから外しても元のファイルは削除されません。
2. 出力する言語グループを選びます。**複数のフォントを一度に読み込めます**。ファイル名ではなくフォントの内容から判断し、簡体字・繁体字・日本語・韓国語・欧文フォントをそれぞれの言語に、太字を見出しに割り当てます。言語を特定できないものは共通フォントとして扱います。共通フォントが 2 つだけなら、1 つ目が本文、2 つ目が見出しになります。
3. 「フォント割り当て」の表で確認・変更できます。1 行が 1 言語で、本文（400／500）と見出し（700）の 2 マスです。「全言語」の行で一括指定できます。太字ファイルがない場合は一度だけ太くし、その旨を表示します。「→ そのまま」は元の太さを保ち、可変フォントは自身のウェイト軸を使います。表の下の個別スロットをオリジナルのままにするとフォントとアトラスを両方保持します。言語名を押すとプレビューします。
4. ZIP を生成し、Mod マネージャーで導入してください。既定では **EXE と同じフォルダー** に `HD2-Custom-Font.zip` を作成します。既存の場合は `HD2-Custom-Font (2).zip` などになり、上書きしません。別の新規ファイルも指定できます。

**2 つのオプション：**「大きいフォントを自動で縮小する」は既定でオンで、ゲームのフォントより大きいフォントを同じ大きさに縮小します。オフにすると本来の大きさを保ち、ドットフォントは鮮明になることがありますが、文字がキー表示の枠いっぱいになったり行間が詰まったりする場合があります。「アトラスの高圧縮（BC7）」は既定でオフで、「フォントから文字を補充」の中にあります。オンにすると、中国語・日本語・韓国語の UI によく使う文字だけでなくフォントの全文字を収録します。生成に時間がかかり、輪郭がわずかに乱れることがあります。

簡体字のみなら簡体字用のアトラス 2 枚だけを変更します。繁体字・日本語・韓国語では共通の欧文アトラス 3 枚も対象です。欧文の 3 スロットをすべてオリジナルに設定すれば除外できます。ロシア語は別グループです。大きなフォントではメモリ使用量が増えます。

ソースからは `.\test.ps1`、続いて `.\package.ps1 -SkipBuild` を実行します。配布対象は `dist/HD2FontMaker.exe` のみです。`--licenses` でライセンスを表示できます。[ビルド手順](native_go/SOURCE_BUILD.txt) · [アトラス対応表](docs/LANGUAGE-ATLASES.zh-CN.txt) · [検証記録](docs/validation/VALIDATION-2.2.12.zh-CN.txt) · [検証記録一覧](docs/validation/README.md) · [変更履歴](RELEASE_NOTES.md) · [MIT](LICENSE)。本版の全言語・全画面でのゲーム内表示は未検証です。

## 謝辞

- [Super Font Pack](https://www.nexusmods.com/helldivers2/mods/18851)（旧称 CJK Font Fix、作者 MiniStry0fScience、Nexus Mods）：2.2.10 の常用文字の範囲とアトラスの配置密度の参考にしました。ファイルは使用していません。
- [@BitterG](https://github.com/BitterG)：大規模フォントの CFF1 対応（[#18](https://github.com/cainiao524/hd2-font-maker-go/pull/18)）。
