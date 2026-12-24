package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type command struct {
	description     string
	fields          string
	extra, mutating bool
}

const filters = "start end key_id:int group_id:int model endpoint"

var commands = map[string]command{
	"model_probe":        {"模型回归，不能代替已有接入实测 gateway_probe。先无 confirm 预览，列出模型、密钥编号、次数、估价和跳过项。仅本人确认此清单后传 confirm=plan_id，可能收费。勿重放。", "key_id:int models confirm", true, true},
	"update_notice":      {"仅在本人主动询问或回应更新提醒时使用。current 查看本地运行版本，check 手动查新版，later 和 skip 需传提醒中的 version。不会安装更新。", "!action version", false, true},
	"model_capabilities": {"仅当需要核实指定 Key 和模型的协议或客户端兼容性时查询。价格推荐直接用 model_offers。", "!key_id:int !model", true, false},

	"gateway_diagnose": {"只读排查当前直连。多模型核对 gateway_status 后传对应条目的 backup_id。不得改用环境变量或其他 Key。", "!target backup_id", true, false},

	"gateway_probe": {"实测已配置的客户端条目，传 target 和对应 backup_id。会产生费用。先查看配置或换钥的 test_state，未确认结果时不可补测或换 Key。", "!target backup_id", true, true},

	"gateway_status": {"仅用此工具的脱敏条目核对配置和恢复点，禁止读取或展示原始配置文件。文件匹配不代表已启用。", "", false, false},
	"gateway_check":  {"留空 mode 查询当前目标可选方式。仅在 choices 中选择 direct、ccswitch 或 manual；未注册时先提供安装入口。指定模式后只读核对模型和协议。多把候选展示密钥名称和适用价，请本人选择，重名再附编号。", "!target mode key_id:int model skip_probe:boolean", true, false},
	"login_start":    {"先在聊天中发出可点击的 verification_uri_complete、手动入口 verification_uri 和配对码 user_code、截止时间 expires_at。即使浏览器打不开，也请本人登录手动输入配对码并核对权限。展示后结束本轮，禁止轮询。下次只读查询自动检查原申请。", "", false, true},
	"login_resume":   {"本人已确认且仅需核对连接时检查一次原申请。仍待确认就展示原链接并结束，不循环。只读请求直接用对应工具。", "", false, true},
	"status":         {"仅需要核对授权时使用。待确认则显示原链接并结束，无需在正常查询前检查。", "", false, false},
	"me":             {"查询本人账号 ID、显示名和角色。仅按 role 判断管理员身份，设备授权范围不能证明账号角色。", "", false, false},
	"balance":        {"本人余额（美元）。", "", false, false},
	"usage":          {"今日总调用、Token 和实际费用。", "", false, false},
	"revoke":         {"按用户要求撤销本机授权。", "", false, true},
	"wallet":         {"查本人账号 ID、显示名、角色、现金、信用和可用额只调用一次。直接使用 as_of 和 available，已含可用信用，勿重复扣冻结或另查时间。余额与 Key 限额分开。", "", true, false},
	"transactions":   {"分页查兑换及调账记录。和 redeem_history 同源，非全部消费，勿与订单重复相加。", "page:int type", true, false},
	"redeem_history": {"本人兑换及调整历史，不返回兑换码。", "page:int type", true, false},
	"recharges":      {"分页查询个人支付订单，按状态、订单类型筛选。付款与入账分开。", "page:int type status", true, false},
	"billing":        {"全账号消费先用 kind=summary，明细用 entries，分组用 breakdown。明确时区和 RFC3339 起止时间，默认近30日。汇总已回答时不再查 report，保留覆盖警告。", "kind start end timezone group_by group_id:int model billing_type page:int page_size:int cursor ungrouped:boolean", true, false},
	"quotas":         {"本人并发、每分钟请求与 Token 限制和平台消费额度。指定 group_id 可核对分组。0 表示账户层未限制，不是全站容量。", "group_id:int", true, false},
	"subscriptions":  {"有效套餐、周期用量、上限和到期时间。", "", true, false},

	"model_offers":     {"查模型与折扣用 all=true，报价已含分组和可见密钥映射，无需另查 keys。指定密钥传 key_id。可见不保证实测可用。仅 next_action=next_page 时继续，partial 不代表有下页。禁止推算平台成本和利润。", "search key_id:int page:int compact:boolean all:boolean", true, false},
	"account_overview": {"连接后或查询账号概况时优先调用一次，返回本人账号 ID、显示名、角色、设备权限说明、授权期限、可用余额、今日消费与模型明细。无需再查 me、wallet、report。", "", true, false},
	"model_compare":    {"无缓存文本比价直接传 input_tokens、output_tokens 和次数 runs，指定密钥传 key_id。按已排序的单次价、总费用与差额回答，无需先查价格或另写脚本重算。models 可选，多个完整 ID 用逗号分隔。", "!input_tokens:int !output_tokens:int runs:int models key_id:int page:int", true, false},
	"billing_export":   {"用户要求导出时只创建一次。按 poll_after_seconds 等待，查进度仅传原 export_id。完成后提供 download_page，不重建、不逐页抓取。", "start end timezone group_by group_id:int model billing_type ungrouped:boolean export_id", true, true},
	"available_models": {"按精确模型 ID 搜索。选择时主显密钥名称和每百万 Token 实付单价，保留渠道、分组与价格条件；只有重名时补编号。翻完所有页再判断是否唯一。", "search page:int", true, false},
	"diagnose":         {"按已配置的 key_id 和精确模型只读诊断。禁止凭密钥名、分组名或 Shell 变量换密钥；本机故障优先 gateway_diagnose。", "!key_id:int model", true, false},
	"pricing":          {"按模型名称搜索本人模型广场价格、协议元数据、分组及个人倍率。", "!search", true, false},

	"capabilities": {"查询服务端版本和模块权限。宿主可调用工具以本次会话工具列表为准。", "", true, false},
	"keys":         {"列出本人密钥摘要，仅支持可选 page，每页 50 条。已有密钥可在本站 /keys 点「使用密钥」查看配置。此工具不返回明文。配置请用 key_configure，不要为查看而新建。", "page:int", true, false},
	"groups":       {"列出本人可绑定分组。", "", true, false},

	"gateway_rotate": {"只替换已有配置的凭据。保留模型和其他条目。传原 backup_id 以及本人选定的新 key_id，默认变更后自动测试一次，可能收费。仅配置时传 skip_probe=true。", "!target !backup_id !key_id:int skip_probe:boolean", true, true},

	"key_configure": {"用于新增本地直连，先核对 gateway_check。target 可为 workbuddy、claude、codex、codex-desktop、opencode、project、env。现有模型换钥用 gateway_rotate。默认变更后自动测试一次，可能收费。仅配置时传 skip_probe=true。", "!key_id:int target model skip_probe:boolean", true, true},
	"key_create":    {"仅按明确要求创建本人密钥。quota 为美元上限。返回摘要，不返回明文。使用返回的 id 调用 key_configure，或到本站 /keys 点「使用密钥」。", "!name !group_id:int quota:number", true, true},

	"key_update":    {"只修改账户密钥的名称、分组、状态、额度。本地配置换钥用 gateway_rotate。", "!key_id:int name group_id:int status quota:number", true, true},
	"key_delete":    {"删除本人指定 ID 的密钥。", "!key_id:int", true, true},
	"models":        {"先用 keys 获取密钥 id，再传正整数 key_id 查询模型列表。不能传 id 或 group_id。列出模型不代表已实测调用。", "!key_id:int", true, false},
	"chat":          {"通过本人指定密钥调用付费模型。只按用户指令执行，失败不要自动重试。直连实测专用 gateway_probe，不用 chat 替代。", "!key_id:int !model !prompt max_tokens:int", true, true},
	"records":       {"查询本人脱敏用量明细，每页 100 条。时间用 RFC3339，默认上海时间今天。", filters + " page:int", true, false},
	"report":        {"按 model/key/endpoint/group/day 汇总费用，支持 baseline_start 和 baseline_end 对比。", filters + " group_by baseline_start baseline_end", true, false},
	"export":        {"仅在用户要求时导出本机脱敏明细 CSV。", filters, true, true},
	"admin_catalog": {"管理员查询当前服务端注册的管理接口，按 search 过滤、page 翻页。最终权限由管理后台核验。", "search page:int operation", true, false},
	"admin_execute": {"按管理目录的操作名和参数执行。只接受明确请求，常规管理摘要只读，详情与写入需敏感操作。preview=true 只预览，request_id 用于去重。params 为 path、query、body 对象组成的 JSON 字符串，禁止凭据。", "!operation params preview:boolean request_id", true, true},
}

// Only return trusted command definitions. Never echo raw arguments or unknown names.
func (s command) help(name string) result {
	fields, required := s.parameters()
	out := result{"command": name, "description": s.description, "fields": fields, "required": required}
	switch name {
	case "key_configure":
		out["example"] = result{"key_id": "<selected key_id>", "target": "codex", "model": "<model id>"}
	case "models":
		out["example"] = result{"key_id": "<selected key_id>"}
	case "keys":
		out["example"] = result{"page": 1}
	}
	return out
}

func (a app) userError(name string, data result, err error) result {
	if err == problem("authorization_pending") && data["state"] == "authorization_pending" {
		data["error"] = err
		return data
	}
	out := a.commandError(name, err)
	if err == problem("sensitive_access_required") && data["manage"] != nil {
		out["manage"] = data["manage"]
	}
	return out
}

func (a app) commandError(name string, err error) result {
	var reason problem
	if !errors.As(err, &reason) {
		reason = network
	}
	out := result{"error": reason}
	var issue *argumentIssue
	if errors.As(err, &issue) {
		for k, v := range issue.detail {
			out[k] = v
		}
	}
	switch reason {
	case "npm_prefix_mismatch":
		out["hint"] = "当前可执行文件与 npm 的全局安装位置不一致。请先核对 uninstall 返回的 cli_installations，不删除其他版本。"
	case "account_slot_occupied":
		out["hint"] = "该账号已有保存的授权，请用 accounts list 核对，明确撤销旧授权后再切换。"
	case "account_not_saved":
		out["hint"] = "没有可用的本站授权。请本人同意后执行 switch-account --new。"
	case "probe_plan_invalid":
		out["hint"] = "计划已过期、已使用或与当前设备不符。核对已发生的费用，需重新预览并确认。"
	case "probe_scope_too_large":
		out["hint"] = "本次范围过大。请用 --key-id 或 --models 缩小范围，每次最多 64 个组合。"
	case "empty_completion", "incomplete_completion":
		out["hint"] = "未得到完整有效的文本回复。费用可能已发生，请核对记录，勿自动重试。"
	case "expired_token":
		out["hint"] = "授权已过期。请本人确认是否重新连接，不自动发起配对。"
	case "access_denied":
		out["hint"] = "本人已拒绝授权，不再等待或创建申请。"
	case "authorization_pending":
		out["hint"] = "请本人完成原申请，勿循环等待或重新登录。"
	case "update_check_failed":
		out["hint"] = "暂时无法查询新版，未修改安装。"
	case "list_changed":
		out["hint"] = "查询期间密钥列表有变化，请重新查询一次，勿拼接不同快照。"
	case "login_required", "not_authorized":
		out["hint"] = "尚未连接，请在当前站点完成设备授权。"
	case "feature_not_supported", "unknown_action", "endpoint_not_found":
		out["hint"] = "该站点不支持此接口或路径不存在。核对版本和 capabilities，不要重复登录。"
	case configConflict:
		out["hint"] = "原配置冲突，未强制覆盖。仅更新密钥时用 gateway_status 确认现有恢复点和目标，再按本人选择用 gateway_rotate。"
	case "module_wait_ended", "device_busy":
		out["hint"] = "原会话仍在等待或使用中。查 status 复用当前设备，不重复登录。"
	case "sensitive_access_required":
		out["hint"] = "请本人在当前设备开启敏感操作，授权后继续原任务。"
		out["manage"] = a.site + "/profile/devices"
		out["next_action"] = "authorize_sensitive"
	case "billing_unavailable", "rate_limited":
		if name == "billing_export" {
			out["hint"] = "保留原任务编号，稍后仅查进度，不重复创建导出。"
		} else {
			out["hint"] = "稍后查询，勿自动重试写入或付费操作。"
		}
	case "key_module_required":
		out["hint"] = "请本人在设备管理中开启敏感操作。旧版站点选择 API 密钥管理。"
		out["manage"] = a.site + "/profile/devices"
	case "operation_limit", "test_not_available":
		out["hint"] = "未执行额外测试。先查原操作结果，不要自动重试。"
	case "service_unavailable":
		if name == "gateway_probe" || name == "gateway" || name == "gateway_rotate" || name == "key_configure" {
			out["hint"] = "连接中断。写入或测试的结果可能未知，先核对回执和记录，不自动重试。"
		}
	case "probe_budget_exceeded", "pricing_unavailable":
		out["hint"] = "无法核实测试价格或预估超过 0.01 美元，停止测试。不要换密钥或改用普通付费调用。"
	case "snapshot_ambiguous":
		out["hint"] = "多个模型共用配置。仅使用 " + a.cli() + " gateway status 的脱敏条目，按模型和密钥选择 backup_id 后再诊断。禁止读取或展示原始配置、凭据及环境变量。"
		out["next_action"] = "gateway_status"
	case "configuration_changed", "snapshot_required":
		out["hint"] = "请用 " + a.cli() + " gateway status 核对目标、恢复点和文件状态，禁止读取原始配置或环境变量。"
	case "admin_access_required":
		out["manage"] = a.site + "/profile/devices"
		out["hint"] = "请管理员本人在设备管理中为当前设备开启敏感操作。旧版站点选择开放管理权限。"
	case "admin_web_required":
		out["hint"] = "此操作需在管理后台完成敏感步骤，未获准时不要尝试其他入口。"
	case "admin_required":
		out["hint"] = "当前操作需要管理员账号。用 me 核对当前身份，不能根据设备权限推断。"
	case "operation_unavailable":
		out["hint"] = "请从当前站点 admin_catalog 选择已注册的完整操作。"
	case "account_activation_unavailable":
		out["hint"] = "本站尚未启用新用户通过邮箱设置密码的方式，无法创建可登录的账号。"
	case "admin_device_unsupported":
		out["hint"] = "此操作尚未开放给设备执行。"
	case "admin_verification_required":
		out["hint"] = "这个操作要求管理员本人完成身份验证。"
	case "admin_acknowledgement_required":
		out["hint"] = "请先在站点完成管理后台要求的合规确认。"
	case "account_already_exists":
		out["hint"] = "该邮箱已有账号，请核对已有用户。"
	case "admin_operation_forbidden":
		out["hint"] = "后台拒绝了此操作，请核对该操作的访问条件。"
	case "admin_command_removed":
		out["hint"] = "这个旧命令已移除。管理员可用 " + a.cli() + " admin --help 查看当前命令。"
	case "admin_client_upgrade_required":
		out["hint"] = "请升级 TOK 助手并重连，使用统一的管理员操作入口。"
	case "insufficient_scope":
		out["manage"] = a.site + "/profile/devices"
		out["hint"] = "请本人核对设备和所需权限，按需开启后再继续。"
	case "target_required":
		out["hint"] = "请指定要配置的客户端，不要根据已安装的程序猜测。"
	case "model_required", "model_unavailable":
		out["hint"] = "先按 key_id 查询 models，传入该密钥可见的准确模型 ID。"
	case "protocol_unverified":
		out["hint"] = "未能核实本人分组的模型路由，未写入。请检查模型与分组或选择手动说明。"
	case "protocol_mismatch":
		out["hint"] = "指定 Key 的模型路由不支持该客户端所需接口，未写入。"
	case "project_not_private":
		out["hint"] = "当前项目的 .env.local 未确认被 Git 忽略。请使用 env 私有文件，不要将密钥提交到项目。"
	case "host_managed_mcp":
		out["next_action"] = "configure_host"
		out["server_name"], out["command"], out["args"] = a.mcpName(), "npx", a.npxArgs(packageVersion, "mcp")
		out["hint"] = "T3 管理 MCP，请使用宿主工具 t3_mcp_server_update。不要改写宿主设置，当前任务可以通过 CLI 继续。"
	case "mcp_start_failed", "mcp_discovery_failed", "mcp_read_failed":
		out["hint"] = "未通过 MCP 握手或只读调用。已授权时可先使用 CLI，请勿重新登录。"
	case "credential_in_use":
		out["hint"] = "其他配置仍依赖此凭据，请先恢复较新的关联配置。"
	case "recovery_required":
		out["hint"] = "写入未完成，请运行 " + a.cli() + " backup list 查看 prepared 恢复点。不要覆盖后续修改。"
	case "backup_not_found":
		out["hint"] = "未找到对应恢复点。CC Switch 导入请在 CC Switch 切回原供应商。"
	case configUnsafe:
		out["hint"] = "配置文件格式或路径异常，未写入。"

	}
	if reason == problem("invalid_arguments") {
		if spec, ok := commands[name]; ok {
			out["usage"] = a.help(name, spec)
			switch name {
			case "model_compare", "billing":
				out["hint"] = "按 usage.flags 示例填写参数，无需重复查帮助。"
			case "billing_export":
				out["hint"] = "按 usage.flags 示例调整筛选条件。已有导出任务只用 resume_command 继续，不重复创建。"
			case "model_offers":
				out["hint"] = "使用 " + a.cli() + " models offers --all。more 和 partial 只出现在响应中，不能作为参数。不要混用 JSON 和命令行选项。"
			}
		} else {
			out["help"] = a.cli() + " --help"
		}
	}
	return out
}

func commandNames(admin bool) []string {
	names := []string{"preflight", "switch-account", "accounts list", "accounts switch", "accounts revoke", "models probe", "billing export", "billing export --wait", "account overview", "models compare", "gateway doctor", "ccswitch status", "ccswitch import --dry-run", "docs --json", "models offers", "install", "setup", "skills install", "skills sync", "mcp install", "mcp repair", "mcp check", "update --check", "update --client", "update --later", "update --skip", "gateway connect", "gateway rotate", "gateway diagnose", "gateway probe", "gateway verify", "gateway disconnect", "gateway check", "gateway remember", "gateway status", "backup list", "rollback", "doctor", "permissions", "update", "uninstall", "login --wait", "login --start", "login --resume", "mcp"}
	for name := range commands {
		if !strings.HasPrefix(name, "login_") && (admin || !adminTool(name)) {
			names = append(names, name)
		}
	}
	if admin {
		names = append(names, adminNames()...)
	}
	sort.Strings(names)
	return names
}
func (s command) parameters() (map[string]string, []string) {
	types := map[string]string{}
	required := []string{}
	for _, f := range strings.Fields(s.fields) {
		name, kind, _ := strings.Cut(strings.TrimPrefix(f, "!"), ":")
		if strings.HasPrefix(f, "!") {
			required = append(required, name)
		}
		if kind == "" {
			kind = "string"
		} else if kind == "int" {
			kind = "integer"
		}
		types[name] = kind
	}
	return types, required
}
func (s command) parse(buf []byte) (result, error) {
	in, e := s.detailedParse(buf)
	if e != nil {
		return nil, problem("invalid_arguments")
	}
	return in, nil
}

func (s command) detailedParse(buf []byte) (result, error) {
	bad := issue("arguments", "invalid_json")
	var in result
	if len(buf) > 131072 {
		return nil, bad
	}
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.UseNumber()
	if dec.Decode(&in) != nil || in == nil || dec.Decode(new(any)) != io.EOF {
		return nil, bad
	}
	types, required := s.parameters()
	for _, k := range required {
		if in[k] == nil {
			return nil, issue(k, "required")
		}
	}
	for k, v := range in {
		if _, ok := types[k]; !ok {
			return nil, unknownFlag(k, types)
		}
		bad := issue(k, "invalid_"+types[k])
		switch types[k] {
		case "string":
			if x, ok := v.(string); !ok || strings.TrimSpace(x) == "" {
				return nil, bad
			}
		case "integer":
			n, ok := v.(json.Number)
			if !ok {
				return nil, bad
			}
			if x, e := n.Int64(); e != nil || x < 1 {
				return nil, bad
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return nil, bad
			}
		case "number":
			n, ok := v.(json.Number)
			if !ok {
				return nil, bad
			}
			if x, e := n.Float64(); e != nil || x < 0 {
				return nil, bad
			}
		default:
			return nil, bad
		}
	}
	return in, nil
}
func (a app) call(op string, in result, s *session, out any) error {
	if s.Until <= time.Now().Unix()+15 {
		if err := a.exchange(s); err != nil {
			return err
		}
	}
	data, err := json.Marshal(in)
	if err != nil {
		return protocol
	}
	req, err := http.NewRequest("POST", a.site+"/api/v1/device/actions/"+op, bytes.NewReader(data))
	if err != nil {
		return protocol
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Access)
	if op == "chat" || op == "probe_module" {
		client := *a.client
		client.Timeout = 120 * time.Second
		a.client = &client
	}
	// Never replay a paid call or mutation on an ambiguous network result.
	return a.send(req, out)
}
func (a app) execute(op string, in result, s *session) (result, error) {
	if op == "gateway_diagnose" || op == "gateway_probe" {
		return a.connectionFromSnapshot(op, in, s)
	}
	if op == "gateway_check" {
		return a.gatewayCheck(in, s)
	}
	if op == "gateway_rotate" || op == "key_configure" {
		return a.useKey(op, in, s)
	}
	if op == "report" || op == "records" || op == "export" {
		return a.analytics(op, in, s)
	}
	var out result
	if e := a.call(op, in, s, &out); e != nil {
		return nil, e
	}
	if op == "chat" {
		text, _ := out["content"].(string)
		if strings.TrimSpace(text) == "" {
			return nil, problem("empty_completion")
		}
	}
	return out, nil
}

var toolFieldHelp = map[string]string{
	"confirm":       "仅本人确认所示计划和费用后填写 plan_id，单独传入，不搭配筛选参数。",
	"all":           "自动合并密钥页，单次最多核对 200 把，按 next_action 决定是否继续。",
	"compact":       "同价同分组及相同密钥范围合并，all=true 时自动开启。",
	"input_tokens":  "每次请求的输入 Token 数，正整数。",
	"output_tokens": "每次请求的预估输出 Token 数，正整数。",
	"runs":          "相同请求次数，默认 1。",
	"models":        "按完整模型 ID 筛选，多个用英文逗号分隔。",
	"key_id":        "从本人选中的确切密钥取得正整数 ID，禁止传密钥原文、分组 ID 或按名字猜测。",
	"model":         "精确模型 ID，保留大小写。请勿传密钥名或显示名。",
	"group_id":      "账户可见的分组 ID，不代表密钥或模型。",
	"search":        "比价时传完整模型 ID，按每页候选的密钥名称和适用价选择。",
	"page":          "从 1 开始，尚有下一页时无法判断唯一候选。",
	"quota":         "美元限额。",
	"group_by":      "分模型统计传 model，报告实际费用 actual_cost。",
	"target":        "用户指定的目标客户端。不可用时先说明，不改用其他客户端。",
	"mode":          "只能从当前目标支持的 direct、ccswitch、manual 中选择。",
	"backup_id":     "从 gateway_status 选取相同站点、客户端和模型对应的恢复点 ID，换钥时使用原条目。",
}

func commandSchema(spec command) result {
	types, required := spec.parameters()
	properties := result{}
	for k, typ := range types {
		prop := result{"type": typ}
		if hint := toolFieldHelp[k]; hint != "" {
			prop["description"] = hint
		}
		properties[k] = prop
	}
	return result{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func (a app) server() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "subqcl", Version: version}, nil)
	for name, spec := range commands {
		tool := &mcp.Tool{Name: name, Description: spec.description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !spec.mutating}, InputSchema: commandSchema(spec)}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			raw := req.Params.Arguments
			if len(raw) == 0 {
				raw = json.RawMessage("{}")
			}
			args := []string{name, string(raw)}
			if name == "login_start" || name == "login_resume" {
				args = []string{"login", "--" + strings.TrimPrefix(name, "login_")}
			}
			var data result
			_, err := spec.parse(raw)
			if err == problem("invalid_arguments") {
				err = a.explainArguments(args)
			}
			if err == nil {
				client := a
				client.ctx = ctx
				data, err = client.runUserCommand(args, true)
			}
			if err != nil {
				data = a.userError(name, data, err)
			}
			b, _ := json.Marshal(data)
			return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
		})
	}
	server.AddReceivingMiddleware(a.filterTools)
	return server
}
func (a app) serve() error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.server().Run(ctx, &mcp.StdioTransport{})
}
