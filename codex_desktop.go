package main

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

func isCodex(target string) bool { return target == "codex" || target == "codex-desktop" }

func providerLabel(site string) string {
	suffix := siteSuffix(site)
	if suffix == "" {
		return "TOK"
	}
	return "TOK · " + strings.ToUpper(suffix[1:])
}

func codexProvider(site, token string) (result, error) {
	command, args, err := tokenReader(token)
	if err != nil {
		return nil, err
	}
	return result{"name": providerLabel(site), "base_url": site + "/v1", "wire_api": "responses", "auth": result{"command": command, "args": args}}, nil
}

// Register one selectable provider without changing the user's default model,
// default provider, profiles or comments. Only rotate the exact owned block.
func desktopSettings(old []byte, site, token, previous string) ([]byte, error) {
	id := "tok-desktop" + siteSuffix(site)
	var doc struct {
		Providers map[string]any `toml:"model_providers"`
	}
	if !utf8.Valid(old) || toml.Unmarshal(old, &doc) != nil {
		return nil, configUnsafe
	}
	provider, e := codexProvider(site, token)
	if e != nil {
		return nil, e
	}
	block := func(p result) ([]byte, error) {
		// Omit the empty parent table to allow existing sibling providers.
		raw, err := toml.Marshal(result{"model_providers": result{id: p}})
		if err != nil {
			return nil, configUnsafe
		}
		return bytes.TrimPrefix(raw, []byte("[model_providers]\n")), nil
	}
	desired, e := block(provider)
	if e != nil {
		return nil, e
	}
	var data []byte
	if current, exists := doc.Providers[id]; exists {
		if sameJSON(current, provider) {
			return old, nil
		}
		if previous == "" {
			return nil, configConflict
		}
		prior, err := codexProvider(site, previous)
		if err != nil || !sameJSON(current, prior) {
			return nil, configConflict
		}
		before, err := block(prior)
		if err != nil || bytes.Count(old, before) != 1 {
			return nil, configConflict
		}
		data = bytes.Replace(old, before, desired, 1)
	} else {
		if previous != "" {
			return nil, configConflict
		}
		data = append(append(bytes.Clone(old), '\n'), desired...)
	}
	var next struct {
		Providers map[string]any `toml:"model_providers"`
	}
	if toml.Unmarshal(data, &next) != nil || !sameJSON(next.Providers[id], provider) {
		return nil, configConflict
	}
	return data, nil
}

func (a app) activation(target, model string, out result) {
	if !isCodex(target) {
		return
	}
	out["runtime_verified"] = false
	out["activation_state"] = "pending"
	out["provider"] = providerLabel(a.site)
	if target == "codex-desktop" {
		out["provider_id"] = "tok-desktop" + siteSuffix(a.site)
		out["activation_hint"] = "完全退出并重启 Codex 桌面端，在模型提供商中选择 " + providerLabel(a.site) + "，新建会话并确认模型 " + model + "。未看到提供商时请核对应用版本及配置目录。"
	} else {
		out["provider_id"] = "tok" + siteSuffix(a.site)
		out["activation_hint"] = "用 codex --profile tok" + siteSuffix(a.site) + " 启动新会话，用 /status 核对提供商和模型。"
	}
}
