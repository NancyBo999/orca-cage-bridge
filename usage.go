package main

import (
	"context"
	"time"
)

type cageWindow struct {
	Used     *float64 `json:"used_percentage"`
	Reset    int64    `json:"resets_at"`
	Observed int64    `json:"observed_at"`
}

type quotaAccount struct {
	ID, Status  string
	Enabled     bool
	Checking    bool   `json:"usage_checking"`
	UsageStatus string `json:"usage_status"`
	Quota       struct {
		Five cageWindow `json:"five_hour"`
		Week cageWindow `json:"seven_day"`
	}
}

type quotaRoster struct {
	Default  string `json:"default_account"`
	Accounts []quotaAccount
}

// This is the entire public usage response. No account label, email,
// identifier, scheduling configuration or credentials cross the pipe.
type usageWindow struct {
	Used     float64 `json:"used"`
	Observed int64   `json:"observed"`
	Reset    int64   `json:"reset"`
}

type usageReport struct {
	Status string       `json:"status"`
	Five   *usageWindow `json:"fiveHour,omitempty"`
	Week   *usageWindow `json:"sevenDay,omitempty"`
}

func (b bridge) quotaAccount(ctx context.Context) (quotaAccount, bool) {
	raw, err := b.agent(ctx, "claude-accounts.get")
	if err != nil {
		return quotaAccount{}, false
	}
	r, err := parseReply[quotaRoster](raw, b.config())
	if err != nil || r.Default == "" {
		return quotaAccount{}, false
	}
	var picked quotaAccount
	for _, a := range r.Accounts {
		if a.ID != r.Default {
			continue
		}
		if picked.ID != "" || !a.Enabled || a.Status != "ready" || a.UsageStatus == "identity_changed" {
			return quotaAccount{}, false
		}
		picked = a
	}
	return picked, picked.ID != ""
}

func (w cageWindow) public(now int64) *usageWindow {
	if w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Observed <= 0 || w.Observed > now+60 || w.Reset <= now || w.Reset <= w.Observed || w.Reset > now+8*86400 {
		return nil
	}
	return &usageWindow{*w.Used, w.Observed, w.Reset}
}

func (b bridge) readUsage(ctx context.Context, refresh bool) usageReport {
	none := usageReport{Status: "unavailable"}
	account, ok := b.quotaAccount(ctx)
	if !ok {
		return none
	}
	failed := false
	if refresh && !account.Checking {
		// Use Cage's quota-only refresh for the verified default. No model
		// prompt, project directory, account selection or scheduler update.
		id := account.ID
		failed = !b.agentAction(ctx, "claude-accounts.change", map[string]any{"action": "refresh", "id": id})
		account, ok = b.quotaAccount(ctx)
		if !ok || account.ID != id {
			return none
		}
	}
	now := time.Now().Unix()
	result := usageReport{Status: "current", Five: account.Quota.Five.public(now), Week: account.Quota.Week.public(now)}
	if result.Five == nil && result.Week == nil {
		return none
	}
	if failed || account.Checking || (account.UsageStatus != "reported" && account.UsageStatus != "partial") ||
		(result.Five != nil && now-result.Five.Observed > 900) || (result.Week != nil && now-result.Week.Observed > 900) {
		result.Status = "cached"
	}
	return result
}
