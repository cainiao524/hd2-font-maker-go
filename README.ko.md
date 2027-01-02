<p align="center"><a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.ja.md">日本語</a> | <strong>한국어</strong> | <a href="README.en.md">English</a></p>

<p align="center">
  <img src="native_go/mygoapp/icons/app.png" width="96" height="96" alt="">
</p>

<h1 align="center">HD2 Font Maker</h1>

<p align="center">
  가지고 있는 글꼴로 헬다이버즈 2 글꼴 교체 모드를 만듭니다.<br>
  Windows 네이티브 프로그램 · 인터페이스 언어 14종 · Python 불필요
</p>

<p align="center">
  <a href="https://github.com/cainiao524/hd2-font-maker-go/releases/latest"><img src="https://img.shields.io/github/v/release/cainiao524/hd2-font-maker-go?label=%E4%B8%8B%E8%BD%BD" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cainiao524/hd2-font-maker-go" alt="MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-0078d4" alt="Windows x64">
</p>

<p align="center">
  <img src="docs/screenshot.png" width="760" alt="HD2 Font Maker 2.1.0 화면 예시(데모 경로와 글꼴)">
</p>

## 다운로드 및 사용법

[Windows x64용 HD2FontMaker.exe](https://github.com/cainiao524/hd2-font-maker-go/releases/latest/download/HD2FontMaker.exe)를 게임 폴더 밖의 쓰기 가능한 폴더에 두세요. 2.2.8부터 Windows 배포 파일은 이 EXE 하나입니다. DLL, 보조 프로그램, Python, Go를 따로 설치할 필요가 없습니다. 사용할 글꼴과 게임 데이터는 직접 선택합니다. 종료하면 설정과 가져온 글꼴은 저장되지 않습니다.

1. 게임 설치 폴더 또는 `data` 폴더를 선택하고 TTF, OTF, TTC, OTC 파일을 하나 이상 추가하거나 끌어 놓으세요. 목록에서 제거해도 원본 파일은 삭제되지 않습니다.
2. 출력할 언어 그룹을 고르세요. **글꼴 여러 개를 한 번에 가져올 수 있습니다.** 파일 이름이 아니라 글꼴 내용을 읽어 간체, 번체, 일본어, 한국어, 서양 글꼴을 해당 언어에 배정하고 굵은 글꼴은 제목에 씁니다. 언어를 알 수 없는 글꼴은 공용으로 씁니다. 공용 글꼴이 두 개뿐이면 첫 번째는 본문, 두 번째는 제목에 쓰입니다.
3. 글꼴 적용 표에서 확인하거나 바꾸세요. 한 줄이 한 언어이며 본문(400/500)과 제목(700) 두 칸이 있고, "모든 언어" 줄에서 한꺼번에 정할 수 있습니다. 굵은 파일이 없으면 한 번만 굵게 만들고 표시합니다. "→ 원래 굵기"는 원본 굵기를 유지하고, 가변 글꼴은 자체 굵기 축을 씁니다. 표 아래의 개별 슬롯을 원본으로 유지하면 해당 게임 글꼴과 아틀라스가 모두 보존됩니다. 언어 이름을 누르면 미리 볼 수 있습니다.
4. ZIP을 생성해 모드 관리자로 설치하세요. 기본 출력은 **EXE와 같은 폴더**의 `HD2-Custom-Font.zip`입니다. 파일이 있으면 `HD2-Custom-Font (2).zip` 등으로 저장합니다. 다른 새 파일도 지정할 수 있으며 기존 파일을 덮어쓰지 않습니다.

**두 가지 선택 옵션:** "큰 글꼴 자동 축소"는 기본으로 켜져 있으며 게임 글꼴보다 큰 글꼴을 같은 크기로 줄입니다. 끄면 원래 크기를 유지해 픽셀 글꼴이 더 선명해질 수 있지만, 글자가 키 표시 칸을 꽉 채우거나 줄 간격이 좁아질 수 있습니다. "아틀라스 고압축 (BC7)"은 기본으로 꺼져 있으며 "글꼴로 글자 보충" 안에 있습니다. 켜면 한중일 UI에 자주 쓰는 문자뿐 아니라 글꼴의 모든 문자를 포함합니다. 생성 시간이 길어지고 획의 가장자리가 약간 왜곡될 수 있습니다.

간체 중국어만 선택하면 간체 아틀라스 두 장만 바뀝니다. 번체 중국어, 일본어, 한국어에는 기본적으로 공용 서양어 아틀라스 세 장이 포함됩니다. 서양어 슬롯 세 개를 원본 유지로 설정하면 제외됩니다. 러시아어는 별도 그룹입니다. 큰 글꼴과 아틀라스에는 더 많은 메모리가 필요합니다.

소스에서는 `.\test.ps1` 실행 후 `.\package.ps1 -SkipBuild`로 확인하세요. 배포 파일은 `dist/HD2FontMaker.exe` 하나입니다. `--licenses`로 내장 라이선스를 확인할 수 있습니다. [빌드 안내](native_go/SOURCE_BUILD.txt) · [언어와 아틀라스](docs/LANGUAGE-ATLASES.zh-CN.txt) · [검증 기록](docs/validation/VALIDATION-2.2.12.zh-CN.txt) · [전체 검증 기록](docs/validation/README.md) · [변경 이력](RELEASE_NOTES.md) · [MIT](LICENSE). 이 버전의 모든 언어와 화면을 게임 안에서 확인하지는 않았습니다.

## 감사의 말

- [Super Font Pack](https://www.nexusmods.com/helldivers2/mods/18851)(이전 이름 CJK Font Fix, 제작자 MiniStry0fScience, Nexus Mods): 2.2.10의 상용 문자 범위와 아틀라스 배치 밀도를 정할 때 참고했습니다. 파일은 사용하지 않았습니다.
- [@BitterG](https://github.com/BitterG): 대형 글꼴의 CFF1 지원([#18](https://github.com/cainiao524/hd2-font-maker-go/pull/18)).
