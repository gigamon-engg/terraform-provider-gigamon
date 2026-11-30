package commonresources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

func TestRefreshUpdatedUnifiedMonSessState(t *testing.T) {
	for _, scenario := range []string{"immediate", "stale then updated", "never updated", "server error", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reads := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/terraform/version/") {
					_, _ = writer.Write([]byte(`{"compatible":true}`))
					return
				}
				if strings.HasSuffix(request.URL.Path, "/monitoringSessions") {
					_, _ = writer.Write([]byte(`{"monitoringSessions":[]}`))
					return
				}
				reads++
				if scenario == "server error" {
					writer.WriteHeader(http.StatusInternalServerError)
					return
				}
				alias := "MS_INLINE"
				if scenario == "never updated" || scenario == "cancelled" || (scenario == "stale then updated" && reads <= 2) {
					alias = "inline-session"
				}
				_ = json.NewEncoder(writer).Encode(map[string]any{
					"unitedMonitoringSession": FMUnifiedMonSess{Id: "ums-1", Alias: alias, Platform: "aws"},
				})
				if scenario == "cancelled" && reads == 2 {
					cancel()
				}
			}))
			defer server.Close()
			client, err := fmclient.NewFmClient(ctx, "token", strings.TrimPrefix(server.URL, "https://"), true, "v6.15.9")
			if err != nil {
				t.Fatal(err)
			}
			ums := &UnifiedMonSess{fmClient: client}
			data := UnifiedMonSessModel{}
			err = ums.refreshUpdatedUnifiedMonSessState(ctx, &data, "ums-1", "MS_INLINE")
			switch scenario {
			case "never updated":
				if err == nil || !strings.Contains(err.Error(), `alias "inline-session" instead of "MS_INLINE"`) || reads != 10 {
					t.Fatalf("expected bounded alias mismatch error; reads=%d err=%v", reads, err)
				}
			case "server error":
				var fmErr *fmclient.FMErrors
				if !errors.As(err, &fmErr) || fmErr.ErrorCode() != http.StatusInternalServerError || reads != 1 {
					t.Fatalf("expected immediate API error; reads=%d err=%v", reads, err)
				}
			case "cancelled":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected cancellation, got %v", err)
				}
			default:
				if err != nil || data.Alias.ValueString() != "MS_INLINE" {
					t.Fatalf("expected updated alias, got %q err=%v", data.Alias.ValueString(), err)
				}
				if scenario == "immediate" && reads != 2 || scenario == "stale then updated" && reads != 4 {
					t.Fatalf("unexpected read count: %d", reads)
				}
			}
		})
	}
}

func TestUnifiedMonSessUpdateAlias(t *testing.T) {
	ctx := context.Background()
	ums := &UnifiedMonSess{}
	var schemaResponse resource.SchemaResponse
	ums.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, commonutils.TypeAWS, "ums-1")
	if err != nil {
		t.Fatal(err)
	}
	stateModel := UnifiedMonSessModel{
		Id:                    types.StringValue(typedID),
		Alias:                 types.StringValue("inline-session"),
		ConnectionId:          types.StringValue("conn-1"),
		MonitoringDomainId:    types.StringValue("md-1"),
		Inline:                types.BoolValue(true),
		AutoSplit:             types.BoolValue(false),
		SubMonitoringSessions: types.ListNull(types.StringType),
	}
	state := tfsdk.State{Schema: schemaResponse.Schema}
	if diagnostics := state.Set(ctx, &stateModel); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	planModel := stateModel
	planModel.Alias = types.StringValue("MS_INLINE")
	planState := tfsdk.State{Schema: schemaResponse.Schema}
	if diagnostics := planState.Set(ctx, &planModel); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	response := resource.ModifyPlanResponse{}
	ums.ModifyPlan(ctx, resource.ModifyPlanRequest{
		State: state,
		Plan:  tfsdk.Plan{Schema: schemaResponse.Schema, Raw: planState.Raw},
	}, &response)
	if !response.Diagnostics.HasError() {
		t.Fatal("expected alias change to be rejected during plan")
	}
	if got := response.Diagnostics[0].Summary(); got == "" || !strings.Contains(strings.ToLower(got), "not supported") {
		t.Fatalf("expected unsupported alias diagnostic, got %q", got)
	}
}

func TestValidateUnifiedMonSessAutoSplitConfigRejectsInlineAutoSplit(t *testing.T) {
	data := &UnifiedMonSessModel{
		Inline:    types.BoolValue(true),
		AutoSplit: types.BoolValue(true),
	}

	if err := validateUnifiedMonSessAutoSplitConfig(data); err == nil {
		t.Fatal("expected inline unified monitoring session with auto_split=true to be rejected")
	}
}

func TestValidateUnifiedMonSessAutoSplitConfigAllowsInlineManualSplit(t *testing.T) {
	data := &UnifiedMonSessModel{
		Inline:    types.BoolValue(true),
		AutoSplit: types.BoolValue(false),
	}

	if err := validateUnifiedMonSessAutoSplitConfig(data); err != nil {
		t.Fatalf("expected inline unified monitoring session with auto_split=false to be allowed, got %v", err)
	}
}

func TestShouldProviderAutoSplitUnifiedMonSess(t *testing.T) {
	tests := []struct {
		name     string
		input    UnifiedMonSessModel
		expected bool
	}{
		{
			name:     "non inline auto split enabled",
			input:    UnifiedMonSessModel{Inline: types.BoolValue(false), AutoSplit: types.BoolValue(true)},
			expected: true,
		},
		{
			name:     "inline auto split enabled",
			input:    UnifiedMonSessModel{Inline: types.BoolValue(true), AutoSplit: types.BoolValue(true)},
			expected: false,
		},
		{
			name:     "inline auto split disabled",
			input:    UnifiedMonSessModel{Inline: types.BoolValue(true), AutoSplit: types.BoolValue(false)},
			expected: false,
		},
	}

	for _, test := range tests {
		if got := shouldProviderAutoSplitUnifiedMonSess(test.input); got != test.expected {
			t.Fatalf("%s: expected %t, got %t", test.name, test.expected, got)
		}
	}
}
