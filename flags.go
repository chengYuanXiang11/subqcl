package main

import (
	"encoding/json"
	"sort"
	"strings"
)

// Share the MCP field definitions with the CLI. Never interpret arbitrary
// command names or accept a mixture of JSON and flags.
func (s command) arguments(args []string) (result, error) {
	in, e := s.detailedArguments(args)
	if e != nil {
		return nil, problem("invalid_arguments")
	}
	return in, nil
}

func (s command) detailedArguments(args []string) (result, error) {
	if len(args) == 0 {
		return s.detailedParse([]byte("{}"))
	}
	if len(args) == 1 && !strings.HasPrefix(args[0], "--") {
		return s.detailedParse([]byte(args[0]))
	}
	fields, _ := s.parameters()
	in := result{}
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		if !strings.HasPrefix(flag, "--") {
			return nil, issue("arguments", "unexpected_positional")
		}
		key, value, inline := strings.Cut(flag[2:], "=")
		key = strings.ReplaceAll(key, "-", "_")
		kind, ok := fields[key]
		if !ok {
			return nil, unknownFlag(key, fields)
		}
		if in[key] != nil {
			return nil, issue(key, "duplicate")
		}
		if kind == "boolean" {
			if !inline {
				value = "true"
				if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
					value, args = args[0], args[1:]
				}
			}
			if value != "true" && value != "false" {
				return nil, issue(key, "invalid_boolean", "true", "false")
			}
			in[key] = value == "true"
			continue
		}
		if !inline {
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return nil, issue(key, "missing_value")
			}
			value = args[0]
			args = args[1:]
		}
		if kind == "string" {
			in[key] = value
		} else {
			if !json.Valid([]byte(value)) {
				return nil, issue(key, "invalid_"+kind)
			}
			in[key] = json.Number(value)
		}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, issue("arguments", "invalid_number")
	}
	return s.detailedParse(raw)
}

func (a app) help(name string, s command) result {
	out := s.help(name)
	addFlagReference(out, name, s)
	fields, required := s.parameters()
	if len(fields) == 0 {
		return out
	}
	keys := required
	if len(keys) == 0 {
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		// flags is one example. flag_options is exhaustive.
		keys = keys[:1]
	}
	switch name {
	case "model_offers", "available_models", "pricing":
		keys = []string{"search"}
	case "update_notice":
		keys = []string{"action"}
	case "model_probe":
		keys = []string{"models"}
	case "model_compare":
		keys = []string{"input_tokens", "output_tokens", "runs"}
	case "key_configure":
		keys = []string{"target", "model", "key_id"}
	case "billing":
		keys = []string{"kind", "group_by"}
	case "billing_export":
		keys = []string{"start", "end", "billing_type"}
	case "gateway_check":
		keys = []string{"target"}
	case "report":
		keys = []string{"group_by"}
	case "records", "export":
		keys = []string{"start", "end"}
	}
	values := map[string]string{"models": "glm-5.3", "action": "check", "input_tokens": "100000", "output_tokens": "20000", "runs": "1", "model": "glm-5.3", "search": "glm-5.3", "page": "1", "target": "codex", "kind": "breakdown", "group_by": "model", "start": "2026-01-01T00:00:00+08:00", "end": "2026-02-01T00:00:00+08:00", "billing_type": "balance", "prompt": "OK"}
	ex := result{}
	line := a.cli() + " " + name
	for _, k := range keys {
		v := values[k]
		if v == "" {
			v = "<" + k + ">"
		}
		if fields[k] == "boolean" {
			ex[k] = true
			line += " --" + strings.ReplaceAll(k, "_", "-")
			continue
		}
		if fields[k] == "string" {
			ex[k] = v
		} else if !strings.HasPrefix(v, "<") {
			ex[k] = json.Number(v)
		} else {
			ex[k] = "<selected " + k + ">"
		}
		if strings.Contains(v, "<") {
			v = "'" + v + "'"
		}
		line += " --" + strings.ReplaceAll(k, "_", "-") + " " + v
	}
	out["flags"] = line
	if name == "billing_export" {
		// Waiting is a CLI option, never an MCP or API request field.
		out["wait_command"] = line + " --wait"
		out["resume_command"] = a.cli() + " billing export --export-id <export_id> --wait"
	}
	out["syntax"] = a.cli() + " " + name + " '<JSON object>'"
	if out["example"] == nil {
		out["example"] = ex
	}
	if name == "model_offers" || name == "available_models" || name == "pricing" {
		b, _ := json.Marshal(ex)
		out["json_command"] = a.cli() + " " + name + " '" + string(b) + "'"
		out["all_offers"] = a.cli() + " models offers --all"
	}
	return out
}

func (a app) reference() result {
	docs := result{}
	for name, s := range commands {
		if adminTool(name) {
			continue
		}
		d := a.help(name, s)
		d["mutating"] = s.mutating
		d["description"] = s.description
		d["inputSchema"] = commandSchema(s)
		docs[name] = d
	}
	aliases := result{}
	for k, v := range shortcuts {
		if !adminTool(v) {
			aliases[k] = v
		}
	}
	for k := range docs {
		if strings.Contains(k, "_") && !strings.HasPrefix(k, "login_") {
			aliases[strings.ReplaceAll(k, "_", " ")] = k
		}
	}
	return result{"version": version, "site": a.site, "commands": docs, "aliases": aliases, "preflight_tasks": taskNames()}
}
