<p align="center"><a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a> | <strong>English</strong></p>

<p align="center">
  <img src="native_go/mygoapp/icons/app.png" width="96" height="96" alt="">
</p>

<h1 align="center">HD2 Font Maker</h1>

<p align="center">
  Build a Helldivers 2 font replacement mod from your own font.<br>
  Native Windows app · 14 interface languages · No Python required
</p>

<p align="center">
  <a href="https://github.com/cainiao524/hd2-font-maker-go/releases/latest"><img src="https://img.shields.io/github/v/release/cainiao524/hd2-font-maker-go?label=%E4%B8%8B%E8%BD%BD" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cainiao524/hd2-font-maker-go" alt="MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-0078d4" alt="Windows x64">
</p>

<p align="center">
  <img src="docs/screenshot.png" width="760" alt="HD2 Font Maker 2.1.0 interface example (demo paths and fonts)">
</p>

## Download and use

Download [HD2FontMaker.exe for Windows x64](https://github.com/cainiao524/hd2-font-maker-go/releases/latest/download/HD2FontMaker.exe) and put it in a writable folder outside the game. Windows releases from 2.2.8 onward ship just this executable. No DLLs, helper programs, Python, Go, or saved settings are needed. Supply your own fonts and local Helldivers 2 game files.

1. Select the game installation or its `data` folder. Add or drop one or more TTF, OTF, TTC or OTC files. Remove any file from the imported list without deleting the original.
2. Select the game font groups to export. **You can import several fonts at once**: the program reads what the files contain, not their names, and gives Simplified Chinese, Traditional Chinese, Japanese, Korean and Western fonts to their own languages, with bold faces for titles. Fonts made for no particular language serve all of them. With just two such fonts, the first is used for body text and the second for titles.
3. Check or change the result in the **Apply fonts** table: one row per language, with body (400/500) and title (700) cells, and an "All languages" row for a common choice. Without a bold file the title is thickened once and marked. "→ As drawn" keeps the source weight; variable fonts use their own weight axis. Weight slots below the table override one slot only, and keeping an original slot preserves its font and atlas. Click a language name to preview it.
4. Generate the ZIP and install it using your mod manager. The default is `HD2-Custom-Font.zip` **beside the EXE**, followed by `HD2-Custom-Font (2).zip`, etc. You can choose another new file; existing files are never overwritten. Font data and settings last for the current session only.

**Two options:** *Scale oversized fonts automatically* is on by default and scales fonts larger than the game's down to match. Off keeps their own size: pixel fonts may look sharper, but letters can fill key caps and lines can sit close together (`--fit-size=false` on the command line). *High compression (BC7)* is off by default and sits under *Fill from your font*. On, Chinese, Japanese and Korean UIs hold every character in your fonts instead of everyday ones only; generation takes longer and stroke edges may be slightly distorted (`--bc7`).

Simplified Chinese alone replaces two Chinese atlases; Russian is separate. Traditional Chinese, Japanese and Korean each include the three shared Western atlases by default. Keep all three Western slots original to omit those atlases. Nine Western interface languages share the same atlases. [Language and atlas reference (Chinese)](docs/LANGUAGE-ATLASES.zh-CN.txt).

## Build and verify

Run `.\test.ps1` then `.\package.ps1 -SkipBuild`; the sole release asset is `dist/HD2FontMaker.exe`. For CLI export use `--font <file> --game <folder> --languages sc` with optional `--output <new zip>`. Use `--licenses` for embedded notices. Large fonts and atlases require additional RAM. Only share fonts and mods you may redistribute.

[Build requirements](native_go/SOURCE_BUILD.txt) · [2.2.12 validation (Chinese)](docs/validation/VALIDATION-2.2.12.zh-CN.txt) · [All validation reports](docs/validation/README.md) · [Release history](RELEASE_NOTES.md) · [MIT license](LICENSE). Game patch contents were checked offline; this release has not been tested in every in-game screen or language.

## Credits

- [Super Font Pack](https://www.nexusmods.com/helldivers2/mods/18851) (formerly CJK Font Fix, by MiniStry0fScience on Nexus Mods): the reference for the everyday character range and atlas density in 2.2.10. None of its files are used here.
- [@BitterG](https://github.com/BitterG): CFF1 support for very large fonts ([#18](https://github.com/cainiao524/hd2-font-maker-go/pull/18)).
