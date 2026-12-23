package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFlagsJSONAndHelp(t *testing.T) {
	for name, samples := range map[string][][]string{
		"available_models": {{"--search", "glm-5.3", "--page", "2"}, {`{"page":2,"search":"glm-5.3"}`}},
		"pricing":          {{"--search=grok"}, {`{"search":"grok"}`}},
		"model_offers":     {{"--key-id", "42"}, {"--key_id=42"}, {`{"key_id":42}`}},
		"billing":          {{"--kind", "entries", "--ungrouped", "--page-size", "20"}, {`{"kind":"entries","ungrouped":true,"page_size":20}`}},
		"key_configure":    {{"--key-id", "1", "--skip-probe"}, {`{"key_id":1,"skip_probe":true}`}},
	} {
		var expected result
		for _, args := range samples {
			got, err := commands[name].arguments(args)
			if err != nil || expected != nil && !sameJSON(got, expected) {
				t.Fatal(name, err, got)
			}
			expected = got
		}
	}
	for _, args := range [][]string{{"--page", "0"}, {"--page", "1.5"}, {"--search"}, {"--page", "1", "--page", "2"}, {"--key-id", "2", "--key_id", "3"}, {"--search=x", "{}"}, {"--fake", "a"}, {"--search", "--page", "1"}} {
		if _, e := commands["model_offers"].arguments(args); e == nil {
			t.Fatal(args)
		}
	}
	a := app{site: developmentSite}
	for name, spec := range commands {
		if spec.fields == "" {
			continue
		}
		h := a.help(name, spec)
		if !strings.HasPrefix(h["flags"].(string), "subqcl --env dev "+name+" --") || h["example"] == nil {
			t.Fatal(name)
		}
	}
	_, err := a.run([]string{"pricing", "--unknown", "sensitive-example"})
	b, _ := json.Marshal(a.commandError("pricing", err))
	if strings.Contains(string(b), "sensitive-example") || !strings.Contains(string(b), "pricing --search") {
		t.Fatal(string(b))
	}
}

func TestBillingExportWaitExamples(t *testing.T) {
	for _, site := range []string{productionSite, developmentSite, previewSite} {
		a := app{site: site}
		help, err := a.run([]string{"billing", "export", "--help"})
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"wait_command", "resume_command"} {
			line, _ := help[field].(string)
			if !strings.HasPrefix(line, a.cli()+" ") || !strings.HasSuffix(line, " --wait") {
				t.Fatal(site, field, line)
			}
			got, args, err := selectSite(strings.Fields(line)[1:])
			if err != nil || got != site {
				t.Fatal(got, err)
			}
			args, err = normalizeCommands(args)
			if err != nil || args[0] != "billing_export" {
				t.Fatal(args, err)
			}
			body, err := commands[args[0]].arguments(args[1 : len(args)-1])
			if err != nil || (field == "resume_command" && (len(body) != 1 || body["export_id"] == nil)) {
				t.Fatal(body, err)
			}
		}
	}
}
