// Copyright (c) Gigamon, Inc.

package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

var _ resource.Resource = &UnifiedMonSess{}
var _ resource.ResourceWithImportState = &UnifiedMonSess{}
var _ resource.ResourceWithValidateConfig = &UnifiedMonSess{}
var _ resource.ResourceWithModifyPlan = &UnifiedMonSess{}

func NewUnifiedMonSess() resource.Resource {
	return &UnifiedMonSess{}
}

type UnifiedMonSess struct {
	fmClient *fmclient.FmClient
}

type UnifiedMonSessModel struct {
	ConnectionId          types.String `tfsdk:"connection_id"`
	MonitoringDomainId    types.String `tfsdk:"monitoring_domain_id"`
	Alias                 types.String `tfsdk:"alias"`
	Description           types.String `tfsdk:"description"`
	Inline                types.Bool   `tfsdk:"inline"`
	InlineSourceId        types.String `tfsdk:"inline_source_id"`
	Id                    types.String `tfsdk:"id"`
	Platform              types.String `tfsdk:"platform"`
	AutoSplit             types.Bool   `tfsdk:"auto_split"`
	SplitStatus           types.String `tfsdk:"split_status"`
	SubMonitoringSessions types.List   `tfsdk:"sub_monitoring_session_ids"`
	DeploymentStatus      types.String `tfsdk:"deployment_status"`
}

type FMUnifiedMonSess struct {
	Id                   string   `json:"id,omitempty"`
	Alias                string   `json:"alias,omitempty"`
	Description          string   `json:"description,omitempty"`
	Inline               *bool    `json:"inline,omitempty"`
	Platform             string   `json:"platform,omitempty"`
	MonitoringDomainId   string   `json:"monitoringDomainId,omitempty"`
	ConnectionIds        []string `json:"connIds,omitempty"`
	DeploymentStatus     string   `json:"deploymentStatus,omitempty"`
	SplitStatus          string   `json:"splitStatus,omitempty"`
	MonitoringSessionIds []string `json:"monitoringSessionIds,omitempty"`
}

type fmUnifiedMonSessListResponse struct {
	UnitedMonitoringSessions []FMUnifiedMonSess `json:"unitedMonitoringSessions"`
}

type fmUnifiedMonSessGetResponse struct {
	UnitedMonitoringSession FMUnifiedMonSess `json:"unitedMonitoringSession"`
}

type fmUnifiedSubMonitoringSessionsResponse struct {
	MonitoringSessions []FMMonSess `json:"monitoringSessions"`
}

func (ums *UnifiedMonSess) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_unified_monitoring_session"
}

func (ums *UnifiedMonSess) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gigamon unified monitoring session used for inline V-Series workflows.",
		Attributes: map[string]schema.Attribute{
			"alias": schema.StringAttribute{
				MarkdownDescription: "Name of the unified monitoring session.",
				Required:            true,
			},
			"connection_id": schema.StringAttribute{
				MarkdownDescription: "Connection ID associated with this unified monitoring session.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"monitoring_domain_id": schema.StringAttribute{
				MarkdownDescription: "Monitoring domain ID associated with this unified monitoring session.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description for the unified monitoring session.",
				Optional:            true,
			},
			"inline": schema.BoolAttribute{
				MarkdownDescription: "Whether this unified monitoring session is inline-enabled.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"inline_source_id": schema.StringAttribute{
				MarkdownDescription: "Typed raw endpoint ID for the FM-created inline source entity when present.",
				Computed:            true,
			},
			"platform": schema.StringAttribute{
				MarkdownDescription: "Platform of the unified monitoring session.",
				Computed:            true,
			},
			"auto_split": schema.BoolAttribute{
				MarkdownDescription: "Whether Terraform should conditionally invoke split when required. Inline unified monitoring sessions default to provider-managed split via gigamon_inline_vseries_deployment and should leave this disabled.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"split_status": schema.StringAttribute{
				MarkdownDescription: "Split status reported by FM for this unified monitoring session.",
				Computed:            true,
			},
			"sub_monitoring_session_ids": schema.ListAttribute{
				MarkdownDescription: "Typed monitoring session IDs discovered after split.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"deployment_status": schema.StringAttribute{
				MarkdownDescription: "Deployment status of this unified monitoring session.",
				Computed:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "Typed ID of this unified monitoring session.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (ums *UnifiedMonSess) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data UnifiedMonSessModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateUnifiedMonSessAutoSplitConfig(&data); err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("auto_split"),
			"Invalid auto_split For Inline Unified Monitoring Session",
			err.Error(),
		)
	}
}

func (ums *UnifiedMonSess) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var stateData, planData UnifiedMonSessModel
	resp.Diagnostics.Append(req.State.Get(ctx, &stateData)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planData)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if stateData.Alias.IsNull() || stateData.Alias.IsUnknown() || planData.Alias.IsNull() || planData.Alias.IsUnknown() {
		return
	}
	if stateData.Alias.ValueString() != planData.Alias.ValueString() {
		resp.Diagnostics.AddError(
			"Alias edit is not supported",
			"Changing the alias of a gigamon_unified_monitoring_session is not supported. Keep the alias unchanged or create a new resource.",
		)
	}
}

func (ums *UnifiedMonSess) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
	ums.fmClient = fmClient
}

func (ums *UnifiedMonSess) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UnifiedMonSessModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mdId, err := commonutils.UUIDFromTypedID(data.MonitoringDomainId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Monitoring Domain ID", err.Error())
		return
	}
	connId, err := commonutils.UUIDFromTypedID(data.ConnectionId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Connection ID", err.Error())
		return
	}

	payload := map[string]any{
		"alias":              data.Alias.ValueString(),
		"monitoringDomainId": mdId,
		"connIds":            []string{connId},
		"inline":             data.Inline.ValueBool(),
	}
	if !data.Description.IsNull() {
		payload["description"] = data.Description.ValueString()
	}

	platformType, err := commonutils.TypeFromTypedID(data.MonitoringDomainId.ValueString())
	if err == nil {
		payload["platform"] = string(platformType)
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to convert payload to JSON", err.Error())
		return
	}

	respBytes, err := ums.fmClient.DoRequest(
		ctx,
		"POST",
		"api/v1.3/cloud/unitedMonitoringSessions",
		nil,
		nil,
		bytes.NewBuffer(jsonData),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create unified monitoring session",
			fmt.Sprintf("create payload %v failed: %v", payload, err),
		)
		return
	}

	var createResp FMUnifiedMonSess
	if err := json.Unmarshal(respBytes, &createResp); err != nil {
		resp.Diagnostics.AddError("Unable to decode unified monitoring session create response", err.Error())
		return
	}

	if createResp.Id == "" {
		refreshed, refreshErr := ums.getUnifiedMSByAlias(ctx, data.Alias.ValueString())
		if refreshErr != nil {
			resp.Diagnostics.AddError("Unable to discover created unified monitoring session", refreshErr.Error())
			return
		}
		createResp = *refreshed
	}

	if shouldProviderAutoSplitUnifiedMonSess(data) && ums.shouldSplit(createResp) {
		if err := ums.splitUnifiedMonitoringSession(ctx, createResp.Id); err != nil {
			resp.Diagnostics.AddError("Unable to split unified monitoring session", err.Error())
			return
		}
	}

	if err := ums.refreshUnifiedMonSessState(ctx, &data, createResp.Id); err != nil {
		resp.Diagnostics.AddError("Unable to refresh unified monitoring session", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (ums *UnifiedMonSess) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UnifiedMonSessModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := commonutils.UUIDFromTypedID(data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Unified Monitoring Session ID", err.Error())
		return
	}

	if err := ums.refreshUnifiedMonSessState(ctx, &data, rawID); err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read unified monitoring session", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (ums *UnifiedMonSess) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state UnifiedMonSessModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validateUnifiedMonSessAutoSplitConfig(&plan); err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("auto_split"),
			"Invalid auto_split For Inline Unified Monitoring Session",
			err.Error(),
		)
		return
	}
	if state.Alias.ValueString() != plan.Alias.ValueString() {
		resp.Diagnostics.AddError(
			"Immutable alias",
			"The alias of a unified monitoring session is immutable. Replace the resource to change it.",
		)
		return
	}

	rawID, err := commonutils.UUIDFromTypedID(state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Unified Monitoring Session ID", err.Error())
		return
	}

	payload := map[string]any{
		"alias":  plan.Alias.ValueString(),
		"inline": plan.Inline.ValueBool(),
	}
	if !plan.Description.IsNull() {
		payload["description"] = plan.Description.ValueString()
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		resp.Diagnostics.AddError("Unable to convert unified monitoring session update payload", err.Error())
		return
	}

	_, err = ums.fmClient.DoRequest(
		ctx,
		"PATCH",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		bytes.NewBuffer(jsonData),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update unified monitoring session", err.Error())
		return
	}

	if shouldProviderAutoSplitUnifiedMonSess(plan) {
		fresh, refreshErr := ums.getUnifiedMSByID(ctx, rawID)
		if refreshErr == nil && ums.shouldSplit(*fresh) {
			if err := ums.splitUnifiedMonitoringSession(ctx, rawID); err != nil {
				resp.Diagnostics.AddError("Unable to split unified monitoring session", err.Error())
				return
			}
		}
	}

	if err := ums.refreshUpdatedUnifiedMonSessState(ctx, &state, rawID, plan.Alias.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to refresh unified monitoring session", err.Error())
		return
	}
	state.AutoSplit = plan.AutoSplit
	state.Inline = plan.Inline
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (ums *UnifiedMonSess) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UnifiedMonSessModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rawID, err := commonutils.UUIDFromTypedID(data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Unified Monitoring Session ID", err.Error())
		return
	}

	_, err = ums.fmClient.DoRequest(
		ctx,
		"DELETE",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete unified monitoring session", err.Error())
	}
}

func (ums *UnifiedMonSess) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	alias := strings.TrimSpace(req.ID)
	if alias == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Import ID must be the unified monitoring session alias (non-empty).")
		return
	}

	fmUMS, err := ums.getUnifiedMSByAlias(ctx, alias)
	if err != nil {
		resp.Diagnostics.AddError("Unable to import unified monitoring session", err.Error())
		return
	}

	var data UnifiedMonSessModel
	if err := ums.refreshUnifiedMonSessState(ctx, &data, fmUMS.Id); err != nil {
		resp.Diagnostics.AddError("Unable to read unified monitoring session during import", err.Error())
		return
	}
	data.AutoSplit = types.BoolValue(true)
	if data.Inline.ValueBool() {
		data.AutoSplit = types.BoolValue(false)
	}
	if fmUMS.Inline != nil {
		data.Inline = types.BoolValue(*fmUMS.Inline)
	} else {
		data.Inline = types.BoolValue(true)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (ums *UnifiedMonSess) getUnifiedMSByAlias(ctx context.Context, alias string) (*FMUnifiedMonSess, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return nil, fmt.Errorf("unified monitoring session alias cannot be empty")
	}

	respBytes, err := ums.fmClient.DoRequest(ctx, "GET", "api/v1.3/cloud/unitedMonitoringSessions", nil, nil, nil, "")
	if err != nil {
		return nil, err
	}

	var fmResp fmUnifiedMonSessListResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to convert unified monitoring sessions list to struct: %s error is: %w", string(respBytes), err)
	}

	for i := range fmResp.UnitedMonitoringSessions {
		if fmResp.UnitedMonitoringSessions[i].Alias == alias {
			return &fmResp.UnitedMonitoringSessions[i], nil
		}
	}

	return nil, fmclient.NewFMError(fmclient.ObjectNotFound, fmt.Sprintf("unified monitoring session not found for alias %q", alias), nil)
}

func (ums *UnifiedMonSess) getUnifiedMSByID(ctx context.Context, rawID string) (*FMUnifiedMonSess, error) {
	respBytes, err := ums.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var fmResp fmUnifiedMonSessGetResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to convert unified monitoring session response to struct: %s error is: %w", string(respBytes), err)
	}
	// FM returns 200 with an empty body for a deleted session.
	if strings.TrimSpace(fmResp.UnitedMonitoringSession.Id) == "" {
		return nil, fmclient.NewFMError(fmclient.ObjectNotFound, fmt.Sprintf("unified monitoring session %q not found", rawID), nil)
	}
	return &fmResp.UnitedMonitoringSession, nil
}

func (ums *UnifiedMonSess) getUnifiedSubPolicies(ctx context.Context, rawID string) ([]FMMonSess, error) {
	respBytes, err := ums.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/monitoringSessions", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var fmResp fmUnifiedSubMonitoringSessionsResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, fmt.Errorf("unable to convert unified sub monitoring sessions response to struct: %s error is: %w", string(respBytes), err)
	}
	return fmResp.MonitoringSessions, nil
}

func ensureUnifiedMonitoringSessionNotDeployed(ctx context.Context, fmClient *fmclient.FmClient, rawID string) error {
	if fmClient == nil {
		return nil
	}
	respBytes, err := fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return err
	}
	var fmResp fmUnifiedMonSessGetResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return fmt.Errorf("unable to decode unified monitoring session response for %q: %w", rawID, err)
	}
	status := strings.TrimSpace(fmResp.UnitedMonitoringSession.DeploymentStatus)
	if status == "" || strings.EqualFold(status, "notDeployed") {
		return nil
	}
	_, err = fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/undeploy", rawID),
		nil,
		nil,
		bytes.NewBuffer([]byte("{}")),
		"application/json",
	)
	if err != nil {
		return fmt.Errorf("unified monitoring session %q is deployed and undeploy failed before split: %w", rawID, err)
	}
	for attempt := 0; attempt < 20; attempt++ {
		refreshBytes, refreshErr := fmClient.DoRequest(
			ctx,
			"GET",
			fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
			nil,
			nil,
			nil,
			"",
		)
		if refreshErr == nil {
			var refreshed fmUnifiedMonSessGetResponse
			if err := json.Unmarshal(refreshBytes, &refreshed); err == nil {
				refreshStatus := strings.TrimSpace(refreshed.UnitedMonitoringSession.DeploymentStatus)
				if refreshStatus == "" || strings.EqualFold(refreshStatus, "notDeployed") {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return fmt.Errorf("unified monitoring session %q remains deployed after undeploy; split requires a non-deployed state", rawID)
}

func (ums *UnifiedMonSess) splitUnifiedMonitoringSession(ctx context.Context, rawID string) error {
	if err := ensureUnifiedMonitoringSessionNotDeployed(ctx, ums.fmClient, rawID); err != nil {
		return err
	}
	_, err := ums.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/split", rawID),
		nil,
		nil,
		bytes.NewBuffer([]byte("{}")),
		"application/json",
	)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && (fmErr.ErrorCode() == fmclient.RequestConflict || fmErr.ErrorCode() == fmclient.GeneralErrors) {
			return nil
		}
		return err
	}
	return nil
}

func (ums *UnifiedMonSess) shouldSplit(fmUMS FMUnifiedMonSess) bool {
	if len(fmUMS.MonitoringSessionIds) > 0 {
		return false
	}
	if strings.EqualFold(fmUMS.SplitStatus, "split") || strings.EqualFold(fmUMS.SplitStatus, "completed") {
		return false
	}
	return true
}

func (ums *UnifiedMonSess) refreshUnifiedMonSessState(ctx context.Context, data *UnifiedMonSessModel, rawID string) error {
	fmUMS, err := ums.getUnifiedMSByID(ctx, rawID)
	if err != nil {
		return err
	}

	platformType := commonutils.Type(fmUMS.Platform)
	if platformType == "" {
		platformType = commonutils.TypeAWS
	}

	typedID, err := commonutils.MakeTypedID(commonutils.ModuleUnifiedMonitoringSess, platformType, fmUMS.Id)
	if err != nil {
		return err
	}
	data.Id = types.StringValue(typedID)
	data.Alias = types.StringValue(fmUMS.Alias)
	if fmUMS.Description != "" {
		data.Description = types.StringValue(fmUMS.Description)
	} else if fmUMS.Description == "" && !data.Description.IsNull() && !data.Description.IsUnknown() {
		// API did not return description; preserve existing state/plan value
	} else {
		data.Description = types.StringNull()
	}
	if fmUMS.Inline != nil {
		data.Inline = types.BoolValue(*fmUMS.Inline)
	}
	data.Platform = types.StringValue(fmUMS.Platform)
	data.DeploymentStatus = types.StringValue(fmUMS.DeploymentStatus)
	data.SplitStatus = types.StringValue(fmUMS.SplitStatus)
	data.InlineSourceId = types.StringNull()

	if fmUMS.MonitoringDomainId != "" {
		typedMDID, err := commonutils.MakeTypedID(commonutils.ModuleMonitoringDomain, platformType, fmUMS.MonitoringDomainId)
		if err == nil {
			data.MonitoringDomainId = types.StringValue(typedMDID)
		}
	}
	if len(fmUMS.ConnectionIds) > 0 {
		typedConnID, err := commonutils.MakeTypedID(commonutils.ModuleConnection, platformType, fmUMS.ConnectionIds[0])
		if err == nil {
			data.ConnectionId = types.StringValue(typedConnID)
		}
	}

	subs, err := ums.getUnifiedSubPolicies(ctx, rawID)
	if err == nil {
		vals := make([]attr.Value, 0, len(subs))
		for _, sub := range subs {
			subPlatform := commonutils.Type(sub.Platform)
			if subPlatform == "" {
				subPlatform = platformType
			}
			typedSubID, subErr := commonutils.MakeTypedID(commonutils.ModuleMonitoringSess, subPlatform, sub.Id)
			if subErr == nil {
				vals = append(vals, types.StringValue(typedSubID))
			}
		}
		list, diagErr := types.ListValue(types.StringType, vals)
		if diagErr == nil {
			data.SubMonitoringSessions = list
		}
	}

	topology, err := ums.getUnifiedMSTopology(ctx, rawID)
	if err != nil {
		return err
	}
	inlineSourceID, err := findInlineSourceEntityID(topology, "FmAuto-inline-source")
	if err == nil && strings.TrimSpace(inlineSourceID) != "" {
		typedInlineSourceID, typedErr := commonutils.MakeTypedID(commonutils.ModuleRawEndpoint, commonutils.TypeRawEndpoint, inlineSourceID)
		if typedErr == nil {
			data.InlineSourceId = types.StringValue(typedInlineSourceID)
		}
	}

	return nil
}

func (ums *UnifiedMonSess) refreshUpdatedUnifiedMonSessState(ctx context.Context, data *UnifiedMonSessModel, rawID, expectedAlias string) error {
	for attempt := 0; attempt < 5; attempt++ {
		if err := ums.refreshUnifiedMonSessState(ctx, data, rawID); err != nil {
			return err
		}
		if data.Alias.ValueString() == expectedAlias {
			return nil
		}
		if attempt < 4 {
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("FM accepted the update for unified monitoring session %q but still returned alias %q instead of %q after 5 reads; verify the alias in FM and retry", rawID, data.Alias.ValueString(), expectedAlias)
}

func (ums *UnifiedMonSess) getUnifiedMSTopology(ctx context.Context, rawID string) (map[string]any, error) {
	respBytes, err := ums.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(respBytes, &root); err != nil {
		return nil, err
	}

	if nested, ok := root["unitedMonitoringSession"].(map[string]any); ok {
		return nested, nil
	}
	return root, nil
}

func validateUnifiedMonSessAutoSplitConfig(data *UnifiedMonSessModel) error {
	if data == nil {
		return nil
	}
	if data.Inline.IsUnknown() || data.Inline.IsNull() || data.AutoSplit.IsUnknown() || data.AutoSplit.IsNull() {
		return nil
	}
	if data.Inline.ValueBool() && data.AutoSplit.ValueBool() {
		return fmt.Errorf("auto_split must be false when inline is true and split is orchestrated by gigamon_inline_vseries_deployment")
	}
	return nil
}

func shouldProviderAutoSplitUnifiedMonSess(data UnifiedMonSessModel) bool {
	if data.AutoSplit.IsNull() || data.AutoSplit.IsUnknown() || !data.AutoSplit.ValueBool() {
		return false
	}
	if data.Inline.IsNull() || data.Inline.IsUnknown() {
		return true
	}
	return !data.Inline.ValueBool()
}
