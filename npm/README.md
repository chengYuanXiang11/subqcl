# subqcl · TOK 开发站个人助手

Beta 版固定连接 [TOK 开发站](https://subaihubda.koudingvip.com)。请使用测试账号。此包提供独立命令行和本地 stdio MCP，安装不会自动登录或发起模型调用。

## 安装

需要 Node.js 18 或更新版本。支持 macOS、Linux 的 arm64 和 x64，以及 Windows x64。npm 会按当前系统和 CPU 安装一个对应的原生程序，无需安装 Go。没有 Node.js 时可以在 [GitHub Releases](https://github.com/chengYuanXiang11/subqcl/releases/tag/v0.4.0-beta.0) 选择独立安装包。

```sh
npm install -g subqcl@beta --include=optional --ignore-scripts
subqcl --version
subqcl --help
subqcl status
```

也可以用 `npx --yes subqcl@beta --help` 试用。此 npm 预览包封装 0.4.0 原生程序，`--version` 显示 npm 包版本，`--help` 显示原生程序版本和站点。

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


## 0.4.0 开发站功能

用 `subqcl capabilities` 核对服务能力。旧设备请在「个人资料 → 设备管理」中核对财务、写入和付费权限。服务端升级后不会自动开放这些权限。
钱包使用 `wallet`，订单使用 `recharges`，兑换及调整历史使用 `transactions` 或同源的 `redeem_history`，消费账单使用 `billing`。订单与实际入账可能对应同一笔资金，不能相加。另有 `quotas`、`subscriptions`、`available_models`、`pricing`、`diagnose`。参数见各命令 --help。

本地 `key_configure` 返回 confirmation_required 后，本人在设备页核对并允许一次，五分钟内重复原命令领取。无需打开长期密钥读取权限。确认会将该密钥交付给设备，客户端声明的用途无法约束其后续使用。拒绝或过期时请停止，撤销设备不会使保存的密钥失效。配置写入和真实调用分别验证。

## 网关与离线恢复

[中文接入指南](https://github.com/chengYuanXiang11/subqcl/blob/v0.4.0-beta.0/INSTALL.md) · [English](https://github.com/chengYuanXiang11/subqcl/blob/v0.4.0-beta.0/INSTALL.en.md)

安装助手不会修改模型。运行 `subqcl gateway status` 检查本机恢复点；文件匹配不能证明进程已切换。用 `subqcl gateway check '{"target":"codex"}'` 查看选择，明确接入方式后提供 mode、key_id 和 model 重新预检。可用 `subqcl gateway remember codex ccswitch` 保存偏好，clear 可清除。

- direct 预检后按需执行 key_configure。文件校验通过后保存 rollback 命令和 restore_file 路径。Codex 使用独立 Profile，不影响原默认配置。
- ccswitch 由登录后的用户在站点复核，浏览器通过本机协议将密钥交给 CC Switch。请确认本机已安装可信客户端、关闭导入后自动启用，WorkBuddy 需 CC Switch 4.0.38 或以上。原供应商请在 CC Switch 中切回。
- manual 仅显示说明，不写入模型配置。不要分享含密钥的 URL、配置或备份。

退出客户端后，使用 `subqcl backup list` 查看恢复点，再用 `subqcl rollback --id <编号>`、`subqcl rollback --target codex` 或 `subqcl rollback` 恢复指定或最近一次直连。也可在个人 backups 目录运行本次独立的 restore-*.command、.cmd 或 .sh。请保留同目录的恢复程序及私有文件。无需网络、原 CLI 或有效登录。后续编辑冲突时停止。共享凭据先恢复较新的关联配置。仅支持从 0.4.0 起由 CLI 创建的恢复点，回退不撤销账号或密钥。
