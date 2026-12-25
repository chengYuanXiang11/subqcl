# 单包构建与发布

使用 Node.js 22.13+ 和 npm，发布工作流用 Node 24。仓库根目录运行以下命令。

```sh
npm ci --prefix npm --ignore-scripts --no-audit --no-fund
npm --prefix npm run verify
```

TypeScript 在构建时编译，SDK 随脚本打包。构建包含本地 CLI、stdio MCP 和 Skill，运行时不下载平台程序。正式入口为 `bin/cli.cjs`。测试入口只在 test-dist 中，不能进入包。打包校验文件清单、脚本、压缩和解压大小，并将同一份 tgz、校验和、CLI 帮助与 Skill 写入站点归档。构建产物在 npm/dist/版本号 和 release/subqcl-site.zip。

发布时同步 package.json、锁文件和指南中的版本号。由维护者核对主分支、候选产物和版本后创建同版本 vX.Y.Z 标签。现有 beta.yml 和 npm-beta 保持 npm Trusted Publishing 身份，只有新增正式标签可进入发布任务。只向 npm 发布 subqcl，经官方源校验、空缓存安装与镜像同步后上传 GitHub Release。写入结果不明时只读复核，禁止覆盖同版本。站点从核验过的归档同步。
## 验收范围

本地和 CI 共用 `npm --prefix npm run verify`。依次检查类型、单文件构建、真实进程回归、文档与 44+2 工具契约、打包校验、离线 npm 仓库升级和回滚。缺少关键用例、跳过、待办或失败会阻断。Node 22.13 和 Windows 注册表发现另有独立 CI 任务。联调时在业务仓运行 `make test-assistant`，它还会比对站点归档和本次构建，并实测站点锁定包。

`npm test` 检查类型、账号绑定、撤销、敏感授权、命令参数、锁与文件恢复。宿主矩阵在临时用户目录里写入配置，再通过 Node 启动本地 MCP 验证握手、发现和一次读取。该测试不会启动各厂商的桌面程序。

`node --test npm/test/packed.mjs` 在本机回环地址提供一次性 npm 仓库，使用当前压缩包和测试专用的低版本构建。验证指定版本的升级、空缓存 npx 安装、重复安装、重连和离线回滚。外部 npm 账号、站点用户和真实计费模型均不参与。测试构建不得进入发布包。

在服务端仓库的 backend 目录将 `SUBQCL_SOURCE` 指向本仓库，运行 `go test ./internal/deviceauth ./internal/handler -count=1`。联调需要先安装本仓库 npm 目录中的开发依赖。远程 MCP 通过 OAuth 连接自己的账号，无法使用本机的个人和管理账号绑定。

发布前核对 Node 版本和目标平台的配置文件权限。旧版本安装的同名服务由宿主确认后移除。本地状态不迁移，现有 Git 标签保持不变。站点切换到新版安装指令前，必须在实际使用的 npm 源上核实该版本可用。
