package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestProbeNeverDeliversTaskInAlternateFolder(t *testing.T) {
	input := `{"type":"control_request","request_id":"orca-model-discovery","request":{"subtype":"list_models"}}` + "\n" +
		`{"type":"control_request","request_id":"orca-model-settings","request":{"subtype":"get_settings"}}` + "\n" +
		`{"type":"control_request","request_id":"orca-signin-discovery","request":{"subtype":"initialize","systemPrompt":"PRIVATE"}}` + "\n"
	var buf bytes.Buffer
	if err := pump(strings.NewReader(input), &buf, true); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(buf.Bytes(), []byte("\n")) != 3 || strings.Contains(buf.String(), "PRIVATE") {
		t.Error("probe altered or host content forwarded")
	}
	for _, line := range []string{`{"type":"user","message":{"role":"user","content":"PRIVATE"}}`,
		`{"type":"control_request","request_id":"orca-model-discovery","request":{"subtype":"initialize"}}`,
		`{"type":"control_request","request_id":"arbitrary","request":{"subtype":"list_models"}}`, `{}`, "bad json"} {
		buf.Reset()
		if err := pump(strings.NewReader(input+line+"\n"), &buf, true); err == nil || strings.Contains(buf.String(), "PRIVATE") || strings.Contains(buf.String(), line+"\n") {
			t.Errorf("probe accepted %s", line)
		}
	}
}
func TestChatRoundTripAndPermissions(t *testing.T) {
	user := `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("试", 256000) + `"}}`
	for _, line := range []string{user, `{"type":"control_request","request_id":"stop","request":{"subtype":"interrupt"}}`,
		`{"type":"control_response","response":{"request_id":"42","subtype":"success","response":{"behavior":"deny","message":"no"}}}`,
		`{"type":"control_request","request_id":"model","request":{"subtype":"set_model","model":"sonnet"}}`,
		`{"type":"keep_alive"}`} {
		var out bytes.Buffer
		if err := pump(strings.NewReader(line+"\n"), &out, false); err != nil || out.String() != line+"\n" {
			t.Error("ordinary frame changed", err)
		}
	}
	for mode, want := range map[string]string{"bypassPermissions": "default", "auto": "default", "acceptEdits": "default", "default": "default", "plan": "plan"} {
		var out bytes.Buffer
		input := `{"type":"control_request","request_id":"id1","request":{"subtype":"set_permission_mode","mode":"` + mode + `"}}`
		if err := pump(strings.NewReader(input), &out, false); err != nil {
			t.Error(err)
		}
		var x struct {
			RequestID string `json:"request_id"`
			Request   struct{ Mode string }
		}
		if json.Unmarshal(out.Bytes(), &x) != nil || x.RequestID != "id1" || x.Request.Mode != want {
			t.Errorf("mode %s -> %s", mode, x.Request.Mode)
		}
	}
}
func TestNoRuntimeHookInjection(t *testing.T) {
	message := `{"type":"control_request","request_id":"r","request":{"subtype":"initialize","sdkMcpServers":["HOST"],"hooks":{"HOST":[]},"perTaskStopAffordance":true}}`
	var out bytes.Buffer
	if err := pump(strings.NewReader(message), &out, false); err != nil || strings.Contains(out.String(), "HOST") || !strings.Contains(out.String(), "perTaskStopAffordance") {
		t.Error("init not filtered", err)
	}
	for _, line := range []string{"not-json", `{"type":"control_request","request_id":"1","request":{"subtype":"mcp_set_servers","servers":{}}}`,
		`{"type":"control_request","request_id":"1","request":{"subtype":"apply_flag_settings","settings":{"env":{}}}}`,
		`{"type":"control_request","request_id":"1","request":{"subtype":"set_permission_mode","mode":"insecure"}}`, `{"type":"update_environment_variables","variables":{"KEY":"bad"}}`} {
		out.Reset()
		if err := pump(strings.NewReader(line), &out, false); err == nil || out.Len() != 0 {
			t.Error("dangerous frame forwarded", line)
		}
	}
}

func TestCommandCatalogDropsOrcaPromptServers(t *testing.T) {
	list := `{"type":"control_request","request_id":"orca-command-discovery","request":{"subtype":"initialize","hooks":{"HOST":"value"}}}` + "\n"
	servers := `{"type":"control_request","request_id":"orca-user-prompts","request":{"subtype":"mcp_set_servers","servers":{"HOST":{"command":"secret"}}}}` + "\n"
	var out bytes.Buffer
	if err := pump(strings.NewReader(list+servers), &out, true); err != nil || !strings.Contains(out.String(), "orca-command-discovery") || strings.Contains(out.String(), "HOST") || bytes.Count(out.Bytes(), []byte("\n")) != 1 {
		t.Error("slash command query rejected or host MCP leaked", err)
	}
}
func TestRuntimeEffortAndTaskControls(t *testing.T) {
	for _, data := range []string{
		`"subtype":"apply_flag_settings","settings":{"effortLevel":"xhigh","ultracode":false}`,
		`"subtype":"apply_flag_settings","settings":{"fastMode":true}`,
		`"subtype":"apply_flag_settings","settings":{"effortLevel":null}`,
		`"subtype":"cancel_async_message","message_uuid":"id"`,
		`"subtype":"background_tasks","tool_use_id":"id"`,
		`"subtype":"rename_session","title":"a b","source":"host"`,
	} {
		line := `{"type":"control_request","request_id":"x","request":{` + data + `}}`
		b, err := filterLine([]byte(line), false)
		var f fields
		if err != nil || json.Unmarshal(b, &f) != nil || f.text("request_id") != "x" {
			t.Errorf("lost supported control %s", data)
		}
	}
	for _, unsafe := range []string{`{"env":{"ANTHROPIC_API_KEY":"X"}}`, `{"effortLevel":"BAD"}`, `{"permissions":{"defaultMode":"bypassPermissions"}}`, `{"fastMode":23}`, `{}`} {
		if _, err := filterLine([]byte(`{"type":"control_request","request_id":"x","request":{"subtype":"apply_flag_settings","settings":`+unsafe+`}}`), false); err == nil {
			t.Error("unsafe settings change accepted")
		}
	}
}
