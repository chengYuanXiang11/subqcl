package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

type object = map[string]any

func obj(v any) object { r, _ := v.(object); return r }
func arr(v any) []any  { r, _ := v.([]any); return r }
func plain(v any) string {
	if v == nil {
		return "未核实"
	}
	if a, ok := v.([]any); ok {
		var s []string
		for _, v := range a {
			s = append(s, plain(v))
		}
		if len(s) == 0 {
			return "无"
		}
		return strings.Join(s, "、")
	}
	if b, ok := v.(bool); ok {
		if b {
			return "是"
		}
		return "否"
	}
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, fmt.Sprint(v))
	if s == "" {
		return "未提供"
	}
	return s
}

func money(v any) string {
	n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return "未核实"
	}
	if n == 0 || math.Abs(n) >= 1 {
		return fmt.Sprintf("$%.2f", n)
	}
	return "$" + strconv.FormatFloat(n, 'f', -1, 64)
}
func discount(v any) string {
	n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil {
		return "未知"
	}
	if n == 1 {
		return "原价"
	}
	if n > 1 {
		return fmt.Sprintf("%.4g 倍", n)
	}
	return fmt.Sprintf("%.4g 折", 10*n)
}

type grid [][]string

func (g *grid) add(vals ...string) { *g = append(*g, vals) }
func (g grid) render(format string) string {
	var out strings.Builder
	if len(g) == 0 {
		return ""
	}
	if format == "markdown" {
		for i, row := range g {
			for _, s := range row {
				safe := strings.NewReplacer("\\", "\\\\", "|", "\\|", "<", "&lt;", ">", "&gt;", "[", "\\[", "]", "\\]", "\n", " ").Replace(s)
				out.WriteString("| " + safe + " ")
			}
			out.WriteString("|\n")
			if i == 0 {
				out.WriteString(strings.Repeat("| --- ", len(row)) + "|\n")
			}
		}
	} else {
		w := tabwriter.NewWriter(&out, 0, 4, 3, ' ', 0)
		for _, row := range g {
			fmt.Fprintln(w, strings.Join(row, "\t"))
		}
		w.Flush()
	}
	return strings.TrimSpace(out.String())
}

func pairingMessage(d map[string]any) string {
	deadline := plain(d["expires_at"])
	if n, err := strconv.ParseInt(deadline, 10, 64); err == nil {
		deadline = time.Unix(n, 0).Local().Format("2006-01-02 15:04:05 MST")
	}
	return fmt.Sprintf("请本人打开 %v 确认授权。备用地址 %v，配对码 %v，失效时间 %v。确认后直接继续查询。", d["verification_uri_complete"], d["verification_uri"], d["user_code"], deadline)
}

func present(name string, d object, format string) string {
	var head, rows grid
	head.add("项目", "结果")
	add := func(k string, v any) {
		if v != nil {
			head.add(k, plain(v))
		}
	}
	switch name {
	case "me", "status", "permissions", "account_overview", "balance", "wallet", "usage":
		switch d["state"] {
		case "not_authorized":
			return "尚未连接 TOK，请先完成设备授权。"
		case "authorization_pending":
			return pairingMessage(d)
		case "authorized":
			add("连接", "已授权")
		}
		id := d["account_id"]
		if name == "me" {
			id = d["id"]
		}
		if id != nil {
			add("账号", d["display_name"])
			add("账号 ID", id)
			switch d["role"] {
			case "admin":
				add("账号角色", "管理员")
			case "user":
				add("账号角色", "用户")
			default:
				add("账号角色", "未核实")
			}
			if d["is_partner"] == true {
				add("合作伙伴", "是")
			}
		}
		w := obj(d["wallet"])
		if w == nil {
			w = d
		}
		for _, f := range [][2]string{{"available", "可用余额（含可用信用）"}, {"balance", "账户余额"}, {"cash_balance", "现金余额"}, {"credit_remaining", "可用信用"}, {"credit_used", "已用信用"}, {"frozen_balance", "冻结金额"}} {
			if f[0] == "balance" && w["available"] != nil {
				continue
			}
			if v := w[f[0]]; v != nil {
				add(f[1], money(v))
			}
		}
		if d["wallet_status"] == "not_authorized" {
			add("余额", "未授权查看")
		}
		t := obj(d["today"])
		if name == "usage" {
			t = d
		}
		if t != nil {
			add("今日消费", money(t["actual_cost"]))
			add("今日请求", t["requests"])
			add("今日 Token", t["tokens"])
			if models := arr(t["models"]); len(models) > 0 {
				rows.add("模型", "请求", "Token", "实际消费")
				for _, m := range models {
					r := obj(m)
					rows.add(plain(r["model"]), plain(r["requests"]), plain(r["tokens"]), money(r["actual_cost"]))
				}
			}
		}
		if d["usage_status"] == "not_authorized" {
			add("今日用量", "未授权查看")
		}
		add("已授权", d["permissions"])
		if n, err := strconv.ParseInt(fmt.Sprint(d["expires_at"]), 10, 64); err == nil {
			add("授权到期", time.Unix(n, 0).Local().Format("2006-01-02 15:04 MST"))
		}
	case "quotas":
		add("并发上限", d["concurrency"])
		for _, f := range [][2]string{{"rpm", "账户每分钟请求上限"}, {"tpm", "账户每分钟 Token 上限"}} {
			val := plain(d[f[0]])
			if val == "0" {
				val = "本层未设置上限"
			}
			add(f[1], val)
		}
		if g := obj(d["group"]); g != nil {
			add("分组", g["name"])
			limit := plain(g["effective_rpm"])
			if limit == "0" {
				limit = "账户和分组均未设上限"
			}
			add("该分组每分钟请求上限", limit)
		}
		if len(arr(d["platform_quotas"])) > 0 {
			rows.add("平台", "每日已用 / 上限", "每周已用 / 上限", "每月已用 / 上限")
			for _, v := range arr(d["platform_quotas"]) {
				r := obj(v)
				period := func(unit string) string {
					cap := "未设置"
					if v := r[unit+"_limit_usd"]; v != nil {
						cap = money(v)
					}
					return money(r[unit+"_usage_usd"]) + " / " + cap
				}
				rows.add(plain(r["platform"]), period("daily"), period("weekly"), period("monthly"))
			}
		}
		add("范围", d["hint"])
	case "model_offers":
		info := obj(d["coverage"])
		add("本次模型数", info["unique_models"])
		add("密钥可见的模型数", info["visible_models"])
		add("检查失败的密钥数", info["failed_keys"])
		add("单价", "美元 / 百万 Token，已含倍率。可见性未经过推理验证。")
		rows.add("编号", "模型", "分组", "可见密钥编号", "输入区间", "输入", "输出", "输入 / 输出折扣")
		n := 0
		emit := func(id any, q object) {
			n++
			base := []string{strconv.Itoa(n), plain(id), plain(q["group_name"]), plain(q["key_ids"])}
			tiers := arr(obj(q["price"])["tiers"])
			if len(tiers) == 0 {
				rows.add(append(base, "—", "未报价", "未报价", "未知")...)
			}
			for _, v := range tiers {
				r := obj(v)
				upper := "∞"
				if r["max_tokens"] != nil {
					upper = plain(r["max_tokens"])
				}
				rows.add(append(base, "("+plain(r["min_tokens"])+", "+upper+"]", plain(r["input"]), plain(r["output"]), discount(r["input_ratio_to_official"])+" / "+discount(r["output_ratio_to_official"]))...)
			}
		}
		for _, v := range arr(d["offers"]) {
			q := obj(v)
			emit(q["model_id"], q)
		}
		for _, v := range arr(d["offer_groups"]) {
			g := obj(v)
			for _, id := range arr(g["models"]) {
				emit(id, obj(g["quote"]))
			}
		}
		if n == 0 {
			add("查询结果", "无匹配报价")
		}
	case "model_compare":
		add("请求次数", d["runs"])
		add("估算口径", d["hint"])
		rows.add("编号", "模型", "分组", "可见密钥编号", "单次（美元）", "总额（美元）", "差额（美元）")
		for _, v := range arr(d["comparison"]) {
			r := obj(v)
			rows.add(plain(r["number"]), plain(r["model_id"]), plain(r["group_name"]), plain(r["key_ids"]), plain(r["per_request_usd"]), plain(r["total_usd"]), plain(r["difference_usd"]))
		}
		if len(rows) == 1 {
			add("结果", "没有可核实的报价")
		}
		for _, v := range arr(d["excluded"]) {
			r := obj(v)
			add(plain(r["model_id"])+" · "+plain(r["group_name"]), r["reason"])
		}
	case "gateway_check", "ccswitch_status", "gateway_status":
		add("站点", d["site"])
		add("客户端", d["target"])
		add("模型", d["model"])
		add("CC Switch", d["ccswitch_hint"])
		add("下一步", d["hint"])
		add("确认页面", d["url"])
		add("安装地址", d["ccswitch_install_url"])
		if d["direct"] != nil {
			add("本机直连配置数", len(arr(d["direct"])))
			if len(arr(d["direct"])) > 0 {
				rows.add("客户端", "模型", "密钥编号", "配置核对")
				for _, v := range arr(d["direct"]) {
					r := obj(v)
					state := entrySummary(r["files_match"] == true, r["entry_matches"] == true)
					rows.add(plain(r["target"]), plain(r["model"]), plain(r["key_id"]), state)
				}
			}
		}
		if d["change"] != nil {
			add("预计变更", map[string]string{"create": "新建", "merge_or_reuse": "合并或复用原配置"}[plain(d["change"])])
		}
		if d["preserve_default"] == true {
			add("默认供应商", "保留原设置")
		}
		add("实际操作", "仅检查，未写入配置或发起推理")
	case "billing_export":
		add("任务编号", d["export_id"])
		add("状态", map[string]string{"completed": "已完成", "pending": "等待中", "queued": "排队中", "running": "正在生成", "failed": "失败", "expired": "已过期"}[plain(d["status"])])
		add("明细条数", d["row_count"])
		add("下载页面", d["download_page"])
		add("查询错误", d["poll_error"])
		add("文件状态", d["warning_code"])
		add("下一步", d["hint"])
	default:
		flatten(&head, "", d)
	}
	if d["more"] == true {
		add("下一页", d["next_page"])
	}
	if d["warnings"] != nil {
		add("提示", d["warnings"])
	}
	if len(head) == 1 && len(rows) == 0 {
		return "没有可展示的数据。"
	}
	if format == "pretty" {
		var lines []string
		for _, r := range head[1:] {
			lines = append(lines, r[0]+"　"+r[1])
		}
		return strings.TrimSpace(strings.Join(lines, "\n") + "\n\n" + rows.render(format))
	}
	return strings.TrimSpace(head.render(format) + "\n\n" + rows.render(format))
}

func flatten(g *grid, prefix string, d object) {
	names := map[string]string{"id": "编号", "name": "名称", "group": "分组", "groups": "分组", "keys": "密钥", "models": "模型", "total": "合计", "requests": "请求数", "tokens": "Token 数", "actual_cost": "实际消费", "total_cost": "标准费用", "currency": "币种", "page": "页码", "status": "状态", "rows": "记录", "model": "模型", "group_id": "分组编号", "key_id": "密钥编号", "entries": "明细", "summary": "汇总", "breakdown": "分布", "current": "本期", "baseline": "对比期", "more": "还有下一页"}
	var keys []string
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		label := names[k]
		if label == "" {
			label = k
		}
		path := prefix + label
		switch v := d[k].(type) {
		case map[string]any:
			flatten(g, path+" · ", v)
		case []any:
			if len(v) == 0 {
				g.add(path, "无")
			}
			for i, x := range v {
				p := fmt.Sprintf("%s %d", path, i+1)
				if o := obj(x); o != nil {
					flatten(g, p+" · ", o)
				} else {
					g.add(p, plain(x))
				}
			}
		default:
			g.add(path, plain(v))
		}
	}
}
