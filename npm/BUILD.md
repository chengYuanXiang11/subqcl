# subqcl npm 本地打包

使用带有 Go 依赖缓存、Python 3.9+、Node.js 和 npm 的 macOS 或 Linux 构建机。在 subqcl 源码目录运行下列命令。原生制品已在 release 下时可以跳过第一步。

```sh
./release.sh
python3 -I -B npm/prepare-release.py
python3 -I -B npm/check-release.py
```

准备脚本按 npm 版本号的正式版本部分选择原生发行目录，核对五份归档的 SHA-256，生成启动器用的二进制摘要，再离线打包。每个版本在 npm/dist 下各有五个原生包、一个入口包和一份含字节数及完整性值的 manifest.json。手动重新打包前应确认版本与校验值，避免覆盖打算保留的候选制品。

验证脚本只使用本机临时只读仓库和空白用户目录。它检查文件清单、权限、平台筛选、npm 全局安装、npx、MCP 握手及异常处理。跨平台参数只模拟 npm 选包，原生程序仅在执行测试的宿主机运行。两个脚本都不会发布。

## 交付检查

- package.json 中的五个 optionalDependencies 都必须锁定到与入口包完全相同的版本。不要使用浮动版本或在缺包时运行其他程序。
- 主包从 skill/SKILL.md 直接复制技能文件。发布时核对 dist 中的 SHA-512 与注册表一致。主包中的 bin/native-integrity.json 固定各平台原生程序的 SHA-256。
- 单独复制入口 tarball 无法完成离线安装。离线试用请使用原生独立包。
- 后续若获授权公开发布，应先核对六个包名的归属、权限与可用性。五个平台包全部可用并核实摘要后再开放主包，最后使用空白缓存复测。
