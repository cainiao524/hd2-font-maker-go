<p align="center"><strong>简体中文</strong> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a> | <a href="README.en.md">English</a></p>

<p align="center">
  <img src="native_go/mygoapp/icons/app.png" width="96" height="96" alt="">
</p>

<h1 align="center">HD2 Font Maker</h1>

<p align="center">
  用你自己的字体，生成 Helldivers 2 字体替换 Mod。<br>
  Windows 原生程序 · 14 种界面语言 · 无需 Python
</p>

<p align="center">
  <a href="https://github.com/cainiao524/hd2-font-maker-go/releases/latest"><img src="https://img.shields.io/github/v/release/cainiao524/hd2-font-maker-go?label=%E4%B8%8B%E8%BD%BD" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cainiao524/hd2-font-maker-go" alt="MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-0078d4" alt="Windows x64">
</p>

<p align="center">
  <img src="docs/screenshot.png" width="760" alt="HD2 Font Maker 2.1.0 界面示例（演示路径与字体）">
</p>

## 下载与生成

从 [GitHub 最新发行版](https://github.com/cainiao524/hd2-font-maker-go/releases/latest/download/HD2FontMaker.exe) 下载 **HD2FontMaker.exe**。放在游戏安装目录以外的可写文件夹，双击运行。自 2.2.8 起 Windows x64 只发行一个 EXE，不需要 DLL、`vendor`、Python、Go 或另装运行库。字体和游戏数据由你选择，程序不会联网下载它们。

1. 选择 Helldivers 2 安装目录或 `data` 文件夹。导入或拖入一份或多份 TTF、OTF、TTC、OTC；可在「已导入字体」逐份移除，不删除源文件。
2. 在「游戏字体组」勾选要输出的语言。**可以一次导入多个字体**：程序读取字体内部的信息（不看文件名），把简中、繁中、日文、韩文和西文字体分给对应语言，粗体用于标题；认不出语言的当作通用字体。只导入两个通用字体时，第一个用于正文，第二个用于标题。
3. 在「字体应用」表格查看或修改：每行是一种语言，两格分别是 **正文（400 / 500）** 和 **标题（700）**；「全部语言」一行统一设置。没有粗体文件时自动加粗一次并注明；「→ 原样」保留所选字面，不调整粗细；可变字体优先使用自身的 `wght` 轴。展开「字重槽位」只覆盖指定槽；「保持原版」同时保留游戏字体及对应图集。简中正文原版是 500。点语言名可预览该组。
4. 点击「生成字体 ZIP」。默认输出到 **EXE 所在目录**：`HD2-Custom-Font.zip`，同名已存在时使用 `HD2-Custom-Font (2).zip` 等。也可手动指定其他新 ZIP；不会覆盖现有文件或写入游戏目录。「打开输出目录」定位刚生成的包。
5. 用你的 Mod 管理器导入该 ZIP。程序本身不安装 Mod。关闭后字体与选项不保留；启动、预览与生成不会写设置、字体缓存或解压运行组件。处理较大字体、补字和图集时需要更多内存。

**两个可选开关**

- **自动缩放字形**（默认开启）：偏大的字体缩小到游戏字体的大小。关闭后保留字体原来的大小，像素字体可能更清晰，但字母可能撑满按键框，上下行可能贴近。命令行为 `--fit-size=false`。
- **高压缩图集（BC7）**（默认关闭，在「按字体补字」里）：中日韩界面收录字体里的所有字，而不只是常用字；单张图集连 mip 最多约 127 MiB，放不下时先舍弃罕用字。生成较慢，笔画边缘可能略有失真。命令行为 `--bc7`。

## 哪些语言会共用图集？

| 勾选范围 | 默认替换图集（原版 build 25480438） |
| --- | --- |
| 只选简中 | 简中 2 张；不写西文或俄文 |
| 只选繁中、日语或韩语之一 | 该组 2 张 + 共用西文 3 张 |
| 只选俄语 | 俄文 2 张 |
| 只选西文 | 西文 3 张；九种西文界面共用 |

若繁中、日语或韩语包要保留西文，在「字体应用 → 字重槽位」选择「英语 / 西文共用」，把三个西文槽都设为「保持原版」。西文保留原版字位和 1024 宽度重绘；所选字体的字母放不进原版字格时，移到下方加高的行。简中字体用于繁中时不会转码：字体提供已有字形，其余可从原版字体补齐。同一 ZIP 不能给共用一张贴图的西文界面分别替换贴图。[语言、原版字体、图集 ID 与 UI 用例](docs/LANGUAGE-ATLASES.zh-CN.txt)

## 源码与验证

```powershell
.\test.ps1       # 静态链接，运行两个 Go 模块的测试及 vet
.\package.ps1 -SkipBuild   # 核对 dist/HD2FontMaker.exe，返回唯一的发行附件
```

本机命令行也可使用 `HD2FontMaker.exe --font <字体> --game <游戏目录> --languages sc`；可选 `--output <新 ZIP>`。仅传 `--font` 会打开预览界面。`--licenses` 输出内置许可。请只分发你有权分享的字体或 Mod。

[构建说明](native_go/SOURCE_BUILD.txt) · [2.2.12 验证记录](docs/validation/VALIDATION-2.2.12.zh-CN.txt) · [全部验证记录](docs/validation/README.md) · [历史发布说明](RELEASE_NOTES.md) · [MIT 许可](LICENSE)。使用者的游戏内 A/B 已确认标题不会自行加粗；本版的补丁已离线回读，未做逐语言游戏内验收。

## 致谢

- [Super Font Pack](https://www.nexusmods.com/helldivers2/mods/18851)（原名 CJK Font Fix，作者 MiniStry0fScience，Nexus Mods）：2.2.10 的常用字范围和图集排列密度以它作对照。本项目未使用其文件。
- [@BitterG](https://github.com/BitterG)：大字库 CFF1 支持（[#18](https://github.com/cainiao524/hd2-font-maker-go/pull/18)）。
