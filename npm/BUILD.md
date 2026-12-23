# subqcl npm 本地打包

使用带有 Go 依赖缓存、Python 3.11+、Node.js 和 npm 的 macOS 或 Linux 构建机。在 subqcl 源码目录运行下列命令。原生制品已在 release 下时可以跳过第一步。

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

## 公开仓库自动化

本仓库是 CLI、Skill 和两份安装指南的唯一源码。使用 Python 3.11+ 运行发布测试。

- 普通 main 推送、拉取请求和手动运行 beta.yml 只测试和打包。使用 `python3 -IB npm/release.py plan` 离线检查版本。
- 仅在首次配置时，由维护者在 GitHub 创建 npm-beta 环境，设置限定正式版本标签（如 v0.11.0），保留 beta.yml 和 npm-beta 作为既有 OIDC 信任标识。在官方 npm 登录后执行 `python3 -IB npm/release.py bind`，由本人完成网页验证。六个包都应指向 chengYuanXiang11/subqcl 的 beta.yml 和 npm-beta 环境，允许直接发布。不要给工作流配置长期 npm Token。若中途停止，先使用官方源的 npm trust list 逐包核对，已绑定同一配置的跳过。发现冲突先停止，无冲突时在 bind 后加 --only 和剩余包名。
- 确认对外发版后，推送已在 main 上且与 npm/package.json 完全一致的 vX.Y.Z 标签。只有此路径会使用 OIDC。先验证全部包，再依次发平台包、主包。已存在的同版包必须与注册表摘要、实际下载内容和 latest 标签一致。失败时先核查结果，在 Actions 中重跑失败任务以复用同一份构建产物。不要移动已发布标签。
- 空缓存验收完成后生成正式发行版。subqcl-site.zip 内有网站所需的原生下载包、清单、安装指南与 Skill。业务站点单独按版本导入，工作流没有业务仓库的写权限。
