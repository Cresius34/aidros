package aidros

import (
	"time"
)

type MCPTimeouts struct {
	Connect int `json:"connect"`
	Call    int `json:"call"`
}

const (
	mcpConnectTimeoutDefault = 20
	mcpCallTimeoutDefault    = 120
)

const mcpTimeoutsKey = "mcp_timeouts"

func LoadMCPTimeouts() MCPTimeouts {
	var t MCPTimeouts
	if !getJSON(bkState, mcpTimeoutsKey, &t) {
		t = MCPTimeouts{Connect: mcpConnectTimeoutDefault, Call: mcpCallTimeoutDefault}
	}
	if t.Connect <= 0 {
		t.Connect = mcpConnectTimeoutDefault
	}
	if t.Call <= 0 {
		t.Call = mcpCallTimeoutDefault
	}
	return t
}

func SaveMCPTimeouts(t MCPTimeouts) error {
	if t.Connect <= 0 {
		t.Connect = mcpConnectTimeoutDefault
	}
	if t.Call <= 0 {
		t.Call = mcpCallTimeoutDefault
	}
	mcpConfigMu.Lock()
	defer mcpConfigMu.Unlock()
	return putJSON(bkState, mcpTimeoutsKey, t)
}

func effectiveConnectTimeout() time.Duration {
	return time.Duration(LoadMCPTimeouts().Connect) * time.Second
}

func effectiveCallTimeout() time.Duration {
	return time.Duration(LoadMCPTimeouts().Call) * time.Second
}
