<p align="center"><a href="README.md">简体中文</a> | <strong>繁體中文</strong> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a> | <a href="README.en.md">English</a></p>

<p align="center">
  <img src="native_go/mygoapp/icons/app.png" width="96" height="96" alt="">
</p>

<h1 align="center">HD2 Font Maker</h1>

<p align="center">
  用你自己的字型，產生絕地戰兵2 的字型替換 Mod。<br>
  Windows 原生程式 · 14 種介面語言 · 不需要 Python
</p>

<p align="center">
  <a href="https://github.com/cainiao524/hd2-font-maker-go/releases/latest"><img src="https://img.shields.io/github/v/release/cainiao524/hd2-font-maker-go?label=%E4%B8%8B%E8%BD%BD" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cainiao524/hd2-font-maker-go" alt="MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-0078d4" alt="Windows x64">
</p>

<p align="center">
  <img src="docs/screenshot.png" width="760" alt="HD2 Font Maker 2.1.0 介面範例（示範路徑與字型）">
</p>

## 下載與使用

下載 [Windows x64 單一執行檔 HD2FontMaker.exe](https://github.com/cainiao524/hd2-font-maker-go/releases/latest/download/HD2FontMaker.exe)，放在遊戲目錄以外可寫入的資料夾。自 2.2.8 起，Windows 版只提供這個 EXE，不需 DLL、`vendor`、Python 或 Go。字型與遊戲原始資源由你提供。關閉後不保留設定或匯入的字型，不會在執行時解壓元件。

1. 選擇 Helldivers 2 安裝目錄或 `data`，匯入或拖入 TTF、OTF、TTC、OTC。可在清單移除任一檔案，不會刪除原檔。
2. 勾選要輸出的遊戲字型組。**可以一次匯入多個字型**：程式讀取字型內部的資訊（不看檔名），把簡中、繁中、日文、韓文和西文字型分給對應語言，粗體用於標題；認不出語言的當作通用字型。只匯入兩個通用字型時，第一個用於正文，第二個用於標題。
3. 在「字型套用」表格查看或修改：每列是一種語言，兩格分別是正文（400／500）和標題（700）；「全部語言」一列統一設定。沒有粗體檔時自動加粗一次並註明；「→ 原樣」保留來源字重；可變字型優先用原生字重軸。表格下方的「字重槽位」只覆蓋指定槽位；「保持原版」會連同對應圖集保留。點語言名可預覽該組。
4. 產生 ZIP，用 Mod 管理器安裝。預設在 **EXE 旁邊** 輸出 `HD2-Custom-Font.zip`；已有同名檔就用 `HD2-Custom-Font (2).zip` 等。也可另選新路徑，不會覆寫已有檔案。

**兩個可選開關：**「自動縮放字形」預設開啟，把偏大的字型縮小到遊戲字型的大小；關閉後保留原來的大小，像素字型可能更清晰，但字母可能撐滿按鍵框，上下行可能貼近。「高壓縮圖集（BC7）」預設關閉，在「依字型補字」裡；開啟後，中日韓介面會收錄字型裡的所有字，而不只是常用字，產生較慢，筆畫邊緣可能略有失真。

只選簡中會替換兩張簡中圖集，不會動俄文或西文。繁中、日文、韓文各預設含三張共用西文圖集；在西文組把三個槽位都設為保持原版即可排除它們。九種西文介面共用同一組圖集。大型字型與補字需要較多記憶體。

從原始碼執行 `.\test.ps1`，再執行 `.\package.ps1 -SkipBuild`；唯一的發行附件為 `dist/HD2FontMaker.exe`。`--licenses` 會輸出內嵌授權文字。[建置說明](native_go/SOURCE_BUILD.txt) · [圖集對照](docs/LANGUAGE-ATLASES.zh-CN.txt) · [驗證紀錄](docs/validation/VALIDATION-2.2.12.zh-CN.txt) · [所有驗證紀錄](docs/validation/README.md) · [版本紀錄](RELEASE_NOTES.md) · [MIT 授權](LICENSE)。本版未逐一進遊戲驗收。

## 致謝

- [Super Font Pack](https://www.nexusmods.com/helldivers2/mods/18851)（原名 CJK Font Fix，作者 MiniStry0fScience，Nexus Mods）：2.2.10 的常用字範圍和圖集排列密度以它作對照。本專案未使用其檔案。
- [@BitterG](https://github.com/BitterG)：大字庫 CFF1 支援（[#18](https://github.com/cainiao524/hd2-font-maker-go/pull/18)）。
