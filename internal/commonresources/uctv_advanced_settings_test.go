package commonresources

import (
	"strings"
	"testing"

	"terraform-provider-gigamon/internal/commonutils"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUCTVAdvancedSettingsValidation(t *testing.T) {
	t.Run("valid defaults", func(t *testing.T) {
		data := UCTVAdvancedSettingsModel{
			MonitoringDomainID:             types.StringValue("11111111-1111-1111-1111-111111111111"),
			SecureTunnelRingBufferMemoryMB: types.Int64Value(64),
			PrecryptionRingBufferMemoryMB:  types.Int64Value(64),
			PrecryptionBufferFlushTimeout:  types.Int64Value(250),
			PrecryptionPathMTU:             types.Int64Value(9000),
		}
		if err := validateUCTVAdvancedSettings(data, false); err != nil {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("secure tunnel out of range", func(t *testing.T) {
		data := UCTVAdvancedSettingsModel{
			MonitoringDomainID:             types.StringValue("11111111-1111-1111-1111-111111111111"),
			SecureTunnelRingBufferMemoryMB: types.Int64Value(3),
			PrecryptionRingBufferMemoryMB:  types.Int64Value(64),
			PrecryptionBufferFlushTimeout:  types.Int64Value(250),
			PrecryptionPathMTU:             types.Int64Value(9000),
		}
		err := validateUCTVAdvancedSettings(data, false)
		if err == nil || !strings.Contains(err.Error(), "secure_tunnel_ring_buffer_memory_mb") {
			t.Fatalf("expected secure tunnel range error, got %v", err)
		}
	})

	t.Run("precryption flush timeout special case", func(t *testing.T) {
		data := UCTVAdvancedSettingsModel{
			MonitoringDomainID:             types.StringValue("11111111-1111-1111-1111-111111111111"),
			SecureTunnelRingBufferMemoryMB: types.Int64Value(64),
			PrecryptionRingBufferMemoryMB:  types.Int64Value(64),
			PrecryptionBufferFlushTimeout:  types.Int64Value(50),
			PrecryptionPathMTU:             types.Int64Value(9000),
		}
		err := validateUCTVAdvancedSettings(data, false)
		if err == nil || !strings.Contains(err.Error(), "precryption_buffer_flush_timeout") {
			t.Fatalf("expected flush timeout range error, got %v", err)
		}
	})
}

func TestUCTVAdvancedSettingsDefaultResetValues(t *testing.T) {
	defaults := defaultUCTVAdvancedSettingsDetails()
	if defaults.SecureTunnelRingBufferMemoryMB != 64 {
		t.Fatalf("expected secure tunnel default 64, got %d", defaults.SecureTunnelRingBufferMemoryMB)
	}
	if defaults.PrecryptionRingBufferMemoryMB != 64 {
		t.Fatalf("expected precryption ring default 64, got %d", defaults.PrecryptionRingBufferMemoryMB)
	}
	if defaults.PrecryptionBufferFlushTimeout != 250 {
		t.Fatalf("expected flush timeout default 250, got %d", defaults.PrecryptionBufferFlushTimeout)
	}
	if defaults.PrecryptionPathMTU != 9000 {
		t.Fatalf("expected MTU default 9000, got %d", defaults.PrecryptionPathMTU)
	}
}

func TestSetUCTVAdvancedSettingsStateNormalizesMonitoringDomainID(t *testing.T) {
	rawMDID := "35fd1dc0-a7aa-4f2b-873b-ee4f31c73537"
	typedMDID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeThirdPartyOrchestration, rawMDID)
	if err != nil {
		t.Fatalf("unexpected typed id error: %v", err)
	}

	for _, tc := range []struct {
		name  string
		input types.String
	}{
		{name: "typed input", input: types.StringValue(typedMDID)},
		{name: "raw input", input: types.StringValue(rawMDID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := UCTVAdvancedSettingsModel{MonitoringDomainID: tc.input}
			resp := []byte(`{"monitoringDomainId":"35fd1dc0-a7aa-4f2b-873b-ee4f31c73537","advancedSettingsDetails":{"secureTunnelRingBufferMemoryMb":64,"precryptionRingBufferMemoryMb":64,"precryptionBufferFlushTimeout":250,"precryptionPathMtu":9000}}`)

			if err := setUCTVAdvancedSettingsState(&data, rawMDID, resp); err != nil {
				t.Fatalf("unexpected state set error: %v", err)
			}

			if got := data.MonitoringDomainID.ValueString(); got != typedMDID {
				t.Fatalf("expected monitoring_domain_id to be typed %q, got %q", typedMDID, got)
			}
			if got := data.ID.ValueString(); got != typedMDID {
				t.Fatalf("expected resource id to be typed %q, got %q", typedMDID, got)
			}
		})
	}
}
