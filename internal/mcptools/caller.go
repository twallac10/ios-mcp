package mcptools

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var errReadOnlyCaller = errors.New("this caller has read-only access: create_event needs a signed-in user")

// requireWriter refuses callers that may only read. In Azure, Easy Auth authenticates every request,
// strips any client-supplied X-MS-CLIENT-PRINCIPAL, and adds its own with the token's claims. Only a
// signed-in user (a delegated token carrying the access_as_user scope, as Claude's connector gets) may
// write. App-only callers, such as the software factory's read-only access, can only read. With no
// principal at all (local `func start`, where Easy Auth doesn't run) the caller is trusted.
// On refusal it also returns the claim types (never values) it saw, for the log.
func requireWriter(req *mcp.CallToolRequest) ([]string, error) {
	if req == nil || req.Extra == nil || req.Extra.Header == nil {
		return nil, nil
	}
	raw := req.Extra.Header.Get("X-MS-CLIENT-PRINCIPAL")
	if raw == "" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, errReadOnlyCaller
	}
	var p struct {
		Claims []struct {
			Typ string `json:"typ"`
			Val string `json:"val"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, errReadOnlyCaller
	}
	types := make([]string, 0, len(p.Claims))
	for _, c := range p.Claims {
		types = append(types, c.Typ)
		if c.Typ == "http://schemas.microsoft.com/identity/claims/scope" || c.Typ == "scp" {
			if slices.Contains(strings.Fields(c.Val), "access_as_user") {
				return nil, nil
			}
		}
	}
	return types, errReadOnlyCaller
}
