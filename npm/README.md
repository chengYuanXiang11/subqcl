# subqcl · TOK 开发站个人助手

Beta 版固定连接 [TOK 开发站](https://subaihubda.koudingvip.com)。请使用测试账号。此包提供独立命令行和本地 stdio MCP，安装不会自动登录或发起模型调用。

## 安装

需要 Node.js 18 或更新版本。支持 macOS、Linux 的 arm64 和 x64，以及 Windows x64。npm 会按当前系统和 CPU 安装一个对应的原生程序，无需安装 Go。没有 Node.js 时可以在 [GitHub Releases](https://github.com/chengYuanXiang11/subqcl/releases/tag/v0.2.5-beta.0) 选择独立安装包。

```sh
npm install -g subqcl@beta --include=optional --ignore-scripts
subqcl --version
subqcl --help
subqcl status
```

也可以用 `npx --yes subqcl@beta --help` 试用。此 npm 预览包封装 0.2.5 原生程序，`--version` 显示 npm 包版本，`--help` 显示原生程序版本和站点。

主包附带可选的 `skill/SKILL.md`，可先审阅再导入。安装 npm 包不会自动修改个人技能目录或注册 MCP。

## 安装排查

主包和平台包必须为同一版本。若出现 `native_package_missing`，请检查 npm 是否禁用了可选依赖、镜像是否同步了对应平台的包。使用上方安装命令重新安装。跨系统复制 node_modules 无法代替在目标机器上安装。若版本或校验值不匹配，请停止使用并核对来源。启动器不会临时下载其他程序。

## 授权和查询

开发站的助手授权可能同时允许管理密钥和付费调用。默认不授予读取密钥原文的权限。如单独开启，此设备可读取本人所有有效密钥。关闭读取权限或撤销设备后，已配置的密钥仍需单独停用。服务端版本可能滞后，具体权限以授权页面为准。

在终端运行 `subqcl login --wait`，打开首行 JSON 中的 verification_uri_complete，在本人浏览器中核对站点、账号、配对码、权限和期限，再确认授权。保持命令运行直到返回 authorized。已有授权时直接复用。不要把回调地址、验证码、密钥或令牌发到聊天中。

AI 对话中用 `subqcl login --start` 取链接。先在聊天中发送可点击的完整链接、配对码、截止时间和备用地址。打不开时，请本人用手机或电脑打开 https://subaihubda.koudingvip.com/devices ，登录后手动输入配对码并核对账号和权限，再点「确认授权」。消息能即时显示才执行 `subqcl login --resume`，否则先结束回复，等本人回复“已确认”后再继续。无需回传地址或验证码。原有 `login` 和 `login --no-open` 保持 --start 行为。

```sh
subqcl me
subqcl usage
subqcl report '{"group_by":"model"}'
```

仅在可信设备和独立系统用户下使用。设备凭据保存在当前用户的 `~/.config/subqcl/session.json`。已授权的助手可以在授权范围内管理密钥、调用付费模型，实际调用可能产生费用。测试连接仅使用只读查询。退出请执行 `subqcl revoke`，也可在 [设备管理](https://subaihubda.koudingvip.com/profile/devices) 撤销。卸载软件不会自动撤销授权。

## MCP

本地 MCP 客户端使用 subqcl 的绝对路径，唯一参数为 `mcp`。它与 CLI 共用个人设备授权。支持远程 MCP 的客户端也可直接连接 `https://subaihubda.koudingvip.com/mcp`，该方式通过客户端自己的 OAuth 授权，不依赖本包。
