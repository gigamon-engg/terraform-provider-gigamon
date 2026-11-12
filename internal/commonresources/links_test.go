package commonresources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
)

func TestValidateLinkScope(t *testing.T) {
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAzure, "ums-1")
	if err != nil {
		t.Fatalf("MakeTypedID() error = %v", err)
	}

	if err := validateLinkScope(LinkModel{MonitoringSessionId: types.StringValue(typedID)}); err != nil {
		t.Fatalf("validateLinkScope() returned unexpected error for valid UMS typed ID: %v", err)
	}

	if err := validateLinkScope(LinkModel{MonitoringSessionId: types.StringValue("")}); err == nil {
		t.Fatal("validateLinkScope() accepted an empty monitoring_session_id")
	}

	if err := validateLinkScope(LinkModel{MonitoringSessionId: types.StringValue("not-a-typed-id")}); err == nil {
		t.Fatal("validateLinkScope() accepted an invalid monitoring_session_id")
	}
}

func TestLegacyLinkMatches(t *testing.T) {
	link := &FMLink{
		Id:     "legacy-1",
		Source: FMLinkEndpoint{Id: "source-uuid"},
		Dest:   FMLinkEndpoint{Id: "dest-uuid"},
	}

	if !legacyLinkMatches("link::source-uuid::dest-uuid", link) {
		t.Fatal("legacyLinkMatches() did not match a valid legacy link ID")
	}

	if legacyLinkMatches("link::source-uuid::other-dest", link) {
		t.Fatal("legacyLinkMatches() matched a different legacy link ID")
	}

	if legacyLinkMatches("not-legacy", link) {
		t.Fatal("legacyLinkMatches() matched a non-legacy ID")
	}
}

func TestNormalizeTypedID(t *testing.T) {
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleApp, commonutils.TypeSlicing, "slice-123")
	if err != nil {
		t.Fatalf("MakeTypedID() error = %v", err)
	}

	if got := normalizeTypedID(typedID); got != "slice-123" {
		t.Fatalf("normalizeTypedID() = %q; want %q", got, "slice-123")
	}

	if got := normalizeTypedID("plain-source-id"); got != "plain-source-id" {
		t.Fatalf("normalizeTypedID() on plain ID = %q; want %q", got, "plain-source-id")
	}
}

func TestInferUMSEntityType(t *testing.T) {
	topology := map[string]any{
		"rawEndPoints": []any{
			map[string]any{"id": "raw-1", "type": "raw"},
		},
		"applications": []any{
			map[string]any{"id": "app-1", "name": "ping"},
		},
	}

	if got := inferUMSEntityType(topology, "raw-1"); got != "raw" {
		t.Fatalf("inferUMSEntityType() for raw endpoint = %q; want %q", got, "raw")
	}

	if got := inferUMSEntityType(topology, "app-1"); got != "application" {
		t.Fatalf("inferUMSEntityType() for application = %q; want %q", got, "application")
	}

	if got := inferUMSEntityType(topology, "missing-1"); got != "" {
		t.Fatalf("inferUMSEntityType() for missing entity = %q; want empty string", got)
	}
}
