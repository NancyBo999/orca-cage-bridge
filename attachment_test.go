package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const folderGrant = `{"type":"control_request","request_id":"att-1","request":{"subtype":"apply_flag_settings","settings":{"permissions":{"additionalDirectories":["/mac/example/Library/Application Support/orca/agent-session-attachments/00000000-0000-4000-8000-000000000003"],"allow":["Read(//mac/example/Library/Application Support/orca/agent-session-attachments/00000000-0000-4000-8000-000000000003/**)"]}}}}` + "\n"

func TestSwitchToClaudeWithExistingAttachments(t *testing.T) {
	s := newSandbox(t)
	model := `{"type":"control_request","request_id":"next","request":{"subtype":"set_model","model":"claude-opus-5-6"}}` + "\n"
	code, out, diag := s.run(context.Background(), s.dir, native, folderGrant+model+prompt)
	if code != 0 || diag != "" {
		t.Fatalf("attachment grant killed provider: code=%d diag=%q", code, diag)
	}
	response, rest, found := strings.Cut(out, "\n")
	var f struct {
		Type     string
		Response struct {
			Subtype string
			ID      string `json:"request_id"`
			Error   string
		}
	}
	if !found || json.Unmarshal([]byte(response), &f) != nil || f.Type != "control_response" || f.Response.Subtype != "error" || f.Response.ID != "att-1" || f.Response.Error == "" || strings.Contains(out, "/mac/example") {
		t.Fatalf("expected a private, correlated refusal: %s", response)
	}
	if rest != model+prompt {
		t.Fatal("lost model control or next prompt")
	}
}
func TestFolderGrantDoesNotAdmitSettingsOrTurnCatalogIntoChat(t *testing.T) {
	s := newSandbox(t)
	for _, in := range []string{
		strings.Replace(folderGrant, `"permissions"`, `"env":{"KEY":"PRIVATE"},"permissions"`, 1),
		strings.Replace(folderGrant, `"allow"`, `"defaultMode":"bypassPermissions","allow"`, 1),
	} {
		if code, out, _ := s.run(context.Background(), s.dir, native, in+prompt); code != 65 || out != "" {
			t.Fatalf("accepted mixed settings %d", code)
		}
	}
	if code, out, _ := s.run(context.Background(), s.dir, discovery, folderGrant+prompt); code != 65 || out != "" {
		t.Fatal("catalog grant permitted")
	}
}
