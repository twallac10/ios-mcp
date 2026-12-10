package mcptools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/twallac10/ios-mcp/internal/icloud"
)

// principal builds the X-MS-CLIENT-PRINCIPAL header Easy Auth adds for an authenticated caller.
func principal(t *testing.T, claims map[string]string) http.Header {
	t.Helper()
	type claim struct {
		Typ string `json:"typ"`
		Val string `json:"val"`
	}
	var cs []claim
	for k, v := range claims {
		cs = append(cs, claim{k, v})
	}
	b, err := json.Marshal(map[string]any{"auth_typ": "aad", "claims": cs})
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{}
	h.Set("X-MS-CLIENT-PRINCIPAL", base64.StdEncoding.EncodeToString(b))
	return h
}

func callReq(h http.Header) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: h}}
}

var dentist = CreateEventArgs{Calendar: "Home", Title: "Dentist", Start: "2026-11-17T09:00:00-06:00", End: "2026-11-17T10:00:00-06:00"}

const scopeClaim = "http://schemas.microsoft.com/identity/claims/scope"

func TestCreateEvent_RefusesAppOnlyCallers(t *testing.T) {
	fake := &fakeClient{calendars: []icloud.Calendar{{Path: "/1/calendars/home/", Name: "Home"}}}
	svc, _ := newTestService(fake, "Home")

	// An app-only token (e.g. the software factory's read-only access): roles, no delegated scope.
	h := principal(t, map[string]string{"roles": "Calendar.Read", "idtyp": "app"})
	_, _, err := svc.createEvent(context.Background(), callReq(h), dentist)
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("err = %v, want a read-only refusal", err)
	}
	if len(fake.createCalls) != 0 {
		t.Errorf("created %d events, want none", len(fake.createCalls))
	}
}

func TestCreateEvent_AllowsSignedInUser(t *testing.T) {
	fake := &fakeClient{calendars: []icloud.Calendar{{Path: "/1/calendars/home/", Name: "Home"}}}
	svc, _ := newTestService(fake, "Home")

	h := principal(t, map[string]string{scopeClaim: "access_as_user", "name": "Terry"})
	if _, _, err := svc.createEvent(context.Background(), callReq(h), dentist); err != nil {
		t.Fatalf("createEvent: %v", err)
	}
	if len(fake.createCalls) != 1 {
		t.Errorf("created %d events, want 1", len(fake.createCalls))
	}
}

func TestCreateEvent_RefusesUnreadablePrincipal(t *testing.T) {
	fake := &fakeClient{calendars: []icloud.Calendar{{Path: "/1/calendars/home/", Name: "Home"}}}
	svc, _ := newTestService(fake, "Home")

	h := http.Header{}
	h.Set("X-MS-CLIENT-PRINCIPAL", "%%%not-base64")
	if _, _, err := svc.createEvent(context.Background(), callReq(h), dentist); err == nil {
		t.Fatal("createEvent succeeded with an unreadable principal, want refusal")
	}
	if len(fake.createCalls) != 0 {
		t.Errorf("created %d events, want none", len(fake.createCalls))
	}
}

func TestReadToolsWorkForAppOnlyCallers(t *testing.T) {
	fake := &fakeClient{calendars: []icloud.Calendar{{Path: "/1/calendars/home/", Name: "Home"}}}
	svc, _ := newTestService(fake, "Home")
	h := principal(t, map[string]string{"roles": "Calendar.Read", "idtyp": "app"})
	if _, out, err := svc.listCalendars(context.Background(), callReq(h), ListCalendarsArgs{}); err != nil || len(out.Calendars) != 1 {
		t.Fatalf("listCalendars = %+v, %v; want one calendar", out, err)
	}
}

func TestCreateEvent_InAzureRefusesMissingPrincipal(t *testing.T) {
	t.Setenv("WEBSITE_SITE_NAME", "ios-mcp") // set by Azure on every Function App
	fake := &fakeClient{calendars: []icloud.Calendar{{Path: "/1/calendars/home/", Name: "Home"}}}
	svc, _ := newTestService(fake, "Home")
	// Easy Auth off or misconfigured: no principal header at all.
	if _, _, err := svc.createEvent(context.Background(), callReq(http.Header{}), dentist); err == nil {
		t.Fatal("createEvent succeeded in Azure without a principal, want refusal")
	}
	if len(fake.createCalls) != 0 {
		t.Errorf("created %d events, want none", len(fake.createCalls))
	}
}
