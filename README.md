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

## 单 EXE 版（2.2.8-single.1）

Windows x64 的单文件版可单独放在任意目录。字体导入、游戏原版／自定义预览、字重处理、图集生成和补丁回读在内存中完成，不解压 DLL，不启动图集子程序，也不写设置、日志或字体缓存。关闭后需要重新选择字体和语言组。只在生成时创建明确指定的新 ZIP，不覆盖现有文件，不自动安装进游戏。读取大字体和扩展图集时需要更多内存。

从源码运行 `./build-single.ps1 -Test` 可生成 `dist/HD2FontMaker-2.2.8-single.1.exe`。该脚本使用 Go 1.27.4、MSYS2 UCRT64 的 GCC/CMake/Ninja 和 go-winres；构建依赖在开发机下载、校验和静态链接。运行成品不需要上述工具。也可使用 `--font <字体> --game <游戏目录> --languages tc --output <新 ZIP>` 调用同一生成流程；`--licenses` 将内置许可文本写至标准输出。

## 下载

从 [Releases 最新版](https://github.com/cainiao524/hd2-font-maker-go/releases/latest) 下载 `HD2-Font-Maker-<版本>-Windows.zip`（约 14 MB）。

- 将整个文件夹解压到游戏目录以外的可写位置，运行 `HD2FontMaker.exe`。
- 请保留 EXE 同目录的 DLL 和 `vendor` 文件夹。
- 不需要安装 Python、Go 或 WebView。

2.2.8-preview.5 把导入、字重和游戏槽位放在「字体应用」里。导入字体后，在「应用到 → 全局默认」把「正文（400 / 500）」设成字体 1，把「标题（700）」设成字体 2。若希望工具用字体 2 做出标题粗体，开启「匹配游戏字重」，标题选「自动适配」；选「原样」则保留字体 2 的字重。静态字形只调整一次，原生可变字体优先使用 `wght` 轴。

「游戏字体组」勾选导出范围。「应用到」选择简中、繁中、西文、俄语、日语或韩语，给当前组单独指定正文和标题；未单独设置的组沿用全局。具体游戏槽位是例外项：展开当前组的「字重槽位」可保持原版、改用另一档或直接选已导入字面。右侧「预览」显示这个槽位；切换语言不改导出勾选。西文九种界面语言共用一组，不能在同一份普通字体包里给英语、法语等分别指定不同贴图。韩语的两个原版槽位按各自原字体字重选档。

只选简中不会写西文或俄文图集。繁中、日语和韩语的导出规则会带上共用西文，界面会标明这部分。在「应用到 → 英语 / 西文共用 → 字重槽位」把三个槽位都设为「保持原版」，就能保留三张西文图集。各组原字体、贴图 ID、中文包回读结果见[游戏语言与图集对照](docs/LANGUAGE-ATLASES.zh-CN.txt)。

默认预览可翻页，含俄文大小写全部 66 个字母（包括 Ёё）、各西文语言样句、可见 Latin-1、Latin Extended-A/B、Latin Extended Additional 和标点等。旧默认样文自动更新，自己的样文保留；预览文字不决定导出字库。

撤销添加：在「字体应用 → 已导入字体」点文件右侧的「移除」。TTC/OTC 按整个文件移除；直接引用已移除字面的槽位回到自动，语言组优先保留仍在组内的字体，组内来源全部移除时恢复继承。可移除最后一份，再从空列表开始。下载的字体、导入缓存和已生成的 Mod 不会被删除。

移动或重命名程序目录时，请一起移动 `UserData`。从 2.2.8-preview.2 起，已导入的字体可以按内容从新目录恢复。如果没带上字体缓存，点「添加字体」重新选择原文件即可；一起选回两份会保留原来的字重分配。只添加其中一份时，仍然缺失的来源将从本次选择移除。

2.2.7-test8 是测试预发布，不作为最新版，也不替换 2.2.6 或更早的测试版。设为「保持原版」的槽位连图集一起保留原版，简中常规槽位默认 500。说明见 RELEASE_NOTES.md。

2.2.7-test7 是测试预发布，不作为最新版，也不替换 2.2.6 或更早的测试版。中日韩图集默认追加标准字表内的字，西文和俄文图集按原版位置重画，画不出的码位交给游戏回退。说明见 RELEASE_NOTES.md。

2.2.7-test6 是测试预发布，不作为最新版，也不替换 2.2.6 或更早的测试版。CFF/CFF2 字体里没有轮廓的非空白字形会从 cmap 去掉，让游戏回退到下一套字体。说明见 RELEASE_NOTES.md。

2.2.7-test5 是测试预发布，不作为最新版，也不替换 2.2.6 或更早的测试版。每种已选语言可以单独导入字体，字重槽位默认绑到 400、500 或 700。说明见 RELEASE_NOTES.md。

2.2.7-test4 是测试预发布，不作为最新版，也不替换 2.2.6 或更早的测试版。补字三项改成看得见的按钮，每条摘要跟在自己的标题旁边，槽位开关打开时表示使用自定义字体。说明见 RELEASE_NOTES.md。

2.2.7-test3 是测试预发布，不作为最新版，也不替换 2.2.6、2.2.7-test1 或 2.2.7-test2。它把俄文从西文里拆出来，给每种语言的每个字重单独的槽位，并给简体、繁体、日文、韩文三种补字方式。仍是普通 zip：EXE 旁边要有 DLL 和 `vendor`。没有做成单文件，也没有在运行时释放 DLL。说明见 RELEASE_NOTES.md。

2.2.7-test2 是测试预发布，不作为最新版，也不替换 2.2.6 或 2.2.7-test1。图集保持游戏原宽度并只在不够时加高。可选补全简体界面字库：无自定义字体时在原图下追加缺字，有自定义字体时用该字体重绘简体界面图集。本程序的产物尚未在游戏内验证。说明见 RELEASE_NOTES.md。

2.2.7-test1 是测试预发布，不作为最新版，也不替换 2.2.6。它限制图集宽度、补上字形间距和字距，并把 U+00A0 的字宽改成空格；只选简体中文时不再自动替换西文。游戏内显示尚未验证。说明见 RELEASE_NOTES.md。

2.2.6 的默认预览同时包含简体中文、繁体中文、日文、韩文和英文标语，以及 `Player G4 - 0123456789`。其他界面语言仍把自己的标语放在最前。设置里仍是旧默认示例的会自动换成新示例，自己改过的文字保持不变。说明文档提供简体中文、繁体中文、日文、韩文和英文。字体生成规则没有改动。本版没有在真实 Windows 上运行，也没有用包含中日韩字形的字体验证预览。游戏内显示仍未验证。

2.2.5 将构建工具链更新到 Go 1.27.4（2026-11-10 安全版本），界面框架更新到 MyGo 0.9.1。字重、轮廓、图集参数和打包规则没有改动，已有字体 Mod 不必为这次升级重新生成。窗口失焦时仍保持黄色强调色。生成过程中，步骤区域按整组变淡。游戏内显示仍未验证。

2.2.4 支持手动多选或同时拖入多个字体文件，只从所选文件中匹配同家族字重；文件列表和手动绑定随设置保存，重启可恢复。重新只选一个文件会清除上一批文件，同目录自动扫描保持关闭。保留 2.2.3 的温和加粗修正。

2.2.3 取消同目录字体自动扫描：只导入选中的文件，旧设置中的外部字体会在载入时清理。TTC／OTC 集合内部的字重继续自动匹配。修正重命名副本误入多字重模式，并降低合成加粗幅度，缓解小字号笔画粘连。应用修正需要重新生成字体 Mod。

2.2.2 增加「导入字体作为」：单个静态字体默认作为中等（500），自动生成细体和粗体；也可选择细体／常规（400），自动加粗生成中等和粗体，或选择粗体（700）。基准选择随字体保存，不同档位均从导入字体独立生成。字体集合内已有同族常规、中等、粗体时自动匹配对应字面。同步更新至 MyGo 0.7.4、Go 1.27.3。需要重新生成字体 Mod 才能应用修正，已有用户可保留 `UserData`。保留 2.2.1 的单字形失败回退与计数。

2.1.2 修复生成进度一直显示“—%”的问题，整体进度按阶段完成量推进，ZIP 验证成功后才到 100%。已有用户可保留 `UserData`。

2.1.1 修复同族补字图集与字体文件来源不一致，以及字体重新导入和缓存恢复时的家族、手动字重丢失。已有用户可保留 `UserData`；若旧配置误加入可变同族成员，请从原目录重新导入字体一次。图集修复需重新生成字体 Mod 才会生效。

## 使用

1. 选择 Helldivers 2 安装目录或其 `data` 文件夹。
2. 选择或拖入 TTF、OTF、TTC、OTC 字体。支持 Ctrl／Shift 多选，也可用「添加字体」逐份添加。要换掉整批文件，使用「替换已选字体」。
3. 选择要替换的游戏字体组：西文、简中、繁中、日文、韩文，按需加选表情和特殊符号。
4. 在「各字重使用的字体」选择三档来源。打开「匹配游戏字重」后，每档可选「自动适配」或「原样」。例如两份字体都是 500，粗体档选第二份并自动适配就会生成 700 标题。简中常规默认沿用 500，粗体沿用 700。「字重槽位」可针对某个游戏槽位改绑或保持原版。顶部可切换三档预览。
5. 填写 Mod 名称和输出 ZIP，点击「生成字体 ZIP」。默认名称跟随字体家族，手动修改后保留；底部会列出生成前仍缺少的步骤。
6. 用 Mod 管理器安装生成的 ZIP。

程序只读取所选游戏目录，不会启动、注入或修改游戏，也不会自动安装 Mod。界面语言只影响界面，不改变生成内容。

## 功能

- **完整替换**：保留源字体的完整字符表，支持简繁混排；同家族多字重模式先从其他已选字面补缺字，再回退到原游戏字体。
- **字重匹配**：所选文件或集合内同族多个字面自动选择对应的原生字重，只对仍不足的字重差进行合成加粗；可变字体使用自身字重轴。单个静态字体默认作为中等（500），可自选常规（400）或粗体（700），所选档位原样使用，其余档位自动生成；也可手动把某一行改回原样。
- **轮廓处理**：修复轮廓、清理边缘，与字重匹配分别开关。
- **格式保持**：保留目标字体的 TTF/CFF 格式、字体单位（UPM）以及原游戏字体的家族和样式注册。
- **图集输出**：生成 RGBA MTSDF 图集及全部 mip 层级。
- **原生组件**：Go 引擎 + [MyGo](https://github.com/egoist/mygo) 原生界面；Skia、HarfBuzz、msdf-atlas-gen 随包提供。
- **界面**：固定深色与黄色强调色，提供对照预览、可随窗口宽度切换的一至三栏布局、生成进度及完成面板，支持 14 种界面语言。
- **Mod 名称**：名称参与生成包的标识，不同名称可在管理器中分别保留；同一时间仍应只启用一套替换相同资源的字体 Mod。

## 注意事项

- 2.2.6 尚未做游戏内测试，也没有在真实 Windows 桌面上运行。预览中的中日韩文字没有用包含这些字形的字体验证。单字体字重匹配的输出有意不再与 2.0.0 逐字节一致。历史上的 2.0.0 曾在游戏版本 01.007.200 的简体中文、繁体中文、日文界面确认显示正常；那项结果不代表 2.2.6。本版没有修复字体引擎问题：无法安全回退的字体结构错误仍会失败，单个字形的原生轮廓运算失败仍按 2.2.1 回退该字形并继续。
- 合成字重遇到单个字形的原生轮廓运算错误时会回退该字形并继续生成；如果字体表、字形编码或整个文件无法安全回退，仍会报告失败。
- 字体版权归原作者所有，请只使用你有权使用的字体，并按其许可分享生成的 Mod。
- 发行包和源码不包含任何个人字体、游戏字体、游戏资源或预生成的字体 Mod。

## 验证

2.2.6 的多语言预览示例、说明文档，以及未验证的真实 Windows 和游戏内显示，见 [VALIDATION-2.2.6.zh-CN.txt](VALIDATION-2.2.6.zh-CN.txt)。

2.2.5 的工具链与 MyGo 升级、以及未验证的游戏内显示，见 [VALIDATION-2.2.5.zh-CN.txt](VALIDATION-2.2.5.zh-CN.txt)。

2.2.4 的多选导入、多文件拖放、重启恢复与原生字重预览验证见 [VALIDATION-2.2.4.zh-CN.txt](VALIDATION-2.2.4.zh-CN.txt)。

2.2.3 的导入范围、旧配置迁移、温和加粗和原生生成验证见 [VALIDATION-2.2.3.zh-CN.txt](VALIDATION-2.2.3.zh-CN.txt)。

2.2.2 的单字体基准选择、集合自动匹配、MyGo 升级和预览／生成回归验证见 [VALIDATION-2.2.2.zh-CN.txt](VALIDATION-2.2.2.zh-CN.txt)。2.2.1 的合成字重回退、Windows 构建和未完成的游戏内验证见 [VALIDATION-2.2.1.zh-CN.txt](VALIDATION-2.2.1.zh-CN.txt)。2.2.0 的单字体字重改动、变细回退和未完成的 Windows / 游戏内验证见 [VALIDATION-2.2.0.zh-CN.txt](VALIDATION-2.2.0.zh-CN.txt)。

2.1.2 的进度回归、真实资源生成、源码包重建和验证边界见 [VALIDATION-2.1.2.zh-CN.txt](VALIDATION-2.1.2.zh-CN.txt)。

2.1.1 的同族字体回归、原生图集生成、源码包重建与未验证项目见 [VALIDATION-2.1.1.zh-CN.txt](VALIDATION-2.1.1.zh-CN.txt)。2.1.0 的单字体兼容性比对等历史记录见 [VALIDATION-2.1.0.zh-CN.txt](VALIDATION-2.1.0.zh-CN.txt)。

与原 1.3 实现（前端 1.3.0 / 引擎 1.3.7）对照：两套测试字体的输出，13 张图集的全部 mip 层级逐字节一致；shaping、字形几何、advance 与 cmap 比对均无差异。

<details>
<summary>1.3.0-go.1 基线验证详情</summary>

最终冷生成未使用已生成结果缓存；五组主字体与符号全开，字重匹配和轮廓处理均开启。测试字体 A 用时 66.961 秒，测试字体 B 用时 114.517 秒。以上为本机单次观测，不是统计基准；不含字体导入和首次扫描游戏库存。

两套输出各包含 13 张图集，全部 mip 层级与 1.3 原实现逐字节一致；每套输出的图集 GPU 负载合计约 448 MiB，单张最大 4096×2048。

两套输出各通过 1,360 次 shaping 检查和 1,972 对 emitted geometry 检查；advance 差异为 0，cmap 缺失和多余均为 0。

完整字体审计：测试字体 A 和 B 各自完成 36 个资源槽位、17 对去重字体，分别检查 1,957,145 和 2,109,193 个 codepoint；精确空记录复核后没有未解决的语义项。

1.3 的 CFF 输出在少数已有墨迹的字形中，额外包含没有绘制指令的空 move/close 轮廓；Go 输出可能省略这些空轮廓。独立复核只接受这一编码差异，并确认在归一化闭合边后，其余全部绘制命令完全一致；有绘制边的零面积路径、轮廓方向或 signed area 变化仍按失败处理。GID、表压缩方式、字体二进制布局和 metadata 可以不同，字体文件本身并非逐字节一致。

</details>

完整记录：[VALIDATION-1.3.0-go.1.zh-CN.txt](VALIDATION-1.3.0-go.1.zh-CN.txt)（基线）、[VALIDATION.zh-CN.txt](VALIDATION.zh-CN.txt)（1.3.0-go.2 中文路径修复）。各版本改动见 [Releases](https://github.com/cainiao524/hd2-font-maker-go/releases)。

## 从源码构建

需要 Windows x64；本版使用 Go 1.27.4 构建和验证。

```powershell
.\build.ps1 -Go '<go.exe 路径>' -Test
```

脚本会运行 MyGo 模块测试，生成 `native_go/mygoapp/bin/HD2FontMaker.exe`，并把 `native_go/bin` 中的原生 DLL 和根目录 `vendor/` 中的图集工具复制到 EXE 旁边。运行全部测试用 `.\test.ps1 -Go '<go.exe 路径>'`。

本地生成 Windows 便携包、源码包和 SHA-256 清单用 `.\package.ps1 -Go '<go.exe 路径>'`；默认先运行完整测试。刚完成测试时可加 `-SkipBuild` 复用现有编译结果，脚本仍会检查版本与 ZIP 内容。输出位于 `dist/`。

- `native_go/`：字体引擎（Go 模块 `hd2font/native`）。
- `native_go/mygoapp/`：MyGo 界面（嵌套模块），界面翻译在 `locales/`。
- 可选的 Skia/HarfBuzz 原生库重建见 [native_go/SOURCE_BUILD.txt](native_go/SOURCE_BUILD.txt)。

## English

HD2 Font Maker builds a Helldivers 2 font replacement mod from a font you supply. It is a native Windows app (Go engine, MyGo UI, 14 interface languages) that reads the game folder read-only and writes a ZIP for your mod manager. Download published Windows builds from [Releases](https://github.com/cainiao524/hd2-font-maker-go/releases/latest); build from source with `.\build.ps1 -Go '<path-to-go.exe>' -Test`. Version 2.2.6 puts Simplified Chinese, Traditional Chinese, Japanese, Korean, and English in the default preview sample, keeps each other interface language's own slogan first, and replaces a saved copy of any previous default. Custom preview text is left unchanged. READMEs are published in those five languages. This build was not run on a real Windows desktop, and the CJK preview lines were not checked with a font that contains those outlines. Version 2.2.5 updates the toolchain to Go 1.27.4 (security release, 2026-11-10) and the UI framework to MyGo 0.9.1. Weight synthesis, outline processing, atlas parameters and packaging rules are unchanged, so an existing font mod does not need to be regenerated for this upgrade. The window keeps its yellow accent when inactive. While a mod is generating, the steps fade as one group. Selecting or dropping multiple files still matches compatible weights only within that explicit selection. The selection and manual assignments survive restarts. Importing one file replaces the previous batch. Neighboring files are never scanned; internal TTC/OTC faces still match automatically. Synthetic emphasis stays at the gentler 2.2.3 curve, and identical copies do not trigger family-based extra bolding. The app defaults lone static fonts to Medium (500), with a saved choice of Regular (400), Medium (500), or Bold (700). Collections with native Regular, Medium and Bold faces match automatically. In-game rendering has not been verified. Per-glyph fallback for a native path failure is unchanged from 2.2.1; a font structure that cannot fall back safely still fails the build. Single-font output remains intentionally different from 2.0.0.

## 许可

项目自有代码采用 [MIT 许可证](LICENSE)。第三方组件保留各自的许可证和署名，见 [native_go/THIRD-PARTY-NOTICES.txt](native_go/THIRD-PARTY-NOTICES.txt) 和 [native_go/LICENSES](native_go/LICENSES)。

其他语言版本与本文件放在同一目录。更新本页时，请一并修改 `README.md`、`README.zh-TW.md`、`README.ja.md`、`README.ko.md` 和 `README.en.md`。
