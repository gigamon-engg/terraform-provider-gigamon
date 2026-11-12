package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

const uctvAdvancedSettingsBasePath = "api/v1.3/cloud/uctvs/config"

var _ resource.Resource = &UCTVAdvancedSettings{}
var _ resource.ResourceWithImportState = &UCTVAdvancedSettings{}
var _ resource.ResourceWithModifyPlan = &UCTVAdvancedSettings{}
var _ resource.ResourceWithValidateConfig = &UCTVAdvancedSettings{}

func NewUCTVAdvancedSettings() resource.Resource {
	return &UCTVAdvancedSettings{}
}

type UCTVAdvancedSettings struct {
	fmClient *fmclient.FmClient
}

type UCTVAdvancedSettingsModel struct {
	ID                             types.String `tfsdk:"id"`
	MonitoringDomainID             types.String `tfsdk:"monitoring_domain_id"`
	SecureTunnelRingBufferMemoryMB types.Int64  `tfsdk:"secure_tunnel_ring_buffer_memory_mb"`
	PrecryptionRingBufferMemoryMB  types.Int64  `tfsdk:"precryption_ring_buffer_memory_mb"`
	PrecryptionBufferFlushTimeout  types.Int64  `tfsdk:"precryption_buffer_flush_timeout"`
	PrecryptionPathMTU             types.Int64  `tfsdk:"precryption_path_mtu"`
}

type fmUCTVAdvancedSettings struct {
	MonitoringDomainID      string                        `json:"monitoringDomainId,omitempty"`
	AdvancedSettingsDetails fmUCTVAdvancedSettingsDetails `json:"advancedSettingsDetails,omitempty"`
}

type fmUCTVAdvancedSettingsDetails struct {
	SecureTunnelRingBufferMemoryMB int64 `json:"secureTunnelRingBufferMemoryMb,omitempty"`
	PrecryptionRingBufferMemoryMB  int64 `json:"precryptionRingBufferMemoryMb,omitempty"`
	PrecryptionBufferFlushTimeout  int64 `json:"precryptionBufferFlushTimeout,omitempty"`
	PrecryptionPathMTU             int64 `json:"precryptionPathMtu,omitempty"`
}

func defaultUCTVAdvancedSettingsDetails() fmUCTVAdvancedSettingsDetails {
	return fmUCTVAdvancedSettingsDetails{
		SecureTunnelRingBufferMemoryMB: 64,
		PrecryptionRingBufferMemoryMB:  64,
		PrecryptionBufferFlushTimeout:  250,
		PrecryptionPathMTU:             9000,
	}
}

func valueInt64OrDefault(value types.Int64, defaultValue int64) int64 {
	if value.IsNull() || value.IsUnknown() {
		return defaultValue
	}
	return value.ValueInt64()
}

func (r *UCTVAdvancedSettings) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_uctv_advanced_settings"
}

func (r *UCTVAdvancedSettings) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "UCT-V advanced settings for a monitoring domain.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The monitoring domain ID backing this UCT-V advanced settings resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"monitoring_domain_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Monitoring domain ID used in the UCT-V config URL.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"secure_tunnel_ring_buffer_memory_mb": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(64),
				MarkdownDescription: "Secure tunnel ring buffer memory in MB. Range 4-256.",
				Validators: []validator.Int64{
					int64validator.Between(4, 256),
				},
			},
			"precryption_ring_buffer_memory_mb": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(64),
				MarkdownDescription: "Precryption ring buffer memory in MB. Range 4-256.",
				Validators: []validator.Int64{
					int64validator.Between(4, 256),
				},
			},
			"precryption_buffer_flush_timeout": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(250),
				MarkdownDescription: "Precryption buffer flush timeout in ms. 0 disables the flush timeout; valid values are 0 or 100-1000.",
				Validators: []validator.Int64{
					int64validator.Between(0, 1000),
				},
			},
			"precryption_path_mtu": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(9000),
				MarkdownDescription: "Precryption path MTU. Range 512-9000.",
				Validators: []validator.Int64{
					int64validator.Between(512, 9000),
				},
			},
		},
	}
}

func (r *UCTVAdvancedSettings) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *fmclient.FmClient, got: %T. Report the issue to Gigamon", req.ProviderData),
		)
		return
	}

	r.fmClient = fmClient
}

func (r *UCTVAdvancedSettings) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateUCTVAdvancedSettings(data, true); err != nil {
		resp.Diagnostics.AddError("Invalid UCT-V advanced settings", err.Error())
	}
}

func (r *UCTVAdvancedSettings) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateUCTVAdvancedSettings(plan, true); err != nil {
		resp.Diagnostics.AddError("Invalid UCT-V advanced settings", err.Error())
	}
}

func (r *UCTVAdvancedSettings) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, err := buildUCTVAdvancedSettingsPayload(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid UCT-V advanced settings", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to encode UCT-V advanced settings payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PUT",
		uctvAdvancedSettingsBasePath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create UCT-V advanced settings", err.Error())
		return
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Unable to read UCT-V advanced settings after create", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UCTVAdvancedSettings) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.readIntoState(ctx, &data); err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read UCT-V advanced settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UCTVAdvancedSettings) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, err := buildUCTVAdvancedSettingsPayload(plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid UCT-V advanced settings", err.Error())
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to encode UCT-V advanced settings payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PUT",
		uctvAdvancedSettingsBasePath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update UCT-V advanced settings", err.Error())
		return
	}

	if err := r.readIntoState(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Unable to read UCT-V advanced settings after update", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *UCTVAdvancedSettings) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UCTVAdvancedSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid monitoring_domain_id", err.Error())
		return
	}

	payload := buildResetUCTVAdvancedSettingsPayload(rawMDID)
	body, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to encode UCT-V reset payload", err.Error())
		return
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"PUT",
		uctvAdvancedSettingsBasePath,
		nil,
		nil,
		bytes.NewBuffer(body),
		"application/json",
	)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			return
		}
		resp.Diagnostics.AddError("Unable to reset UCT-V advanced settings to defaults", err.Error())
		return
	}
}

func (r *UCTVAdvancedSettings) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("monitoring_domain_id"), req, resp)
}

func (r *UCTVAdvancedSettings) readIntoState(ctx context.Context, data *UCTVAdvancedSettingsModel) error {
	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}

	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("%s/%s", uctvAdvancedSettingsBasePath, rawMDID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return err
	}

	return setUCTVAdvancedSettingsState(data, rawMDID, respBytes)
}

func parseUCTVAdvancedSettingsResponse(respBytes []byte) (fmUCTVAdvancedSettings, error) {
	var result fmUCTVAdvancedSettings
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return fmUCTVAdvancedSettings{}, err
	}
	if strings.TrimSpace(result.MonitoringDomainID) == "" && result.AdvancedSettingsDetails == (fmUCTVAdvancedSettingsDetails{}) {
		return fmUCTVAdvancedSettings{}, fmt.Errorf("UCTV advanced settings response is empty")
	}
	return result, nil
}

func setUCTVAdvancedSettingsState(data *UCTVAdvancedSettingsModel, rawMDID string, respBytes []byte) error {
	fmData, err := parseUCTVAdvancedSettingsResponse(respBytes)
	if err != nil {
		return err
	}
	if strings.TrimSpace(fmData.MonitoringDomainID) == "" {
		fmData.MonitoringDomainID = rawMDID
	}

	typedMonitoringDomainID, typedErr := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, commonutils.TypeThirdPartyOrchestration, rawMDID)
	if typedErr == nil {
		data.MonitoringDomainID = types.StringValue(typedMonitoringDomainID)
		data.ID = types.StringValue(typedMonitoringDomainID)
	} else {
		data.MonitoringDomainID = types.StringValue(fmData.MonitoringDomainID)
		data.ID = types.StringValue(rawMDID)
	}

	data.SecureTunnelRingBufferMemoryMB = types.Int64Value(fmData.AdvancedSettingsDetails.SecureTunnelRingBufferMemoryMB)
	data.PrecryptionRingBufferMemoryMB = types.Int64Value(fmData.AdvancedSettingsDetails.PrecryptionRingBufferMemoryMB)
	data.PrecryptionBufferFlushTimeout = types.Int64Value(fmData.AdvancedSettingsDetails.PrecryptionBufferFlushTimeout)
	data.PrecryptionPathMTU = types.Int64Value(fmData.AdvancedSettingsDetails.PrecryptionPathMTU)
	return nil
}

func buildUCTVAdvancedSettingsPayload(data UCTVAdvancedSettingsModel) (fmUCTVAdvancedSettings, error) {
	if err := validateUCTVAdvancedSettings(data, false); err != nil {
		return fmUCTVAdvancedSettings{}, err
	}

	rawMDID, err := normalizeMaybeTypedID(data.MonitoringDomainID.ValueString())
	if err != nil {
		return fmUCTVAdvancedSettings{}, fmt.Errorf("invalid monitoring_domain_id: %w", err)
	}

	return fmUCTVAdvancedSettings{
		MonitoringDomainID: rawMDID,
		AdvancedSettingsDetails: fmUCTVAdvancedSettingsDetails{
			SecureTunnelRingBufferMemoryMB: valueInt64OrDefault(data.SecureTunnelRingBufferMemoryMB, 64),
			PrecryptionRingBufferMemoryMB:  valueInt64OrDefault(data.PrecryptionRingBufferMemoryMB, 64),
			PrecryptionBufferFlushTimeout:  valueInt64OrDefault(data.PrecryptionBufferFlushTimeout, 250),
			PrecryptionPathMTU:             valueInt64OrDefault(data.PrecryptionPathMTU, 9000),
		},
	}, nil
}

func buildResetUCTVAdvancedSettingsPayload(rawMDID string) fmUCTVAdvancedSettings {
	return fmUCTVAdvancedSettings{
		MonitoringDomainID:      strings.TrimSpace(rawMDID),
		AdvancedSettingsDetails: defaultUCTVAdvancedSettingsDetails(),
	}
}

func validateUCTVAdvancedSettings(data UCTVAdvancedSettingsModel, allowUnknowns bool) error {
	if isMissingRequiredString(data.MonitoringDomainID, allowUnknowns) {
		return fmt.Errorf("monitoring_domain_id is required")
	}
	if err := validateUCTVIntRange(data.SecureTunnelRingBufferMemoryMB, allowUnknowns, "secure_tunnel_ring_buffer_memory_mb", 4, 256); err != nil {
		return err
	}
	if err := validateUCTVIntRange(data.PrecryptionRingBufferMemoryMB, allowUnknowns, "precryption_ring_buffer_memory_mb", 4, 256); err != nil {
		return err
	}
	if err := validateUCTVFlushTimeout(data.PrecryptionBufferFlushTimeout, allowUnknowns); err != nil {
		return err
	}
	if err := validateUCTVIntRange(data.PrecryptionPathMTU, allowUnknowns, "precryption_path_mtu", 512, 9000); err != nil {
		return err
	}
	return nil
}

func validateUCTVIntRange(value types.Int64, allowUnknowns bool, field string, min, max int64) error {
	if value.IsNull() {
		if allowUnknowns {
			return nil
		}
		return fmt.Errorf("%s is required", field)
	}
	if value.IsUnknown() {
		if allowUnknowns {
			return nil
		}
		return fmt.Errorf("%s is required", field)
	}
	actual := value.ValueInt64()
	if actual < min || actual > max {
		return fmt.Errorf("%s must be between %d and %d inclusive; got %d", field, min, max, actual)
	}
	return nil
}

func validateUCTVFlushTimeout(value types.Int64, allowUnknowns bool) error {
	if value.IsNull() {
		if allowUnknowns {
			return nil
		}
		return fmt.Errorf("precryption_buffer_flush_timeout is required")
	}
	if value.IsUnknown() {
		if allowUnknowns {
			return nil
		}
		return fmt.Errorf("precryption_buffer_flush_timeout is required")
	}
	actual := value.ValueInt64()
	if actual == 0 {
		return nil
	}
	if actual < 100 || actual > 1000 {
		return fmt.Errorf("precryption_buffer_flush_timeout must be either 0 or between 100 and 1000 inclusive; got %d", actual)
	}
	return nil
}
