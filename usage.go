package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type record struct {
	ID       int64       `json:"id"`
	Time     time.Time   `json:"time"`
	Key      int64       `json:"key_id"`
	Group    int64       `json:"group_id"`
	Model    string      `json:"model"`
	Endpoint string      `json:"endpoint"`
	Input    int64       `json:"input"`
	Output   int64       `json:"output"`
	Read     int64       `json:"cache_read"`
	Write    int64       `json:"cache_write"`
	Total    json.Number `json:"total_cost"`
	Actual   json.Number `json:"actual_cost"`
}
type totals struct {
	requests, input, output, read, write int64
	total, actual                        big.Rat
}

func (t *totals) add(r record) error {
	cost, ok := new(big.Rat).SetString(string(r.Total))
	if !ok {
		return protocol
	}
	actual, ok := new(big.Rat).SetString(string(r.Actual))
	if !ok {
		return protocol
	}
	t.requests++
	t.input += r.Input
	t.output += r.Output
	t.read += r.Read
	t.write += r.Write
	t.total.Add(&t.total, cost)
	t.actual.Add(&t.actual, actual)
	return nil
}
func (t *totals) result() result {
	return result{"requests": t.requests, "input": t.input, "output": t.output, "cache_read": t.read, "cache_write": t.write, "tokens": t.input + t.output + t.read + t.write, "actual_cost": t.actual.FloatString(8), "total_cost": t.total.FloatString(8)}
}

var shanghai = time.FixedZone("Asia/Shanghai", 8*3600)

func aggregate(rows []record, by string) (result, error) {
	var all totals
	sums := map[string]*totals{}
	for _, r := range rows {
		var name string
		switch by {
		case "model":
			name = r.Model
		case "key":
			name = fmt.Sprint(r.Key)
		case "group":
			name = fmt.Sprint(r.Group)
		case "endpoint":
			name = r.Endpoint
		case "day":
			name = r.Time.In(shanghai).Format("2006-01-02")
		default:
			return nil, problem("invalid_arguments")
		}
		if name == "" {
			name = "(unknown)"
		}
		if sums[name] == nil {
			sums[name] = new(totals)
		}
		if all.add(r) != nil || sums[name].add(r) != nil {
			return nil, protocol
		}
	}
	names := make([]string, 0, len(sums))
	for k := range sums {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		cmp := sums[names[i]].actual.Cmp(&sums[names[j]].actual)
		return cmp > 0 || cmp == 0 && names[i] < names[j]
	})
	groups := []result{}
	for _, k := range names[:min(len(names), 50)] {
		v := sums[k].result()
		v["name"] = k
		groups = append(groups, v)
	}
	return result{"group_by": by, "groups": groups, "group_count": len(sums), "truncated": len(names) > 50, "sum": all.result()}, nil
}
func (a app) readRecords(in result, op string, s *session) ([]record, error) {
	payload := result{"purpose": op}
	for _, k := range []string{"start", "end", "key_id", "model", "group_id"} {
		if v, ok := in[k]; ok {
			payload[k] = v
		}
	}
	page := 1
	if v, ok := in["page"].(json.Number); ok {
		n, _ := v.Int64()
		if n > 100 {
			return nil, problem("invalid_arguments")
		}
		page = int(n)
	}
	endpoint, _ := in["endpoint"].(string)
	var seen = map[int64]bool{}
	rows := []record{}
	var count int64 = -1
	for ; page <= 100; page++ {
		payload["page"] = page
		var reply struct {
			Total *int64   `json:"total"`
			Rows  []record `json:"rows"`
		}
		if err := a.call("records", payload, s, &reply); err != nil {
			return nil, err
		}
		if reply.Total == nil || *reply.Total < 0 || reply.Rows == nil {
			return nil, protocol
		}
		if *reply.Total > 10000 {
			return nil, problem("narrow_time_range")
		}
		if count < 0 {
			count = *reply.Total
		}
		if count != *reply.Total || int64(len(reply.Rows)) != max(0, min(100, count-int64((page-1)*100))) {
			return nil, problem("usage_changed")
		}
		for _, r := range reply.Rows {
			if r.ID <= 0 || seen[r.ID] {
				return nil, problem("usage_changed")
			}
			seen[r.ID] = true
			if endpoint == "" || endpoint == r.Endpoint {
				rows = append(rows, r)
			}
		}
		if op == "query" || int64(len(seen)) == count {
			if op == "query" {
				in["page"] = page
				in["source_total"] = count
				in["more"] = int64(page*100) < count
			}
			return rows, nil
		}
	}
	return nil, problem("narrow_time_range")
}
func (a app) analytics(op string, in result, s *session) (result, error) {
	const bad = problem("invalid_arguments")
	now := time.Now().In(shanghai)
	if in["start"] == nil && in["end"] == nil {
		in["start"] = now.Format("2006-01-02") + "T00:00:00+08:00"
		in["end"] = now.Format(time.RFC3339Nano)
	}
	for _, prefix := range []string{"", "baseline_"} {
		start, _ := in[prefix+"start"].(string)
		end, _ := in[prefix+"end"].(string)
		if prefix != "" && start == "" && end == "" {
			continue
		}
		lo, e1 := time.Parse(time.RFC3339, start)
		hi, e2 := time.Parse(time.RFC3339, end)
		if e1 != nil || e2 != nil || !lo.Before(hi) || hi.Sub(lo) > 31*24*time.Hour {
			return nil, bad
		}
	}
	by, _ := in["group_by"].(string)
	if by == "" {
		by = "model"
	}
	switch by {
	case "key", "group", "endpoint", "model", "day":
	default:
		return nil, bad
	}
	rows, e := a.readRecords(in, map[string]string{"records": "query", "export": "export", "report": "report"}[op], s)
	if e != nil {
		return nil, e
	}
	out := result{"filters": in, "currency": "USD", "period": "[start,end)", "day_timezone": "Asia/Shanghai"}
	switch op {
	case "records":
		out["rows"] = rows
	case "export":
		path, e := a.exportCSV(rows)
		if e != nil {
			return nil, e
		}
		out["file"] = path
		out["rows"] = len(rows)
	case "report":
		current, e := aggregate(rows, by)
		if e != nil {
			return nil, e
		}
		out["current"] = current
		if in["baseline_start"] != nil {
			base := result{}
			for k, v := range in {
				base[k] = v
			}
			base["start"] = in["baseline_start"]
			base["end"] = in["baseline_end"]
			prev, e := a.readRecords(base, "report", s)
			if e != nil {
				return nil, e
			}
			old, e := aggregate(prev, by)
			if e != nil {
				return nil, e
			}
			out["baseline"] = old
			cur, _ := new(big.Rat).SetString(current["sum"].(result)["actual_cost"].(string))
			prior, _ := new(big.Rat).SetString(old["sum"].(result)["actual_cost"].(string))
			out["actual_cost_change"] = cur.Sub(cur, prior).FloatString(8)
		}
	}
	return out, nil
}
func safeCell(v string) string {
	s := strings.TrimSpace(v)
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + v
	}
	return v
}
func (a app) exportCSV(rows []record) (string, error) {
	dir := filepath.Join(a.dir, "exports")
	if os.MkdirAll(dir, 0700) != nil {
		return "", storage
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || !private(info) {
		return "", storage
	}
	f, err := os.CreateTemp(dir, "usage-*.csv")
	if err != nil {
		return "", storage
	}
	success := false
	defer func() {
		if !success {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	w := csv.NewWriter(f)
	w.Write(strings.Split("time,key_id,group_id,model,endpoint,input,output,cache_read,cache_write,total_cost_usd,actual_cost_usd", ","))
	for _, r := range rows {
		w.Write([]string{r.Time.In(shanghai).Format(time.RFC3339Nano), strconv.FormatInt(r.Key, 10), fmt.Sprint(r.Group), safeCell(r.Model), safeCell(r.Endpoint), fmt.Sprint(r.Input), fmt.Sprint(r.Output), fmt.Sprint(r.Read), fmt.Sprint(r.Write), string(r.Total), string(r.Actual)})
	}
	w.Flush()
	if w.Error() != nil || f.Close() != nil {
		return "", storage
	}
	success = true
	return f.Name(), nil
}
