# HD2 Font Maker 验证记录

[项目主页](../../README.md) · [发布说明](../../RELEASE_NOTES.md) · [下载版本](https://github.com/cainiao524/hd2-font-maker-go/releases)

点击版本号查看测试环境、验证结果和未覆盖的场景。离线回读和游戏内实测分别记录。

## 正式版与早期版本

| 版本 | 主要改动 |
| --- | --- |
| [2.2.12](VALIDATION-2.2.12.zh-CN.txt) | BC7 高压缩图集与自动缩放开关 |
| [2.2.11](VALIDATION-2.2.11.zh-CN.txt) | 批量导入字体并按语言分配，繁中图集默认补齐其他语言常用字 |
| [2.2.10](VALIDATION-2.2.10.zh-CN.txt) | 字形大小适配、简日韩补字与字体提示 |
| [2.2.9](VALIDATION-2.2.9.zh-CN.txt) | 繁中图集大小限制与英文界面中文显示 |
| [2.2.8](VALIDATION-2.2.8.zh-CN.txt) | 独立 EXE、分语言字体与同目录导出 |
| [2.2.6](VALIDATION-2.2.6.zh-CN.txt) | 多语言预览示例与说明 |
| [2.2.5](VALIDATION-2.2.5.zh-CN.txt) | Go 与 MyGo 更新 |
| [2.2.4](VALIDATION-2.2.4.zh-CN.txt) | 手动多选字体导入 |
| [2.2.3](VALIDATION-2.2.3.zh-CN.txt) | 温和加粗与单文件导入 |
| [2.2.2](VALIDATION-2.2.2.zh-CN.txt) | 单字体基准可选与 MyGo 更新 |
| [2.2.1](VALIDATION-2.2.1.zh-CN.txt) | 合成字重失败时保留字形并继续生成 |
| [2.2.0](VALIDATION-2.2.0.zh-CN.txt) | 单字体按中等字重锚定 |
| [2.1.2](VALIDATION-2.1.2.zh-CN.txt) | 修复生成进度百分比 |
| [2.1.1](VALIDATION-2.1.1.zh-CN.txt) | 同族补字与导入修复 |
| [2.1.0](VALIDATION-2.1.0.zh-CN.txt) | 同族多字重与界面改版 |
| [1.3.0-go.2](VALIDATION.zh-CN.txt) | 中文及含空格路径修复 |
| [1.3.0-go.1](VALIDATION-1.3.0-go.1.zh-CN.txt) | 原生 Go 生成流程与性能基线 |

## 测试版与本地预览版

| 版本 | 主要改动 |
| --- | --- |
| [2.2.12-test1](VALIDATION-2.2.12-test1.zh-CN.txt) | BC7 高压缩图集与图集上限实测 |
| [2.2.10-test1](VALIDATION-2.2.10-test1.zh-CN.txt) | 大字库导出与 CID 字体映射校验 |
| [2.2.8-single.1](VALIDATION-2.2.8-single.1.zh-CN.txt) | 单文件构建与独立运行 |
| [2.2.8-preview.5](VALIDATION-2.2.8-preview.5.zh-CN.txt) | 全局或按语言配置正文和标题 |
| [2.2.8-preview.4](VALIDATION-2.2.8-preview.4.zh-CN.txt) | 六组全开时，只编辑当前语言的槽位 |
| [2.2.8-preview.3](VALIDATION-2.2.8-preview.3.zh-CN.txt) | 直接移除已添加的字体 |
| [2.2.8-preview.2](VALIDATION-2.2.8-preview.2.zh-CN.txt) | 移动安装后恢复字体 |
| [2.2.8-preview.1](VALIDATION-2.2.8-preview.1.zh-CN.txt) | 为正文和标题分别选择字体 |
| [2.2.7-test8](VALIDATION-2.2.7-test8.zh-CN.txt) | 保持原版的槽位连图集一起保留 |
| [2.2.7-test7](VALIDATION-2.2.7-test7.zh-CN.txt) | 图集默认追加、西文俄文按原版位置重画 |
| [2.2.7-test6](VALIDATION-2.2.7-test6.zh-CN.txt) | CFF 空字形不再占住码位 |
| [2.2.7-test5](VALIDATION-2.2.7-test5.zh-CN.txt) | 分语言字体与字重槽位 |
| [2.2.7-test4](VALIDATION-2.2.7-test4.zh-CN.txt) | 补字按钮与槽位开关 |
| [2.2.7-test3](VALIDATION-2.2.7-test3.zh-CN.txt) | 分语言槽位与三种补字 |
| [2.2.7-test2](VALIDATION-2.2.7-test2.zh-CN.txt) | 按原图集宽度生成，并补全简体界面字库 |
| [2.2.7-test1](VALIDATION-2.2.7-test1.zh-CN.txt) | 图集与简体范围修正 |
