package main

import (
	"strings"
	"time"
)

// The site stores the exact approved scope. Never accept a model/key change
// with a confirmation, or automatically repeat an ambiguous paid request.
func (a app) modelsProbe(in result) (result, error) {
	confirm, execute := in["confirm"].(string)
	if execute && (len(in) != 1 || !idPattern.MatchString(confirm)) {
		return nil, problem("invalid_arguments")
	}
	if !execute {
		var preview result
		if err := a.probeRequest("model_probe_plan", in, &preview); err != nil {
			return nil, err
		}
		if preview["state"] == "confirmation_required" {
			id, _ := preview["plan_id"].(string)
			if !idPattern.MatchString(id) {
				return nil, protocol
			}
			preview["after_confirmation"] = a.cli() + " models probe --confirm " + id
		}
		return preview, nil
	}
	var rows []result
	summary := map[string]int{"verified": 0, "inconclusive": 0, "skipped": 0}
	verified := map[string]bool{}
	total := 0
	for i := 0; ; i++ {
		var row result
		err := a.probeRequest("model_probe_run", result{"confirm": confirm, "index": i}, &row)
		if err == nil {
			n, _ := row["count"].(float64)
			if n < 1 || n > 64 || n != float64(int(n)) || row["index"] != float64(i) || i >= int(n) || (i > 0 && int(n) != total) {
				err = protocol
			} else {
				total = int(n)
			}
		}
		if err != nil {
			if i == 0 {
				return nil, err
			}
			return result{"state": "interrupted", "partial": true, "error": err.Error(), "results": rows, "summary": summary, "verified_models": len(verified), "unconfirmed": total - i, "retry": false, "hint": "已停止。最后一次结果可能未知，核对账单，勿重复提交。"}, nil
		}
		model, _ := row["model"].(string)
		switch {
		case row["state"] == "probe_succeeded" && row["billable_call_verified"] == true && strings.TrimSpace(model) != "" && row["error"] == nil:
			summary["verified"]++
			verified[model] = true
		case row["state"] == "skipped":
			summary["skipped"]++
		default:
			row["state"] = "probe_inconclusive"
			summary["inconclusive"]++
		}
		rows = append(rows, row)
		if len(rows) == total {
			break
		}
	}
	return result{"state": "completed", "results": rows, "summary": summary, "verified_models": len(verified), "retry": false, "hint": "仅本次有效响应算通过。跳过、超时及未核实项不能据此判断模型不可用。"}, nil
}

// Release the device lock between items, allowing revocation and cancellation.
// The server also checks the same grant and consumes the slot before dispatch.
func (a app) probeRequest(op string, in result, out *result) error {
	unlock, err := a.sessionLock(false)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := a.load()
	if err != nil {
		return err
	}
	if s.Expires <= time.Now().Unix() {
		return problem("login_required")
	}
	if s.Device != "" {
		return problem("authorization_pending")
	}
	if a.expectedDevice != "" && s.grantID() != a.expectedDevice {
		return problem("device_changed")
	}
	client := *a.client
	client.Timeout = 45 * time.Second
	a.client = &client
	return a.call(op, in, &s, out)
}
