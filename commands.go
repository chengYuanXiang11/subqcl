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
	"model_capabilities": {"只读检查本人 Key 和模型的实际分组候选协议。私有模型无需进入公开目录。", "!key_id:int !model", true, false},
	"gateway_status":     {"本机离线核对 TOK 直连配置、恢复点与 CC Switch 安装提示。文件匹配不代表已启用。", "", false, false},
	"gateway_check":      {"接入前先询问 direct、ccswitch 或 manual。留空 mode 返回选项；带 mode 时只读核对模型和协议。ccswitch 仅提供本人网页确认链接。", "!target mode key_id:int model", true, false},
	"login_start":        {"先在聊天中发出可点击的 verification_uri_complete、手动入口 verification_uri 和配对码 user_code、截止时间 expires_at。即使浏览器打不开，也请本人登录手动输入配对码并核对权限。工具输出不能替代消息。", "", false, true},
	"login_resume":       {"仅在配对指引已即时发到聊天后调用一次。若消息可能延迟，先结束本轮，等本人回复网页已确认再恢复原申请。不代批，不索取验证码或回调地址。", "", false, true},
	"status":             {"检查当前授权。", "", false, false},
	"me":                 {"查询已授权用户 ID。", "", false, false},
	"balance":            {"本人余额（美元）。", "", false, false},
	"usage":              {"今日总调用、Token 和实际费用。", "", false, false},
	"revoke":             {"按用户要求撤销本机授权。", "", false, true},
	"wallet":             {"钱包明细，含授信、冻结、欠款和可用额。余额与 Key 限额分开，禁重复减冻结。", "", true, false},
	"transactions":       {"分页查兑换及调账记录。和 redeem_history 同源，非全部消费，勿与订单重复相加。", "page:int type", true, false},
	"redeem_history":     {"本人兑换及调整历史，不返回兑换码。", "page:int type", true, false},
	"recharges":          {"分页查询个人支付订单，按状态、订单类型筛选。付款与入账分开。", "page:int type status", true, false},
	"billing":            {"网页消费账单。kind 选 summary、entries、breakdown。起止 RFC3339，默认近30日。按钱包、套餐区分。", "kind start end timezone group_by group_id:int model billing_type page:int", true, false},
	"quotas":             {"平台配额、并发及速率限制。", "", true, false},
	"subscriptions":      {"有效套餐、周期用量、上限和到期时间。", "", true, false},
	"available_models":   {"查询本人密钥可见模型及对应密钥，每页最多20把，search 按模型过滤。失败单列，非调用验证。", "search page:int", true, false},
	"diagnose":           {"按密钥编号只读诊断状态、配额、模型可见性。", "!key_id:int model", true, false},
	"pricing":            {"按模型名称搜索本人模型广场价格、协议元数据、分组及个人倍率。", "!search", true, false},
	"capabilities":       {"核对服务端能力、版本、本人权限和管理入口。", "", true, false},
	"keys":               {"列出本人密钥摘要，仅支持可选 page，每页 50 条。已有密钥可在本站 /keys 点「使用密钥」查看配置。此工具不返回明文。配置请用 key_configure，不要为查看而新建。", "page:int", true, false},
	"groups":             {"列出本人可绑定分组。", "", true, false},
	"key_configure":      {"仅在用户选 direct 后直连，先用 gateway_check。target 可选 auto、claude、codex、workbuddy、opencode、project 或 env（默认）。传准确 model，project 只在当前项目写被 Git 忽略的 .env.local。仅返回路径和状态，返回 confirmation_required 时由本人在网页单次批准后用相同参数继续。", "!key_id:int target model", true, true},
	"key_create":         {"仅按明确要求创建本人密钥。quota 为美元上限。返回摘要，不返回明文。使用返回的 id 调用 key_configure，或到本站 /keys 点「使用密钥」。", "!name !group_id:int quota:number", true, true},
	"key_update":         {"修改本人密钥，status 为 active 或 inactive。", "!key_id:int name group_id:int status quota:number", true, true},
	"key_delete":         {"删除本人指定 ID 的密钥。", "!key_id:int", true, true},
	"models":             {"先用 keys 获取密钥 id，再传正整数 key_id 查询模型列表。不能传 id 或 group_id。列出模型不代表已实测调用。", "!key_id:int", true, false},
	"chat":               {"通过本人指定密钥调用付费模型。只按用户指令执行，失败不要自动重试。", "!key_id:int !model !prompt max_tokens:int", true, true},
	"records":            {"查询本人脱敏用量明细，每页 100 条。时间用 RFC3339，默认上海时间今天。", filters + " page:int", true, false},
	"report":             {"按 model/key/endpoint/group/day 汇总费用，支持 baseline_start 和 baseline_end 对比。", filters + " group_by baseline_start baseline_end", true, false},
	"export":             {"仅在用户要求时导出本机脱敏明细 CSV。", filters, true, true},
	"admin_credit":       {"管理员提出给普通用户增加余额。amount 是美元字符串，需本人在站点二次确认。", "!target_id:int !amount", true, true},
	"admin_enable":       {"管理员提出启用用户，需在站点二次确认。", "!target_id:int", true, true},
	"admin_disable":      {"管理员提出禁用用户，需在站点二次确认。", "!target_id:int", true, true},
}

// Only return trusted command definitions. Never echo raw arguments or unknown names.
func (s command) help(name string) result {
	fields, required := s.parameters()
	out := result{"command": name, "description": s.description, "fields": fields, "required": required}
	switch name {
	case "key_configure":
		out["example"] = result{"key_id": 12, "target": "codex", "model": "<model id>"}
	case "models", "key_reveal":
		out["example"] = result{"key_id": 12}
	case "keys":
		out["example"] = result{"page": 1}
	}
	return out
}

func commandError(name string, err error) result {
	var reason problem
	if !errors.As(err, &reason) {
		reason = network
	}
	out := result{"error": reason}
	switch reason {
	case "feature_not_supported", "unknown_action", "endpoint_not_found":
		out["hint"] = "该站点不支持此接口或路径不存在。核对版本和 capabilities，不要重复登录。"
	case "insufficient_scope":
		out["manage"] = origin + "/profile/devices"
		out["hint"] = "请本人核对设备和所需权限，按需开启后再继续。"
	case "configuration_busy":
		out["hint"] = "该设备有其他配置请求，先处理原申请或等它过期。"
	case "key_export_required":
		out["hint"] = "请本人在设备管理页为当前设备开启读取密钥原文，不要新建密钥。"
		out["manage"] = origin + "/profile/devices"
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
		out["hint"] = "T3 管理 MCP，请使用宿主工具 t3_mcp_server_update。不要改写宿主设置，当前任务可以通过 CLI 继续。"
	case "mcp_start_failed", "mcp_discovery_failed", "mcp_read_failed":
		out["hint"] = "未通过 MCP 握手或只读调用。已授权时可先使用 CLI，请勿重新登录。"
	case "credential_in_use":
		out["hint"] = "其他配置仍依赖此凭据，请先恢复较新的关联配置。"
	case "recovery_required":
		out["hint"] = "写入未完成，请运行 subqcl backup list 查看 prepared 恢复点。不要覆盖后续修改。"
	case "backup_not_found":
		out["hint"] = "未找到对应恢复点。CC Switch 导入请在 CC Switch 切回原供应商。"
	case configConflict:
		out["hint"] = "配置存在冲突或已被其他程序修改，拒绝覆盖。请本人在本机核对原配置。"
	case configUnsafe:
		out["hint"] = "配置文件格式或路径异常，未写入。"
	case problem("terminal_required"):
		out["hint"] = "仅限本人交互式终端查看。自动配置请用 key_configure。"
	}
	if reason == problem("invalid_arguments") {
		if spec, ok := lookupCommand(name); ok {
			out["usage"] = spec.help(name)
		} else {
			out["help"] = "subqcl --help"
		}
	}
	return out
}

func commandNames() []string {
	names := []string{"install", "setup", "skills install", "skills sync", "mcp install", "mcp repair", "mcp check", "update --check", "gateway connect", "gateway verify", "gateway disconnect", "gateway check", "gateway remember", "gateway status", "backup list", "rollback", "doctor", "permissions", "update", "uninstall", "key_reveal", "login --wait", "login --start", "login --resume", "mcp"}
	for name := range commands {
		if !strings.HasPrefix(name, "login_") {
			names = append(names, name)
		}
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
	const bad = problem("invalid_arguments")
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
			return nil, bad
		}
	}
	for k, v := range in {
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
	if op == "chat" {
		client := *a.client
		client.Timeout = 120 * time.Second
		a.client = &client
	}
	// Never replay a paid call or mutation on an ambiguous network result.
	return a.send(req, out)
}
func (a app) execute(op string, in result, s *session) (result, error) {
	if op == "gateway_check" {
		return a.gatewayCheck(in, s)
	}
	if op == "key_configure" || op == "key_reveal" {
		return a.useKey(op, in, s)
	}
	if op == "report" || op == "records" || op == "export" {
		return a.analytics(op, in, s)
	}
	var out result
	if e := a.call(op, in, s, &out); e != nil {
		return nil, e
	}
	if strings.HasPrefix(op, "admin_") {
		id, ok := out["request_id"].(string)
		if !ok || !idPattern.MatchString(id) || out["state"] != "confirmation_required" {
			return nil, protocol
		}
		return result{"state": "confirmation_required", "url": a.site + "/device-review?request=" + id}, nil
	}
	return out, nil
}
func (a app) server() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "subqcl", Version: version}, nil)
	for name, spec := range commands {
		types, required := spec.parameters()
		properties := result{}
		for k, typ := range types {
			properties[k] = result{"type": typ}
		}
		tool := &mcp.Tool{Name: name, Description: spec.description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !spec.mutating}, InputSchema: result{"type": "object", "properties": properties, "required": required, "additionalProperties": false}}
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
			if err == nil {
				client := a
				client.ctx = ctx
				data, err = client.run(args)
			}
			if err != nil {
				data = commandError(name, err)
			}
			b, _ := json.Marshal(data)
			return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
		})
	}
	return server
}
func (a app) serve() error { return a.server().Run(context.Background(), &mcp.StdioTransport{}) }
