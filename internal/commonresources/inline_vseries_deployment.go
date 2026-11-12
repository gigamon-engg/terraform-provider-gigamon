package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

var _ resource.Resource = &InlineVSeriesDeployment{}
var _ resource.ResourceWithImportState = &InlineVSeriesDeployment{}
var _ resource.ResourceWithModifyPlan = &InlineVSeriesDeployment{}

func NewInlineVSeriesDeployment() resource.Resource {
	return &InlineVSeriesDeployment{}
}

type InlineVSeriesDeployment struct {
	fmClient *fmclient.FmClient
}

type InlineVSeriesDeploymentModel struct {
	MonitoringSessionId types.String `tfsdk:"monitoring_session_id"`
	ExistingRawRefAlias types.String `tfsdk:"existing_raw_ref_alias"`
	DeploymentTrigger   types.String `tfsdk:"deployment_trigger"`
	Id                  types.String `tfsdk:"id"`

	TunnelLinks []InlineVSeriesTunnelLinkModel `tfsdk:"tunnel_link"`

	VmEndpointIfaceMappings []InlineVSeriesDeploymentVmMappingModel `tfsdk:"vm_endpoint_iface_mapping"`

	DeploymentStatus types.String `tfsdk:"deployment_status"`
	ResolvedTopology types.String `tfsdk:"resolved_topology"`
	CloudPlatform    types.String `tfsdk:"cloud_platform"`
}

type InlineVSeriesTunnelLinkModel struct {
	Source      *InlineVSeriesTunnelLinkSourceModel      `tfsdk:"source"`
	Destination *InlineVSeriesTunnelLinkDestinationModel `tfsdk:"destination"`
}

type InlineVSeriesTunnelLinkSourceModel struct {
	EntityId    types.String `tfsdk:"entity_id"`
	EntityAlias types.String `tfsdk:"entity_alias"`
	EntityType  types.String `tfsdk:"entity_type"`
	NodeGroup   types.String `tfsdk:"node_group"`
	EgressIface types.String `tfsdk:"egress_iface"`
}

type InlineVSeriesTunnelLinkDestinationModel struct {
	EntityId     types.String `tfsdk:"entity_id"`
	EntityAlias  types.String `tfsdk:"entity_alias"`
	EntityType   types.String `tfsdk:"entity_type"`
	NodeGroup    types.String `tfsdk:"node_group"`
	IngressIface types.String `tfsdk:"ingress_iface"`
	EgressIface  types.String `tfsdk:"egress_iface"`
}

type InlineVSeriesDeploymentMappingModel struct {
	Iface      types.String `tfsdk:"iface"`
	EndpointId types.String `tfsdk:"endpoint_id"`
	RemoteIp   types.String `tfsdk:"remote_ip"`
}

type InlineVSeriesDeploymentVmMappingModel struct {
	MonitoringSessionId               types.String                          `tfsdk:"monitoring_session_id"`
	NodeGroupIds                      types.List                            `tfsdk:"node_group_ids"`
	VseriesNodeIds                    types.List                            `tfsdk:"vseries_node_ids"`
	MonitoringSessionEndpointMappings []InlineVSeriesDeploymentMappingModel `tfsdk:"monitoring_session_endpoint_iface_mapping"`
}

type splitAssignmentResolved struct {
	SubMonitoringSessionID string
	NodeGroupID            string
	VseriesNodeIDs         []string
	IngressEndpointID      string
	EgressEndpointID       string
	IngressIface           string
	EgressIface            string
}

func (r *InlineVSeriesDeployment) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_inline_vseries_deployment"
}

func (r *InlineVSeriesDeployment) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Orchestration-only inline V-Series deployment resource for Unified Monitoring Sessions. **WARNING**: Any change to `tunnel_link`, `vm_endpoint_iface_mapping`, or `deployment_trigger` will undeploy and redeploy the active monitoring session, causing temporary interruption to live inline traffic.",
		Attributes: map[string]schema.Attribute{
			"monitoring_session_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"existing_raw_ref_alias": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"deployment_trigger": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Terraform-only trigger. Set to timestamp() to run deployment on every apply. **WARNING**: Changing this value will undeploy and redeploy the monitoring session, causing temporary interruption to live inline traffic.",
			},
			"deployment_status": schema.StringAttribute{
				Computed: true,
			},
			"resolved_topology": schema.StringAttribute{
				Computed: true,
			},
			"cloud_platform": schema.StringAttribute{
				Computed: true,
			},
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
		Blocks: map[string]schema.Block{
			"tunnel_link": schema.ListNestedBlock{
				MarkdownDescription: "One logical connection between a source node group and a destination node group. **WARNING**: Changes to tunnel_link blocks will undeploy and redeploy the monitoring session, causing temporary interruption to live inline traffic.",
				NestedObject: schema.NestedBlockObject{
					Blocks: map[string]schema.Block{
						"source": schema.SingleNestedBlock{
							Attributes: map[string]schema.Attribute{
								"entity_id":    schema.StringAttribute{Optional: true},
								"entity_alias": schema.StringAttribute{Optional: true},
								"entity_type": schema.StringAttribute{
									Optional: true,
									Computed: true,
									Validators: []validator.String{
										stringvalidator.OneOf("raw", "tunnel", "application", "trafficMap", "inclusionMap", "exclusionMap", "map"),
									},
								},
								"node_group":   schema.StringAttribute{Required: true},
								"egress_iface": schema.StringAttribute{Required: true},
							},
						},
						"destination": schema.SingleNestedBlock{
							Attributes: map[string]schema.Attribute{
								"entity_id":    schema.StringAttribute{Optional: true},
								"entity_alias": schema.StringAttribute{Optional: true},
								"entity_type": schema.StringAttribute{
									Optional: true,
									Computed: true,
									Validators: []validator.String{
										stringvalidator.OneOf("raw", "tunnel", "application", "trafficMap", "inclusionMap", "exclusionMap", "map"),
									},
								},
								"node_group":    schema.StringAttribute{Required: true},
								"ingress_iface": schema.StringAttribute{Optional: true},
								"egress_iface":  schema.StringAttribute{Required: true},
							},
						},
					},
				},
			},
			"vm_endpoint_iface_mapping": schema.ListNestedBlock{
				MarkdownDescription: "Explicit monitoring session endpoint interface mapping. Changes to this block will undeploy and redeploy the monitoring session, causing temporary interruption to live inline traffic.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"monitoring_session_id": schema.StringAttribute{
							Required: true,
						},
						"node_group_ids": schema.ListAttribute{
							Required:    true,
							ElementType: types.StringType,
						},
						"vseries_node_ids": schema.ListAttribute{
							Optional:    true,
							ElementType: types.StringType,
						},
					},
					Blocks: map[string]schema.Block{
						"monitoring_session_endpoint_iface_mapping": schema.ListNestedBlock{
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"iface": schema.StringAttribute{
										Required: true,
									},
									"endpoint_id": schema.StringAttribute{
										Required: true,
									},
									"remote_ip": schema.StringAttribute{
										Optional: true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (r *InlineVSeriesDeployment) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *fmclient.FmClient, got: %T", req.ProviderData))
		return
	}
	r.fmClient = fmClient
}

func (r *InlineVSeriesDeployment) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || !req.State.Raw.IsNull() || r.fmClient == nil {
		return
	}
	var parentID types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("monitoring_session_id"), &parentID)...)
	if resp.Diagnostics.HasError() || parentID.IsUnknown() || parentID.IsNull() {
		return
	}
	if err := r.validateNewDeployment(ctx, parentID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to create inline V-Series deployment", err.Error())
	}
}

func (r *InlineVSeriesDeployment) validateNewDeployment(ctx context.Context, parentID string) error {
	rawID, err := inlineDeploymentUMSRawID(parentID)
	if err != nil {
		return err
	}
	ums, _, err := r.getUnifiedMonitoringSession(ctx, rawID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(ums.Id) == "" {
		return fmt.Errorf("FM returned an empty unified monitoring session response for %q; unable to check for an existing deployment", parentID)
	}
	if status := strings.TrimSpace(ums.DeploymentStatus); status != "" && !strings.EqualFold(status, "notDeployed") {
		return fmt.Errorf("unified monitoring session %q already has deployment status %q; do not define a second gigamon_inline_vseries_deployment for the same session. Keep all tunnel links and interface mappings in the existing resource, or import the existing deployment into a single resource address. The existing deployment has not been modified", parentID, status)
	}
	return nil
}

func (r *InlineVSeriesDeployment) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data InlineVSeriesDeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	normalizeInlineDeploymentInputDefaults(&data)
	normalizeInlineComputedStrings(&data)
	if err := validateInlineVSeriesDeploymentConfig(&data); err != nil {
		resp.Diagnostics.AddError("Invalid inline V-Series deployment configuration", err.Error())
		return
	}
	if r.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is unavailable")
		return
	}
	if err := r.validateNewDeployment(ctx, data.MonitoringSessionId.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to create inline V-Series deployment", err.Error())
		return
	}
	if err := r.runDeployment(ctx, &data); err != nil {
		r.addDeploymentErrorDiagnostic(ctx, &data, "Unable to orchestrate inline V-Series deployment", err, &resp.Diagnostics)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InlineVSeriesDeployment) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data InlineVSeriesDeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rawID, err := inlineDeploymentUMSRawID(data.MonitoringSessionId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Monitoring Session ID", err.Error())
		return
	}
	ums, rawTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read inline V-Series deployment", err.Error())
		return
	}
	if err := r.refreshStateFromUnifiedSession(&data, ums, rawTopology); err != nil {
		resp.Diagnostics.AddError("Unable to refresh inline V-Series deployment state", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InlineVSeriesDeployment) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data InlineVSeriesDeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	normalizeInlineDeploymentInputDefaults(&data)
	normalizeInlineComputedStrings(&data)
	if err := validateInlineVSeriesDeploymentConfig(&data); err != nil {
		resp.Diagnostics.AddError("Invalid inline V-Series deployment configuration", err.Error())
		return
	}
	if r.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is unavailable")
		return
	}
	if err := r.runDeployment(ctx, &data); err != nil {
		r.addDeploymentErrorDiagnostic(ctx, &data, "Unable to update inline V-Series deployment", err, &resp.Diagnostics)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InlineVSeriesDeployment) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data InlineVSeriesDeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.fmClient == nil {
		resp.Diagnostics.AddError("Provider not configured", "FM client is unavailable")
		return
	}
	rawID, err := inlineDeploymentUMSRawID(data.MonitoringSessionId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Monitoring Session ID", err.Error())
		return
	}
	_, err = r.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/undeploy", rawID),
		nil,
		nil,
		bytes.NewBufferString("{}"),
		"application/json",
	)
	if err != nil {
		resp.Diagnostics.AddError("Failed to undeploy inline V-Series deployment", err.Error())
		return
	}
}

func (r *InlineVSeriesDeployment) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	typedID := strings.TrimSpace(req.ID)
	if typedID == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Import ID must be a typed monitoring session ID for a unified monitoring session parent.")
		return
	}
	rawID, err := inlineDeploymentUMSRawID(typedID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	ums, rawTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to import inline V-Series deployment", err.Error())
		return
	}
	var data InlineVSeriesDeploymentModel
	data.MonitoringSessionId = types.StringValue(typedID)
	if err := r.refreshStateFromUnifiedSession(&data, ums, rawTopology); err != nil {
		resp.Diagnostics.AddError("Unable to refresh inline V-Series deployment during import", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InlineVSeriesDeployment) runDeployment(ctx context.Context, data *InlineVSeriesDeploymentModel) error {
	rawID, err := inlineDeploymentUMSRawID(data.MonitoringSessionId.ValueString())
	if err != nil {
		return err
	}

	if data.Id.IsNull() || data.Id.ValueString() == "" {
		// Detect platform from UMS before creating ID (supports Azure, OpenStack, not just AWS)
		platform := commonutils.TypeAWS
		if ums, _, err := r.getUnifiedMonitoringSession(ctx, rawID); err == nil && strings.TrimSpace(ums.Platform) != "" {
			if validPlatform := commonutils.Type(ums.Platform); validPlatform != "" {
				platform = validPlatform
			}
		}
		typedID, typedErr := commonutils.MakeTypedID(commonutils.ModuleInlineVSeriesDeployment, platform, rawID)
		if typedErr == nil {
			data.Id = types.StringValue(typedID)
		}
	}

	// No tunnel_link, explicit mappings, or trigger means topology-only.
	if !hasDeployIntent(data) {
		// If this resource already exists and tunnel_link blocks were removed,
		// prune previously auto-generated tunnel/link entities from the UMS.
		if !data.Id.IsNull() && strings.TrimSpace(data.Id.ValueString()) != "" {
			ums, rawTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
			if err != nil {
				return err
			}
			if err := r.undeployAndCleanupGeneratedEntities(ctx, rawID, rawTopology, valueString(data.ExistingRawRefAlias)); err != nil {
				return err
			}
			ums, rawTopology, err = r.getUnifiedMonitoringSession(ctx, rawID)
			if err != nil {
				return err
			}
			return r.refreshStateFromUnifiedSession(data, ums, rawTopology)
		}

		ums, rawTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
		if err != nil {
			return err
		}
		return r.refreshStateFromUnifiedSession(data, ums, rawTopology)
	}

	// Capture current topology so raw endpoint hints can be resolved.
	preUMS, preRawTopology, preReadErr := r.getUnifiedMonitoringSession(ctx, rawID)
	rawEndpointHint := ""
	sourceEgressAlias := ""
	if preReadErr == nil {
		var root map[string]any
		if err := json.Unmarshal([]byte(preRawTopology), &root); err == nil {
			root = unwrapUMSTopology(root)
			rawEndpointHint = findEntityIDByAlias(root, valueString(data.ExistingRawRefAlias), "raw")
			if rawEndpointHint == "" {
				rawEndpointHint = findEntityIDByAlias(root, "FmAuto-inline-source", "raw")
			}
			sourceEgressAlias = findConnectedOutgoingTunnelAlias(root, rawEndpointHint, valueString(data.ExistingRawRefAlias))
		}
	}

	if preReadErr == nil && len(data.TunnelLinks) > 0 {
		if err := r.validateTunnelLinkNodeGroups(ctx, preUMS.MonitoringDomainId, data.TunnelLinks); err != nil {
			return err
		}
	}

	splitPayload := ""
	if len(data.TunnelLinks) > 0 && allTunnelLinksWantAutoGeneratedPairs(data.TunnelLinks) {
		if preReadErr == nil && isAlreadySplitOrDeployed(preUMS, preRawTopology) {
			if err := r.undeployAndCleanupGeneratedEntities(ctx, rawID, preRawTopology, valueString(data.ExistingRawRefAlias)); err != nil {
				return err
			}
			preUMS, preRawTopology, preReadErr = r.getUnifiedMonitoringSession(ctx, rawID)
			if preReadErr != nil {
				return preReadErr
			}
			rawEndpointHint = ""
			sourceEgressAlias = ""
			var root map[string]any
			if err := json.Unmarshal([]byte(preRawTopology), &root); err == nil {
				root = unwrapUMSTopology(root)
				rawEndpointHint = findEntityIDByAlias(root, valueString(data.ExistingRawRefAlias), "raw")
				if rawEndpointHint == "" {
					rawEndpointHint = findEntityIDByAlias(root, "FmAuto-inline-source", "raw")
				}
				sourceEgressAlias = findConnectedOutgoingTunnelAlias(root, rawEndpointHint, valueString(data.ExistingRawRefAlias))
			}
		}

		if err := r.applyAutoGeneratedTunnelPairs(ctx, rawID, data, preRawTopology); err != nil {
			if isUMSEntityMoveError(err) {
				if root, decodeErr := decodeJSONMap(preRawTopology); decodeErr == nil {
					if cleanupErr := r.cleanupStaleAutoGeneratedEntities(ctx, rawID, unwrapUMSTopology(root), data.TunnelLinks, valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
						return cleanupErr
					}
				}
				if _, refreshedTopology, refreshErr := r.getUnifiedMonitoringSession(ctx, rawID); refreshErr == nil {
					if retryErr := r.applyAutoGeneratedTunnelPairs(ctx, rawID, data, refreshedTopology); retryErr != nil {
						return retryErr
					}
				} else {
					return refreshErr
				}
			} else {
				// On error after generating tunnels/links, attempt rollback
				if _, rawTopology, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
					if cleanupErr := r.undeployAndCleanupGeneratedEntities(ctx, rawID, rawTopology, valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
						return fmt.Errorf("deployment failed: %w (additionally, rollback cleanup failed: %v)", err, cleanupErr)
					}
				}
				return err
			}
		}

		if _, refreshedTopology, refreshErr := r.getUnifiedMonitoringSession(ctx, rawID); refreshErr == nil {
			if refreshedRoot, decodeErr := decodeJSONMap(refreshedTopology); decodeErr == nil {
				if err := r.cleanupStaleAutoGeneratedEntities(ctx, rawID, unwrapUMSTopology(refreshedRoot), data.TunnelLinks, valueString(data.ExistingRawRefAlias)); err != nil {
					return err
				}
			}
		}

		if hasAutoGeneratedTunnelPairMappingIntent(data) {
			if splitPayload == "" {
				splitPayload, err = r.splitAndFetchMonitoringSessionsPayload(ctx, rawID, data.TunnelLinks, valueString(data.ExistingRawRefAlias))
				if err != nil {
					return err
				}
			}

			derivedMappings, err := r.deriveMappingsFromTunnelLinks(
				ctx,
				rawID,
				splitPayload,
				data.TunnelLinks,
				valueString(data.ExistingRawRefAlias),
				rawEndpointHint,
				sourceEgressAlias,
			)
			if err != nil {
				return err
			}
			if len(derivedMappings) == 0 {
				return fmt.Errorf("no monitoring-session interface mappings were derived from auto-generated tunnel_link blocks")
			}
			if err := r.postDerivedVmEndpointIfaceMappings(ctx, rawID, derivedMappings); err != nil {
				// On error after creating derived mappings, attempt rollback
				if _, rawTopology, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
					if cleanupErr := r.undeployAndCleanupGeneratedEntities(ctx, rawID, rawTopology, valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
						return fmt.Errorf("mapping deployment failed: %w (additionally, rollback cleanup failed: %v)", err, cleanupErr)
					}
				}
				return err
			}
		}

		if err := r.postJSON(ctx, rawID, "deploy", "{}"); err != nil {
			// On deploy error, attempt rollback
			if _, rawTopology, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
				if cleanupErr := r.undeployAndCleanupGeneratedEntities(ctx, rawID, rawTopology, valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
					return fmt.Errorf("deploy failed: %w (additionally, rollback cleanup failed: %v)", err, cleanupErr)
				}
			}
			return err
		}

		finalUMS, finalTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
		if err != nil {
			return err
		}
		return r.refreshStateFromUnifiedSession(data, finalUMS, finalTopology)
	}

	needsRuntimeSubsessions := len(data.TunnelLinks) > 0 || len(data.VmEndpointIfaceMappings) > 0
	if needsRuntimeSubsessions {
		splitPayload, err = r.splitAndFetchMonitoringSessionsPayload(ctx, rawID, data.TunnelLinks, valueString(data.ExistingRawRefAlias))
		if err != nil {
			return err
		}
	}

	if len(data.TunnelLinks) > 0 {
		derivedMappings, err := r.deriveMappingsFromTunnelLinks(
			ctx,
			rawID,
			splitPayload,
			data.TunnelLinks,
			valueString(data.ExistingRawRefAlias),
			rawEndpointHint,
			sourceEgressAlias,
		)
		if err != nil {
			return err
		}
		if len(derivedMappings) == 0 {
			return fmt.Errorf("no monitoring-session interface mappings were derived from tunnel_link blocks")
		}
		if err := r.postDerivedVmEndpointIfaceMappings(ctx, rawID, derivedMappings); err != nil {
			// On error after creating derived mappings, attempt rollback
			if _, rawTopology, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
				if cleanupErr := r.undeployAndCleanupGeneratedEntities(ctx, rawID, rawTopology, valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
					return fmt.Errorf("mapping deployment failed: %w (additionally, rollback cleanup failed: %v)", err, cleanupErr)
				}
			}
			return err
		}
	}

	if len(data.VmEndpointIfaceMappings) > 0 {
		payload, err := buildLegacyVmEndpointIfaceMappingsPayload(rawID, data.VmEndpointIfaceMappings)
		if err != nil {
			return err
		}
		if err := r.postJSON(ctx, rawID, "vmEndpointIfaceMappings", payload); err != nil {
			return err
		}
	}

	if err := r.postJSON(ctx, rawID, "deploy", "{}"); err != nil {
		return err
	}

	finalUMS, finalTopology, err := r.getUnifiedMonitoringSession(ctx, rawID)
	if err != nil {
		return err
	}
	return r.refreshStateFromUnifiedSession(data, finalUMS, finalTopology)
}

func hasDeployIntent(data *InlineVSeriesDeploymentModel) bool {
	if data == nil {
		return false
	}
	return len(data.TunnelLinks) > 0 ||
		len(data.VmEndpointIfaceMappings) > 0 ||
		strings.TrimSpace(valueString(data.DeploymentTrigger)) != ""
}

func allTunnelLinksWantAutoGeneratedPairs(tunnelLinks []InlineVSeriesTunnelLinkModel) bool {
	if len(tunnelLinks) == 0 {
		return false
	}
	for _, tl := range tunnelLinks {
		if tl.Source == nil || tl.Destination == nil {
			return false
		}
		if !strings.EqualFold(valueString(tl.Destination.EntityType), "application") {
			return false
		}
	}
	return true
}

func hasAutoGeneratedTunnelPairMappingIntent(data *InlineVSeriesDeploymentModel) bool {
	if data == nil || len(data.TunnelLinks) == 0 {
		return false
	}
	return allTunnelLinksWantAutoGeneratedPairs(data.TunnelLinks)
}

func (r *InlineVSeriesDeployment) applyAutoGeneratedTunnelPairs(ctx context.Context, rawID string, data *InlineVSeriesDeploymentModel, rawTopology string) error {
	topology, err := decodeJSONMap(rawTopology)
	if err != nil {
		return fmt.Errorf("unable to decode unified monitoring session topology: %w", err)
	}
	topology = unwrapUMSTopology(topology)

	for idx, tl := range data.TunnelLinks {
		if tl.Source == nil || tl.Destination == nil {
			return fmt.Errorf("tunnel_link[%d]: source and destination are required", idx)
		}

		sourceName := deploymentEntityDisplayName(tl.Source, valueString(data.ExistingRawRefAlias), "source")
		destinationName := deploymentEntityDisplayName(tl.Destination, "", "destination")
		baseOutAlias := generatedTunnelAlias("tun-out", sourceName, destinationName)
		baseInAlias := generatedTunnelAlias("tun-in", sourceName, destinationName)
		
		// Resolve alias collisions (e.g., "a_b" and "a-b" both become "a-b")
		outAlias := resolveAliasCollision(topology, baseOutAlias)
		inAlias := resolveAliasCollision(topology, baseInAlias)
		
		pairVNI := generatedTunnelVNI(sourceName, destinationName)
		
		// Check for VNI collisions (rare but possible with hash)
		if checkVNICollision(topology, pairVNI) {
			return fmt.Errorf("tunnel_link[%d]: VNI collision detected (VNI %d already exists), please modify source/destination names", idx, pairVNI)
		}

		outTunnelID, err := r.ensureGeneratedTunnelOut(ctx, rawID, topology, outAlias, pairVNI)
		if err != nil {
			return fmt.Errorf("tunnel_link[%d] out tunnel: %w", idx, err)
		}
		inTunnelID, err := r.ensureGeneratedTunnelIn(ctx, rawID, topology, inAlias, pairVNI)
		if err != nil {
			return fmt.Errorf("tunnel_link[%d] in tunnel: %w", idx, err)
		}

		sourceID, err := resolveDeploymentEndpointID(topology, tl.Source, valueString(data.ExistingRawRefAlias))
		if err != nil {
			return fmt.Errorf("tunnel_link[%d] source endpoint: %w", idx, err)
		}
		destinationID, err := resolveDeploymentEndpointID(topology, tl.Destination, "")
		if err != nil {
			return fmt.Errorf("tunnel_link[%d] destination endpoint: %w", idx, err)
		}

		if err := r.ensureGeneratedLink(ctx, rawID, topology, sourceID, outTunnelID, resolveAliasCollision(topology, generatedLinkAlias("src", sourceName, outAlias)), "raw", "tunnel"); err != nil {
			return fmt.Errorf("tunnel_link[%d] source link: %w", idx, err)
		}
		if err := r.ensureGeneratedLink(ctx, rawID, topology, outTunnelID, inTunnelID, resolveAliasCollision(topology, generatedLinkAlias("pair", outAlias, inAlias)), "tunnel", "tunnel"); err != nil {
			return fmt.Errorf("tunnel_link[%d] tunnel pair link: %w", idx, err)
		}
		if err := r.ensureGeneratedLink(ctx, rawID, topology, inTunnelID, destinationID, resolveAliasCollision(topology, generatedLinkAlias("dst", inAlias, destinationName)), "tunnel", "application"); err != nil {
			return fmt.Errorf("tunnel_link[%d] destination link: %w", idx, err)
		}
	}

	return nil
}

func (r *InlineVSeriesDeployment) undeployAndCleanupGeneratedEntities(ctx context.Context, rawID string, rawTopology string, rawRefAlias string) error {
	if err := ensureUnifiedMonitoringSessionNotDeployed(ctx, r.fmClient, rawID); err != nil {
		return err
	}
	if strings.TrimSpace(rawTopology) == "" {
		_, topology, err := r.getUnifiedMonitoringSession(ctx, rawID)
		if err != nil {
			return err
		}
		rawTopology = topology
	}
	root, err := decodeJSONMap(rawTopology)
	if err != nil {
		return err
	}
	return r.cleanupStaleAutoGeneratedEntities(ctx, rawID, unwrapUMSTopology(root), nil, rawRefAlias)
}

func (r *InlineVSeriesDeployment) ensureGeneratedTunnelOut(ctx context.Context, rawID string, topology map[string]any, alias string, vni int32) (string, error) {
	if existingID, err := resolveTunnelIDByAliasAndDirection(topology, alias, "out"); err == nil && strings.TrimSpace(existingID) != "" {
		model := &TunnelOutModel{
			MonitoringSessionId: types.StringValue(rawID),
			Alias:               types.StringValue(alias),
			RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
			Mtu:                 types.Int32Value(1500),
			Ttl:                 types.Int32Value(64),
			Dscp:                types.Int32Value(0),
			Prec:                types.Int32Value(0),
			FlowLabel:           types.Int32Value(0),
			Vxlan: &VxlanConfig{
				Vni:             types.Int32Value(vni),
				DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
			},
		}
		fmTunnel := createFMTunnelFromOut(model)
		fmTunnel.Id = existingID
		_, err := tunnelUpdateEntities(ctx, rawID, "update", fmTunnel, r.fmClient)
		if err != nil {
			return "", err
		}
		return existingID, nil
	}

	if existingID, err := findExistingEntityID(topology, entityLookupHint{EntityType: "tunnel", Alias: alias}); err == nil && strings.TrimSpace(existingID) != "" {
		model := &TunnelOutModel{
			MonitoringSessionId: types.StringValue(rawID),
			Alias:               types.StringValue(alias),
			RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
			Mtu:                 types.Int32Value(1500),
			Ttl:                 types.Int32Value(64),
			Dscp:                types.Int32Value(0),
			Prec:                types.Int32Value(0),
			FlowLabel:           types.Int32Value(0),
			Vxlan: &VxlanConfig{
				Vni:             types.Int32Value(vni),
				DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
			},
		}
		fmTunnel := createFMTunnelFromOut(model)
		fmTunnel.Id = existingID
		_, err := tunnelUpdateEntities(ctx, rawID, "update", fmTunnel, r.fmClient)
		if err != nil {
			return "", err
		}
		return existingID, nil
	}

	model := &TunnelOutModel{
		MonitoringSessionId: types.StringValue(rawID),
		Alias:               types.StringValue(alias),
		RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
		Mtu:                 types.Int32Value(1500),
		Ttl:                 types.Int32Value(64),
		Dscp:                types.Int32Value(0),
		Prec:                types.Int32Value(0),
		FlowLabel:           types.Int32Value(0),
		Vxlan: &VxlanConfig{
			Vni:             types.Int32Value(vni),
			DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
		},
	}
	fmTunnel := createFMTunnelFromOut(model)
	id, err := tunnelUpdateEntities(ctx, rawID, "create", fmTunnel, r.fmClient)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (r *InlineVSeriesDeployment) ensureGeneratedTunnelIn(ctx context.Context, rawID string, topology map[string]any, alias string, vni int32) (string, error) {
	if existingID, err := resolveTunnelIDByAliasAndDirection(topology, alias, "in"); err == nil && strings.TrimSpace(existingID) != "" {
		model := &TunnelInModel{
			MonitoringSessionId: types.StringValue(rawID),
			Alias:               types.StringValue(alias),
			RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
			Vxlan: &VxlanConfig{
				Vni:             types.Int32Value(vni),
				DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
			},
		}
		fmTunnel := createFMTunnelFromIn(model)
		fmTunnel.Id = existingID
		_, err := tunnelUpdateEntities(ctx, rawID, "update", fmTunnel, r.fmClient)
		if err != nil {
			return "", err
		}
		return existingID, nil
	}

	if existingID, err := findExistingEntityID(topology, entityLookupHint{EntityType: "tunnel", Alias: alias}); err == nil && strings.TrimSpace(existingID) != "" {
		model := &TunnelInModel{
			MonitoringSessionId: types.StringValue(rawID),
			Alias:               types.StringValue(alias),
			RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
			Vxlan: &VxlanConfig{
				Vni:             types.Int32Value(vni),
				DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
			},
		}
		fmTunnel := createFMTunnelFromIn(model)
		fmTunnel.Id = existingID
		_, err := tunnelUpdateEntities(ctx, rawID, "update", fmTunnel, r.fmClient)
		if err != nil {
			return "", err
		}
		return existingID, nil
	}

	model := &TunnelInModel{
		MonitoringSessionId: types.StringValue(rawID),
		Alias:               types.StringValue(alias),
		RemoteIP:            types.StringValue(defaultGeneratedTunnelRemoteIP),
		Vxlan: &VxlanConfig{
			Vni:             types.Int32Value(vni),
			DestinationPort: types.Int32Value(defaultGeneratedTunnelPort),
		},
	}
	fmTunnel := createFMTunnelFromIn(model)
	id, err := tunnelUpdateEntities(ctx, rawID, "create", fmTunnel, r.fmClient)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (r *InlineVSeriesDeployment) ensureGeneratedLink(ctx context.Context, rawID string, topology map[string]any, sourceID, destID, alias string, sourceType string, destType string) error {
	if linkExistsWithAlias(topology, alias) {
		return nil
	}

	link := map[string]any{
		"alias": alias,
		"source": map[string]any{
			"id":   sourceID,
			"type": defaultString(sourceType, inferUMSEntityType(topology, sourceID)),
		},
		"dest": map[string]any{
			"id":   destID,
			"type": defaultString(destType, inferUMSEntityType(topology, destID)),
		},
	}
	reqBody := map[string]any{"requests": []map[string]any{{"entityType": "link", "operation": "create", "link": link}}}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		_, err = r.fmClient.DoRequest(ctx, "POST", fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/updateEntities?deploymentMode=MANUAL", rawID), nil, nil, bytes.NewBuffer(payload), "application/json")
		if err == nil {
			return nil
		}
		lastErr = err
		if !isAppEnvCoreReservationError(err) {
			break
		}
		if attempt < 5 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond * time.Duration(attempt)):
			}
		}
	}
	return fmt.Errorf("generated link creation failed: %w", lastErr)
}

func isAppEnvCoreReservationError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "appenv core reservation failed") ||
		strings.Contains(errStr, "app env core reservation failed") ||
		(strings.Contains(errStr, "core reservation failed") && strings.Contains(errStr, "appenv"))
}

func resolveDeploymentEndpointID(topology map[string]any, endpoint any, rawRefAlias string) (string, error) {
	linkEndpoint, ok := endpoint.(*InlineVSeriesTunnelLinkSourceModel)
	if !ok {
		destEndpoint, ok := endpoint.(*InlineVSeriesTunnelLinkDestinationModel)
		if !ok {
			return "", fmt.Errorf("unsupported endpoint type")
		}
		alias := strings.TrimSpace(valueString(destEndpoint.EntityAlias))
		if alias != "" {
			if id := findEntityIDByAlias(topology, alias, valueString(destEndpoint.EntityType)); id != "" {
				return id, nil
			}
		}
		id := strings.TrimSpace(valueString(destEndpoint.EntityId))
		if id != "" {
			return normalizeTypedID(id), nil
		}
		return "", fmt.Errorf("destination entity id or alias is required")
	}

	if isInlineEntityType(valueString(linkEndpoint.EntityType)) {
		if id, err := findInlineSourceEntityID(topology, rawRefAlias); err == nil && strings.TrimSpace(id) != "" {
			return id, nil
		}
	}
	alias := strings.TrimSpace(valueString(linkEndpoint.EntityAlias))
	if alias != "" {
		if id := findEntityIDByAlias(topology, alias, valueString(linkEndpoint.EntityType)); id != "" {
			return id, nil
		}
	}
	id := strings.TrimSpace(valueString(linkEndpoint.EntityId))
	if id != "" {
		return normalizeTypedID(id), nil
	}
	if isInlineEntityType(valueString(linkEndpoint.EntityType)) {
		return findInlineSourceEntityID(topology, rawRefAlias)
	}
	return "", fmt.Errorf("source entity id or alias is required")
}

func deploymentEntityDisplayName(endpoint any, fallback string, kind string) string {
	switch typed := endpoint.(type) {
	case *InlineVSeriesTunnelLinkSourceModel:
		if alias := strings.TrimSpace(valueString(typed.EntityAlias)); alias != "" {
			return alias
		}
		if id := strings.TrimSpace(valueString(typed.EntityId)); id != "" {
			return id
		}
		if isInlineEntityType(valueString(typed.EntityType)) && fallback != "" {
			return fallback
		}
		if et := strings.TrimSpace(valueString(typed.EntityType)); et != "" {
			return et
		}
	case *InlineVSeriesTunnelLinkDestinationModel:
		if alias := strings.TrimSpace(valueString(typed.EntityAlias)); alias != "" {
			return alias
		}
		if id := strings.TrimSpace(valueString(typed.EntityId)); id != "" {
			return id
		}
		if et := strings.TrimSpace(valueString(typed.EntityType)); et != "" {
			return et
		}
	}
	if fallback != "" {
		return fallback
	}
	return kind
}

func generatedTunnelAlias(prefix, sourceName, destinationName string) string {
	return sanitizeAliasComponent(fmt.Sprintf("%s-%s-to-%s", prefix, sourceName, destinationName))
}

func generatedLinkAlias(prefix, sourceName, destinationName string) string {
	return sanitizeAliasComponent(fmt.Sprintf("%s-%s-to-%s", prefix, sourceName, destinationName))
}

func isGeneratedTunnelAlias(alias string) bool {
	a := strings.ToLower(strings.TrimSpace(alias))
	// Match only if the exact pattern with "to-" separator is found (more conservative than just prefix)
	return strings.Contains(a, "tun-out-") && strings.Contains(a, "-to-") || 
	       strings.Contains(a, "tun-in-") && strings.Contains(a, "-to-")
}

func isGeneratedLinkAlias(alias string) bool {
	a := strings.ToLower(strings.TrimSpace(alias))
	// Match only if the exact pattern with "to-" separator is found (more conservative than just prefix)
	return (strings.HasPrefix(a, "src-") || strings.HasPrefix(a, "pair-") || strings.HasPrefix(a, "dst-")) &&
	       strings.Contains(a, "-to-")
}

func desiredAutoGeneratedAliases(tunnelLinks []InlineVSeriesTunnelLinkModel, rawRefAlias string) (map[string]struct{}, map[string]struct{}) {
	desiredTunnels := map[string]struct{}{}
	desiredLinks := map[string]struct{}{}

	for _, tl := range tunnelLinks {
		if tl.Source == nil || tl.Destination == nil {
			continue
		}
		sourceName := deploymentEntityDisplayName(tl.Source, rawRefAlias, "source")
		destinationName := deploymentEntityDisplayName(tl.Destination, "", "destination")
		outAlias := generatedTunnelAlias("tun-out", sourceName, destinationName)
		inAlias := generatedTunnelAlias("tun-in", sourceName, destinationName)
		desiredTunnels[outAlias] = struct{}{}
		desiredTunnels[inAlias] = struct{}{}
		desiredLinks[generatedLinkAlias("src", sourceName, outAlias)] = struct{}{}
		desiredLinks[generatedLinkAlias("pair", outAlias, inAlias)] = struct{}{}
		desiredLinks[generatedLinkAlias("dst", inAlias, destinationName)] = struct{}{}
	}

	return desiredTunnels, desiredLinks
}

func collectTopologyEntityIDs(topology map[string]any) map[string]struct{} {
	ids := map[string]struct{}{}
	// Include links in the list of known entities
	for _, key := range []string{"rawEndPoints", "rawEndpoints", "tunnels", "links", "applications", "trafficMaps", "inclusionMaps", "exclusionMaps"} {
		items, _ := topology[key].([]any)
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if id := candidateField(m, "id"); id != "" {
				ids[id] = struct{}{}
			}
		}
	}
	return ids
}

func (r *InlineVSeriesDeployment) cleanupStaleAutoGeneratedEntities(ctx context.Context, rawID string, topology map[string]any, tunnelLinks []InlineVSeriesTunnelLinkModel, rawRefAlias string) error {
	desiredTunnels, desiredLinks := desiredAutoGeneratedAliases(tunnelLinks, rawRefAlias)
	knownEntityIDs := collectTopologyEntityIDs(topology)

	staleTunnelByID := map[string]map[string]any{}
	tunnels, _ := topology["tunnels"].([]any)
	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		alias := candidateField(tunnel, "alias")
		id := candidateField(tunnel, "id")
		if id == "" || !isGeneratedTunnelAlias(alias) {
			continue
		}
		// Only mark as stale if it's NOT in the desired set (not in current tunnel_link config)
		if _, keep := desiredTunnels[alias]; !keep {
			staleTunnelByID[id] = map[string]any{
				"id":   id,
				"type": defaultString(candidateField(tunnel, "type"), "vxlan"),
			}
		}
	}

	links, _ := topology["links"].([]any)
	for _, item := range links {
		link, ok := item.(map[string]any)
		if !ok {
			continue
		}
		linkID := candidateField(link, "id")
		if linkID == "" {
			continue
		}
		alias := candidateField(link, "alias")
		source, _ := link["source"].(map[string]any)
		destination, _ := link["dest"].(map[string]any)
		sourceID := candidateField(source, "id")
		destinationID := candidateField(destination, "id")

		_, sourceKnown := knownEntityIDs[sourceID]
		_, destinationKnown := knownEntityIDs[destinationID]
		_, sourceStaleTunnel := staleTunnelByID[sourceID]
		_, destinationStaleTunnel := staleTunnelByID[destinationID]

		deleteLink := false
		// Only consider deleting if it looks like a provider-generated link (has the pattern)
		if isGeneratedLinkAlias(alias) {
			// Only delete if it's NOT in the desired set AND has unknown or stale endpoints
			if _, keep := desiredLinks[alias]; !keep {
				if !sourceKnown || !destinationKnown || sourceStaleTunnel || destinationStaleTunnel {
					deleteLink = true
				}
			}
		}
		// Never delete links with unknown endpoints unless they're also provider-generated and stale

		if deleteLink {
			if err := r.deleteUMSEntityByID(ctx, rawID, "link", linkID); err != nil {
				return fmt.Errorf("unable to delete stale generated link %s: %w", linkID, err)
			}
		}
	}

	for staleID, staleTunnel := range staleTunnelByID {
		if err := r.deleteUMSEntity(ctx, rawID, "tunnel", staleTunnel); err != nil {
			return fmt.Errorf("unable to delete stale generated tunnel %s: %w", staleID, err)
		}
	}

	return nil
}

func (r *InlineVSeriesDeployment) deleteUMSEntityByID(ctx context.Context, rawID, entityType, id string) error {
	if strings.TrimSpace(rawID) == "" || strings.TrimSpace(entityType) == "" || strings.TrimSpace(id) == "" {
		return nil
	}
	return r.deleteUMSEntity(ctx, rawID, entityType, map[string]any{"id": id})
}

func (r *InlineVSeriesDeployment) deleteUMSEntity(ctx context.Context, rawID, entityType string, entity map[string]any) error {
	if strings.TrimSpace(rawID) == "" || strings.TrimSpace(entityType) == "" || entity == nil {
		return nil
	}
	if strings.TrimSpace(candidateField(entity, "id")) == "" {
		return nil
	}
	body := map[string]any{
		"requests": []map[string]any{
			{
				"entityType": entityType,
				"operation":  "delete",
				entityType:   entity,
			},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = r.fmClient.DoRequest(ctx, "POST", fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/updateEntities?deploymentMode=MANUAL", rawID), nil, nil, bytes.NewBuffer(payload), "application/json")
	return err
}

func generatedTunnelVNI(sourceName, destinationName string) int32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(sourceName + "|" + destinationName)))
	return int32(1000 + (h.Sum32() % 16000000))
}

// checkVNICollision detects if a VNI already exists in the topology
func checkVNICollision(topology map[string]any, vni int32) bool {
	tunnels, ok := topology["tunnels"].([]any)
	if !ok {
		return false
	}
	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if tunnelVNI, ok := tunnel["vni"].(float64); ok && int32(tunnelVNI) == vni {
			return true
		}
	}
	return false
}

// resolveAliasCollision generates a unique alias by adding a suffix counter if needed
func resolveAliasCollision(topology map[string]any, baseAlias string) string {
	if !aliasExistsInTopology(topology, baseAlias) {
		return baseAlias
	}
	// Add numeric suffix to resolve collision (up to 100 attempts)
	for i := 1; i <= 100; i++ {
		candidate := fmt.Sprintf("%s-%d", baseAlias, i)
		if !aliasExistsInTopology(topology, candidate) {
			return candidate
		}
	}
	// Fallback: should not reach here in normal usage
	return baseAlias
}

// aliasExistsInTopology checks if an alias already exists in tunnels or links
func aliasExistsInTopology(topology map[string]any, alias string) bool {
	// Check tunnels
	tunnels, ok := topology["tunnels"].([]any)
	if ok {
		for _, item := range tunnels {
			tunnel, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if tunnelAlias := candidateField(tunnel, "alias"); strings.EqualFold(tunnelAlias, alias) {
				return true
			}
		}
	}
	
	// Check links
	links, ok := topology["links"].([]any)
	if ok {
		for _, item := range links {
			link, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if linkAlias := candidateField(link, "alias"); strings.EqualFold(linkAlias, alias) {
				return true
			}
		}
	}
	return false
}

func sanitizeAliasComponent(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastHyphen := false
	for _, r := range value {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			lastHyphen = false
		case r == '-' || r == '_' || r == ' ' || r == ':':
			if !lastHyphen {
				builder.WriteByte('-')
				lastHyphen = true
			}
		}
	}
	result := strings.Trim(builder.String(), "-")
	if result == "" {
		return "generated"
	}
	return result
}

func linkExistsWithAlias(topology map[string]any, alias string) bool {
	links, ok := topology["links"].([]any)
	if !ok {
		return false
	}
	for _, item := range links {
		link, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(link, "alias"), alias) {
			return true
		}
	}
	return false
}

func isUMSEntityMoveError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "entities in ums monitoring session cannot be moved between monitoring sessions")
}

func resolveTunnelIDByAliasAndDirection(topology map[string]any, alias, direction string) (string, error) {
	tunnels, ok := topology["tunnels"].([]any)
	if !ok {
		return "", fmt.Errorf("topology has no tunnels")
	}

	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "alias"), alias) && strings.EqualFold(candidateField(tunnel, "trafficDirection"), direction) {
			if id := candidateField(tunnel, "id"); id != "" {
				return id, nil
			}
		}
	}

	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "alias"), alias) {
			if id := candidateField(tunnel, "id"); id != "" {
				return id, nil
			}
		}
	}

	return "", fmt.Errorf("unable to resolve tunnel id for alias %q direction %q", alias, direction)
}

const (
	defaultGeneratedTunnelRemoteIP = "1.1.1.1"
	defaultGeneratedTunnelPort     = 4789
)

func inlineDeploymentUMSRawID(typedParentID string) (string, error) {
	mod, err := commonutils.ModuleFromTypedID(typedParentID)
	if err != nil {
		return "", err
	}
	if mod != commonutils.ModuleUnifiedMonitoringSess {
		return "", fmt.Errorf("monitoring_session_id must reference a unified monitoring session typed ID")
	}
	return commonutils.UUIDFromTypedID(typedParentID)
}

func isAlreadySplitOrDeployed(ums *FMUnifiedMonSess, rawTopology string) bool {
	if ums != nil && strings.TrimSpace(ums.DeploymentStatus) != "" && !strings.EqualFold(strings.TrimSpace(ums.DeploymentStatus), "notDeployed") {
		return true
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(rawTopology), &root); err != nil {
		return false
	}
	sessionRoot := root
	if nested, ok := root["unitedMonitoringSession"].(map[string]any); ok && nested != nil {
		sessionRoot = nested
	}
	if msIDs, ok := sessionRoot["monitoringSessionIds"].([]any); ok && len(msIDs) > 0 {
		return true
	}
	return false
}

func validateInlineVSeriesDeploymentConfig(data *InlineVSeriesDeploymentModel) error {
	if data == nil {
		return fmt.Errorf("deployment configuration is nil")
	}
	seenConnections := make(map[string]struct{}, len(data.TunnelLinks))
	for i, tl := range data.TunnelLinks {
		if err := validateTunnelLink(tl); err != nil {
			return fmt.Errorf("tunnel_link[%d]: %w", i, err)
		}
		key := tunnelLinkConnectionKey(tl)
		if _, exists := seenConnections[key]; exists {
			return fmt.Errorf("tunnel_link[%d]: duplicate logical connection detected", i)
		}
		seenConnections[key] = struct{}{}
	}
	return nil
}

func validateTunnelLink(tl InlineVSeriesTunnelLinkModel) error {
	if tl.Source == nil {
		return fmt.Errorf("source block is required")
	}
	if tl.Destination == nil {
		return fmt.Errorf("destination block is required")
	}

	src := tl.Source
	dst := tl.Destination
	if strings.TrimSpace(valueString(src.EntityType)) == "" {
		return fmt.Errorf("source.entity_type is required")
	}
	if strings.TrimSpace(valueString(src.NodeGroup)) == "" {
		return fmt.Errorf("source.node_group is required")
	}
	if strings.TrimSpace(valueString(src.EgressIface)) == "" {
		return fmt.Errorf("source.egress_iface is required")
	}
	if !isInlineEntityType(valueString(src.EntityType)) &&
		strings.TrimSpace(valueString(src.EntityId)) == "" &&
		strings.TrimSpace(valueString(src.EntityAlias)) == "" {
		return fmt.Errorf("one of source.entity_id or source.entity_alias is required for non-inline sources")
	}

	if strings.TrimSpace(valueString(dst.EntityType)) == "" {
		return fmt.Errorf("destination.entity_type is required")
	}
	if strings.TrimSpace(valueString(dst.NodeGroup)) == "" {
		return fmt.Errorf("destination.node_group is required")
	}
	if strings.TrimSpace(valueString(dst.EgressIface)) == "" {
		return fmt.Errorf("destination.egress_iface is required")
	}
	if strings.TrimSpace(valueString(dst.EntityId)) == "" &&
		strings.TrimSpace(valueString(dst.EntityAlias)) == "" {
		return fmt.Errorf("one of destination.entity_id or destination.entity_alias is required")
	}
	if !isInlineEntityType(valueString(dst.EntityType)) &&
		strings.TrimSpace(valueString(dst.IngressIface)) == "" {
		return fmt.Errorf("destination.ingress_iface is required for non-inline destinations")
	}
	return nil
}

func tunnelLinkConnectionKey(tl InlineVSeriesTunnelLinkModel) string {
	if tl.Source == nil || tl.Destination == nil {
		return ""
	}
	return strings.ToLower(strings.Join([]string{
		strings.TrimSpace(valueString(tl.Source.NodeGroup)),
		strings.TrimSpace(valueString(tl.Destination.NodeGroup)),
		strings.TrimSpace(valueString(tl.Source.EntityType)),
		strings.TrimSpace(valueString(tl.Destination.EntityType)),
		strings.TrimSpace(valueString(tl.Source.EntityAlias)),
		strings.TrimSpace(valueString(tl.Source.EntityId)),
		strings.TrimSpace(valueString(tl.Destination.EntityAlias)),
		strings.TrimSpace(valueString(tl.Destination.EntityId)),
	}, "|"))
}

func isInlineEntityType(entityType string) bool {
	switch strings.ToLower(strings.TrimSpace(entityType)) {
	case "raw", "inline", "inline-source":
		return true
	default:
		return false
	}
}

func (r *InlineVSeriesDeployment) getUnifiedMonitoringSession(ctx context.Context, rawID string) (*FMUnifiedMonSess, string, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawID),
		nil,
		nil,
		nil,
		"",
	)
	if err != nil {
		return nil, "", err
	}
	var fmResp fmUnifiedMonSessGetResponse
	if err := json.Unmarshal(respBytes, &fmResp); err != nil {
		return nil, "", fmt.Errorf("unable to convert unified monitoring session response to struct: %s error is: %w", string(respBytes), err)
	}
	if strings.TrimSpace(fmResp.UnitedMonitoringSession.Id) == "" {
		return nil, "", fmclient.NewFMError(fmclient.ObjectNotFound, fmt.Sprintf("parent unified monitoring session %q for inline V-Series deployment not found", rawID), nil)
	}
	return &fmResp.UnitedMonitoringSession, string(respBytes), nil
}

func (r *InlineVSeriesDeployment) refreshStateFromUnifiedSession(data *InlineVSeriesDeploymentModel, ums *FMUnifiedMonSess, rawTopology string) error {
	platform := commonutils.Type(ums.Platform)
	if platform == "" {
		platform = commonutils.TypeAWS
	}
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleInlineVSeriesDeployment, platform, ums.Id)
	if err == nil {
		data.Id = types.StringValue(typedID)
	}
	if strings.TrimSpace(ums.Platform) != "" {
		data.CloudPlatform = types.StringValue(ums.Platform)
	} else {
		data.CloudPlatform = types.StringNull()
	}
	if strings.TrimSpace(ums.DeploymentStatus) != "" {
		data.DeploymentStatus = types.StringValue(ums.DeploymentStatus)
	} else {
		data.DeploymentStatus = types.StringNull()
	}
	if strings.TrimSpace(rawTopology) != "" {
		data.ResolvedTopology = types.StringValue(rawTopology)
	} else {
		data.ResolvedTopology = types.StringNull()
	}
	normalizeInlineComputedStrings(data)
	return nil
}

func reconstructTunnelLinksFromTopology(rawTopology string) ([]InlineVSeriesTunnelLinkModel, error) {
	if strings.TrimSpace(rawTopology) == "" {
		return []InlineVSeriesTunnelLinkModel{}, nil
	}
	root, err := decodeJSONMap(rawTopology)
	if err != nil {
		return nil, fmt.Errorf("unable to parse resolved topology for drift detection: %w", err)
	}
	topology := unwrapUMSTopology(root)
	if topology == nil {
		return []InlineVSeriesTunnelLinkModel{}, nil
	}

	tunnelLinks := make([]InlineVSeriesTunnelLinkModel, 0)
	tunnels := getTopologyEntitiesList(topology, "tunnels")
	links := getTopologyEntitiesList(topology, "links")

	for _, tunnel := range tunnels {
		alias := getStringField(tunnel, "alias")
		if isGeneratedTunnelAlias(alias) {
			tunnelLinks = append(tunnelLinks, InlineVSeriesTunnelLinkModel{
				Source: &InlineVSeriesTunnelLinkSourceModel{
					EntityType:  types.StringValue("raw"),
					NodeGroup:   types.StringValue(getTunnelSourceNodeGroup(tunnel)),
					EgressIface: types.StringValue(getTunnelSourceInterface(tunnel)),
					EntityAlias: types.StringValue("FmAuto-inline-source"),
				},
				Destination: &InlineVSeriesTunnelLinkDestinationModel{
					EntityType:   types.StringValue("tunnel"),
					NodeGroup:    types.StringValue(getTunnelDestNodeGroup(tunnel)),
					IngressIface: types.StringValue(getTunnelDestInterface(tunnel)),
					EntityAlias:  types.StringValue(alias),
				},
			})
		}
	}

	for _, link := range links {
		alias := getStringField(link, "alias")
		if isGeneratedLinkAlias(alias) {
			tunnelLinks = append(tunnelLinks, InlineVSeriesTunnelLinkModel{
				Source: &InlineVSeriesTunnelLinkSourceModel{
					EntityType:  types.StringValue(getLinkSourceType(link)),
					NodeGroup:   types.StringValue(getLinkSourceNodeGroup(link)),
					EgressIface: types.StringValue(getLinkSourceInterface(link)),
					EntityAlias: types.StringValue(getLinkSourceAlias(link)),
				},
				Destination: &InlineVSeriesTunnelLinkDestinationModel{
					EntityType:   types.StringValue(getLinkDestType(link)),
					NodeGroup:    types.StringValue(getLinkDestNodeGroup(link)),
					IngressIface: types.StringValue(getLinkDestInterface(link)),
					EntityAlias:  types.StringValue(alias),
				},
			})
		}
	}

	return tunnelLinks, nil
}

func getTopologyEntitiesList(topology map[string]interface{}, key string) []map[string]interface{} {
	if entities, ok := topology[key].([]interface{}); ok {
		result := make([]map[string]interface{}, 0, len(entities))
		for _, entity := range entities {
			if m, ok := entity.(map[string]interface{}); ok {
				result = append(result, m)
			}
		}
		return result
	}
	return []map[string]interface{}{}
}

func getStringField(obj map[string]interface{}, field string) string {
	if val, ok := obj[field].(string); ok {
		return val
	}
	return ""
}

func getTunnelSourceNodeGroup(tunnel map[string]interface{}) string {
	if sourceNode, ok := tunnel["sourceNode"].(map[string]interface{}); ok {
		if nodeGroup, ok := sourceNode["nodeGroup"].(string); ok {
			return nodeGroup
		}
	}
	return ""
}

func getTunnelSourceInterface(tunnel map[string]interface{}) string {
	if sourceNode, ok := tunnel["sourceNode"].(map[string]interface{}); ok {
		if iface, ok := sourceNode["interface"].(string); ok {
			return iface
		}
	}
	return ""
}

func getTunnelDestNodeGroup(tunnel map[string]interface{}) string {
	if destNode, ok := tunnel["destNode"].(map[string]interface{}); ok {
		if nodeGroup, ok := destNode["nodeGroup"].(string); ok {
			return nodeGroup
		}
	}
	return ""
}

func getTunnelDestInterface(tunnel map[string]interface{}) string {
	if destNode, ok := tunnel["destNode"].(map[string]interface{}); ok {
		if iface, ok := destNode["interface"].(string); ok {
			return iface
		}
	}
	return ""
}

func getLinkSourceType(link map[string]interface{}) string {
	if source, ok := link["source"].(map[string]interface{}); ok {
		if refType, ok := source["refType"].(string); ok {
			return refType
		}
	}
	return ""
}

func getLinkSourceNodeGroup(link map[string]interface{}) string {
	if source, ok := link["source"].(map[string]interface{}); ok {
		if nodeGroup, ok := source["nodeGroup"].(string); ok {
			return nodeGroup
		}
	}
	return ""
}

func getLinkSourceInterface(link map[string]interface{}) string {
	if source, ok := link["source"].(map[string]interface{}); ok {
		if iface, ok := source["interface"].(string); ok {
			return iface
		}
	}
	return ""
}

func getLinkSourceAlias(link map[string]interface{}) string {
	if source, ok := link["source"].(map[string]interface{}); ok {
		if alias, ok := source["alias"].(string); ok {
			return alias
		}
	}
	return ""
}

func getLinkDestType(link map[string]interface{}) string {
	if dest, ok := link["dest"].(map[string]interface{}); ok {
		if refType, ok := dest["refType"].(string); ok {
			return refType
		}
	}
	return ""
}

func getLinkDestNodeGroup(link map[string]interface{}) string {
	if dest, ok := link["dest"].(map[string]interface{}); ok {
		if nodeGroup, ok := dest["nodeGroup"].(string); ok {
			return nodeGroup
		}
	}
	return ""
}

func getLinkDestInterface(link map[string]interface{}) string {
	if dest, ok := link["dest"].(map[string]interface{}); ok {
		if iface, ok := dest["interface"].(string); ok {
			return iface
		}
	}
	return ""
}

func normalizeInlineComputedStrings(data *InlineVSeriesDeploymentModel) {
	if data == nil {
		return
	}
	if data.CloudPlatform.IsUnknown() {
		data.CloudPlatform = types.StringNull()
	}
	if data.DeploymentStatus.IsUnknown() {
		data.DeploymentStatus = types.StringNull()
	}
	if data.ResolvedTopology.IsUnknown() {
		data.ResolvedTopology = types.StringNull()
	}
}

func normalizeInlineDeploymentInputDefaults(data *InlineVSeriesDeploymentModel) {
	if data == nil {
		return
	}

	if strings.TrimSpace(valueString(data.ExistingRawRefAlias)) == "" {
		data.ExistingRawRefAlias = types.StringValue("FmAuto-inline-source")
	}

	for index := range data.TunnelLinks {
		tunnelLink := &data.TunnelLinks[index]
		if tunnelLink.Source != nil {
			if inferred := inferTunnelLinkSourceEntityType(tunnelLink.Source); inferred != "" && strings.TrimSpace(valueString(tunnelLink.Source.EntityType)) == "" {
				tunnelLink.Source.EntityType = types.StringValue(inferred)
			}
		}
		if tunnelLink.Destination != nil {
			if inferred := inferTunnelLinkDestinationEntityType(tunnelLink.Destination); inferred != "" && strings.TrimSpace(valueString(tunnelLink.Destination.EntityType)) == "" {
				tunnelLink.Destination.EntityType = types.StringValue(inferred)
			}
		}
	}
}

func inferTunnelLinkSourceEntityType(src *InlineVSeriesTunnelLinkSourceModel) string {
	if src == nil {
		return ""
	}
	if entityType := strings.TrimSpace(valueString(src.EntityType)); entityType != "" {
		return entityType
	}
	if strings.TrimSpace(valueString(src.EntityId)) == "" && strings.TrimSpace(valueString(src.EntityAlias)) == "" {
		return "raw"
	}
	return inferEntityTypeFromTypedID(valueString(src.EntityId))
}

func inferTunnelLinkDestinationEntityType(dst *InlineVSeriesTunnelLinkDestinationModel) string {
	if dst == nil {
		return ""
	}
	if entityType := strings.TrimSpace(valueString(dst.EntityType)); entityType != "" {
		return entityType
	}
	return inferEntityTypeFromTypedID(valueString(dst.EntityId))
}

func inferEntityTypeFromTypedID(id string) string {
	id = strings.TrimSpace(id)
	if !strings.Contains(id, commonutils.TypedIDDelim) {
		return ""
	}

	module, err := commonutils.ModuleFromTypedID(id)
	if err != nil {
		return ""
	}

	switch module {
	case commonutils.ModuleApp:
		return "application"
	case commonutils.ModuleRawEndpoint:
		return "raw"
	case commonutils.ModuleTunnelIn, commonutils.ModuleTunnelOut:
		return "tunnel"
	case commonutils.ModuleMap:
		mapType, err := commonutils.TypeFromTypedID(id)
		if err != nil {
			return "map"
		}
		switch mapType {
		case commonutils.TypeTrafficMap:
			return "trafficMap"
		case commonutils.TypeInclusionMap:
			return "inclusionMap"
		case commonutils.TypeExclusionMap:
			return "exclusionMap"
		default:
			return "map"
		}
	default:
		return ""
	}
}

func (r *InlineVSeriesDeployment) postJSON(ctx context.Context, rawID, action, payload string) error {
	_, err := r.postJSONBytes(ctx, rawID, action, payload)
	return err
}

func (r *InlineVSeriesDeployment) postJSONBytes(ctx context.Context, rawID, action, payload string) ([]byte, error) {
	if strings.TrimSpace(payload) == "" {
		payload = "{}"
	}
	return r.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/%s", rawID, action),
		nil,
		nil,
		bytes.NewBufferString(payload),
		"application/json",
	)
}

func (r *InlineVSeriesDeployment) splitAndFetchMonitoringSessionsPayload(ctx context.Context, rawID string, tunnelLinks []InlineVSeriesTunnelLinkModel, rawRefAlias string) (string, error) {
	if err := ensureUnifiedMonitoringSessionNotDeployed(ctx, r.fmClient, rawID); err != nil {
		return "", err
	}
	respBytes, splitErr := r.postJSONBytes(ctx, rawID, "split", "{}")
	if splitErr != nil && isUMSEntityMoveError(splitErr) {
		if _, rawTopology, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
			if root, decodeErr := decodeJSONMap(rawTopology); decodeErr == nil {
				if cleanupErr := r.cleanupStaleAutoGeneratedEntities(ctx, rawID, unwrapUMSTopology(root), tunnelLinks, rawRefAlias); cleanupErr != nil {
					return "", cleanupErr
				}
				respBytes, splitErr = r.postJSONBytes(ctx, rawID, "split", "{}")
			}
		}
	}
	if splitErr != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(splitErr, &fmErr) && fmErr.ErrorCode() == http.StatusNotAcceptable {
			return "", newUnsupportedApplicationError(tunnelLinks, splitErr)
		}
		// Do not silently ignore RequestConflict or GeneralErrors - these indicate real problems
		// that should be reported rather than continuing with stale sub-sessions
		return "", splitErr
	}

	if subPayload, err := r.getUnifiedMonitoringSessionSubPolicies(ctx, rawID); err == nil && strings.TrimSpace(subPayload) != "" {
		return subPayload, nil
	}

	if len(respBytes) > 0 {
		return string(respBytes), nil
	}

	return "", fmt.Errorf("split response did not include monitoring sessions")
}

func (r *InlineVSeriesDeployment) getUnifiedMonitoringSessionSubPolicies(ctx context.Context, rawID string) (string, error) {
	candidates := []string{
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/monitoringSessions", rawID),
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/subPolicies", rawID),
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/getUnitedMonitoringSessionSubPolicies", rawID),
	}
	var lastErr error
	for _, path := range candidates {
		respBytes, err := r.fmClient.DoRequest(ctx, "GET", path, nil, nil, nil, "")
		if err == nil {
			return string(respBytes), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("subPolicies endpoint not available")
	}
	return "", lastErr
}

func (r *InlineVSeriesDeployment) deriveMappingsFromTunnelLinks(
	ctx context.Context,
	rawID string,
	splitPayload string,
	tunnelLinks []InlineVSeriesTunnelLinkModel,
	rawRefAlias string,
	rawEndpointHint string,
	sourceEgressAlias string,
) ([]splitAssignmentResolved, error) {
	if strings.TrimSpace(splitPayload) == "" {
		return nil, fmt.Errorf("split payload is empty")
	}

	root, err := decodeJSONMap(splitPayload)
	if err != nil {
		return nil, fmt.Errorf("unable to decode split payload: %w", err)
	}
	rawSessions := extractMonitoringSessions(root)
	if len(rawSessions) == 0 {
		if subPayload, subErr := r.getUnifiedMonitoringSessionSubPolicies(ctx, rawID); subErr == nil && strings.TrimSpace(subPayload) != "" {
			if subRoot, decodeErr := decodeJSONMap(subPayload); decodeErr == nil {
				rawSessions = extractMonitoringSessions(subRoot)
			}
		}
	}
	if len(rawSessions) == 0 {
		sessionIDs := extractMonitoringSessionIDs(root)
		if len(sessionIDs) == 0 {
			if ums, _, umsErr := r.getUnifiedMonitoringSession(ctx, rawID); umsErr == nil {
				sessionIDs = append(sessionIDs, ums.MonitoringSessionIds...)
			}
		}
		if len(sessionIDs) > 0 {
			hydratedSessions, hydrateErr := r.getMonitoringSessionsByID(ctx, sessionIDs)
			if hydrateErr == nil {
				rawSessions = hydratedSessions
			}
		}
	}
	if len(rawSessions) == 0 {
		resolvedSessions, resolveErr := r.resolveSplitMonitoringSessions(ctx, rawID, root)
		if resolveErr == nil {
			rawSessions = resolvedSessions
		}
	}
	if len(rawSessions) == 0 {
		if _, topologyPayload, readErr := r.getUnifiedMonitoringSession(ctx, rawID); readErr == nil {
			if topoRoot, decodeErr := decodeJSONMap(topologyPayload); decodeErr == nil {
				if session, ok := topoRoot["unitedMonitoringSession"].(map[string]any); ok && session != nil {
					rawSessions = []any{session}
				} else if session, ok := topoRoot["unifiedMonitoringSession"].(map[string]any); ok && session != nil {
					rawSessions = []any{session}
				} else {
					rawSessions = []any{topoRoot}
				}
			}
		}
	}
	if len(rawSessions) == 0 {
		return nil, fmt.Errorf("split payload does not contain monitoringSessions")
	}

	monitoringDomainID, err := extractMonitoringDomainIDFromSplit(rawSessions)
	if err != nil {
		return nil, err
	}
	nodeGroupsByAlias, err := r.fetchNodeGroupsByAlias(ctx, monitoringDomainID)
	if err != nil {
		return nil, err
	}
	
	// Detect platform from split payload for correct endpoint
	platform := commonutils.TypeAWS
	if ums, _, err := r.getUnifiedMonitoringSession(ctx, rawID); err == nil && strings.TrimSpace(ums.Platform) != "" {
		if validPlatform := commonutils.Type(ums.Platform); validPlatform != "" {
			platform = validPlatform
		}
	}
	
	vseriesNodesByNodeGroup, err := r.fetchVseriesNodesByNodeGroup(ctx, monitoringDomainID, string(platform))
	if err != nil {
		return nil, err
	}

	results := make([]splitAssignmentResolved, 0, len(tunnelLinks)*2)
	for _, tl := range tunnelLinks {
		if tl.Source == nil || tl.Destination == nil {
			return nil, fmt.Errorf("tunnel_link requires source and destination blocks")
		}
		src := tl.Source
		dst := tl.Destination

		destSession, err := findDestinationSession(rawSessions, dst)
		if err != nil {
			return nil, err
		}
		destSessionID := candidateField(destSession, "id")
		if destSessionID == "" {
			return nil, fmt.Errorf("destination split monitoring session has no id")
		}
		destGroupID, ok := nodeGroupsByAlias[strings.TrimSpace(valueString(dst.NodeGroup))]
		if !ok || destGroupID == "" {
			return nil, fmt.Errorf("unable to resolve destination node group %q", valueString(dst.NodeGroup))
		}
		destEgressID, err := resolveDestinationEgressID(destSession, dst)
		if err != nil {
			return nil, err
		}

		// Destination-side mapping: inbound endpoint -> destination ingress iface,
		// and destination egress endpoint -> destination egress iface.
		destIngressID := ""
		if strings.TrimSpace(valueString(dst.IngressIface)) != "" {
			destIngressID, err = resolveFirstTunnelIDByDirection(destSession, "in")
			if err != nil {
				return nil, fmt.Errorf("destination %q: %w", valueString(dst.EntityAlias), err)
			}
		}
		results = appendOrMergeMapping(results, splitAssignmentResolved{
			SubMonitoringSessionID: destSessionID,
			NodeGroupID:            destGroupID,
			VseriesNodeIDs:         vseriesNodesByNodeGroup[destGroupID],
			IngressEndpointID:      destIngressID,
			EgressEndpointID:       destEgressID,
			IngressIface:           valueString(dst.IngressIface),
			EgressIface:            valueString(dst.EgressIface),
		})

		// Source-side mapping. For a raw/inline source, locate the split session
		// containing the FM-created raw endpoint and use its outbound tunnel.
		sourceSession, err := findSourceSession(rawSessions, src, rawRefAlias, rawEndpointHint, sourceEgressAlias)
		if err != nil {
			return nil, err
		}
		sourceSessionID := candidateField(sourceSession, "id")
		if sourceSessionID == "" {
			return nil, fmt.Errorf("source split monitoring session has no id")
		}
		sourceGroupID, ok := nodeGroupsByAlias[strings.TrimSpace(valueString(src.NodeGroup))]
		if !ok || sourceGroupID == "" {
			return nil, fmt.Errorf("unable to resolve source node group %q", valueString(src.NodeGroup))
		}
		preferredSourceEgressAlias := ""
		if strings.EqualFold(valueString(dst.EntityType), "application") {
			sourceName := deploymentEntityDisplayName(src, rawRefAlias, "source")
			destinationName := deploymentEntityDisplayName(dst, "", "destination")
			preferredSourceEgressAlias = generatedTunnelAlias("tun-out", sourceName, destinationName)
		}
		sourceEgressID, err := resolveSourceEgressID(sourceSession, src, preferredSourceEgressAlias, sourceEgressAlias)
		if err != nil {
			return nil, err
		}
		results = appendOrMergeMapping(results, splitAssignmentResolved{
			SubMonitoringSessionID: sourceSessionID,
			NodeGroupID:            sourceGroupID,
			VseriesNodeIDs:         vseriesNodesByNodeGroup[sourceGroupID],
			EgressEndpointID:       sourceEgressID,
			EgressIface:            valueString(src.EgressIface),
		})
	}

	_ = rawID
	return results, nil
}

func decodeJSONMap(payload string) (map[string]any, error) {
	var root map[string]any
	if err := json.Unmarshal([]byte(payload), &root); err != nil {
		return nil, err
	}
	return root, nil
}

func extractMonitoringSessions(root map[string]any) []any {
	if sessions, ok := root["monitoringSessions"].([]any); ok {
		return sessions
	}
	for _, key := range []string{"unitedMonitoringSession", "unifiedMonitoringSession", "data", "result"} {
		if nested, ok := root[key].(map[string]any); ok {
			if sessions := extractMonitoringSessions(nested); len(sessions) > 0 {
				return sessions
			}
		}
	}
	return nil
}

func extractMonitoringSessionIDs(root map[string]any) []string {
	if root == nil {
		return nil
	}

	if rawIDs, ok := root["monitoringSessionIds"].([]any); ok {
		ids := make([]string, 0, len(rawIDs))
		for _, item := range rawIDs {
			if id, ok := item.(string); ok && strings.TrimSpace(id) != "" {
				ids = append(ids, normalizeTypedID(id))
			}
		}
		if len(ids) > 0 {
			return ids
		}
	}

	for _, key := range []string{"unitedMonitoringSession", "unifiedMonitoringSession", "data", "result"} {
		if nested, ok := root[key].(map[string]any); ok {
			if ids := extractMonitoringSessionIDs(nested); len(ids) > 0 {
				return ids
			}
		}
	}

	return nil
}

func (r *InlineVSeriesDeployment) getMonitoringSessionsByID(ctx context.Context, ids []string) ([]any, error) {
	out := make([]any, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))

	for _, id := range ids {
		rawID := normalizeTypedID(strings.TrimSpace(id))
		if rawID == "" {
			continue
		}
		if _, exists := seen[rawID]; exists {
			continue
		}
		seen[rawID] = struct{}{}

		respBytes, err := r.fmClient.DoRequest(
			ctx,
			"GET",
			fmt.Sprintf("api/v1.3/cloud/monitoringSessions/%s", rawID),
			nil,
			nil,
			nil,
			"",
		)
		if err != nil {
			continue
		}

		var root map[string]any
		if err := json.Unmarshal(respBytes, &root); err != nil {
			continue
		}

		if session, ok := root["monitoringSession"].(map[string]any); ok && session != nil {
			out = append(out, session)
			continue
		}
		if sessions, ok := root["monitoringSessions"].([]any); ok && len(sessions) > 0 {
			out = append(out, sessions...)
		}
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("unable to hydrate monitoring sessions from monitoringSessionIds")
	}

	return out, nil
}

func (r *InlineVSeriesDeployment) postDerivedVmEndpointIfaceMappings(ctx context.Context, rawID string, mappings []splitAssignmentResolved) error {
	payload, err := buildVseriesEndpointIfaceMappingsPayload(rawID, mappings)
	if err != nil {
		return err
	}
	postErr := r.postJSON(ctx, rawID, "vmEndpointIfaceMappings", payload)
	if postErr == nil {
		return nil
	}

	legacyPayload, legacyErr := buildLegacyVmEndpointIfaceMappingsPayloadFromResolved(rawID, mappings)
	if legacyErr != nil {
		return postErr
	}
	if retryErr := r.postJSON(ctx, rawID, "vmEndpointIfaceMappings", legacyPayload); retryErr != nil {
		return fmt.Errorf("vmEndpointIfaceMappings failed for both payload formats: primary=%v fallback=%v", postErr, retryErr)
	}
	return nil
}

func (r *InlineVSeriesDeployment) resolveSplitMonitoringSessions(ctx context.Context, rawID string, initialRoot map[string]any) ([]any, error) {
	combinedIDs := extractMonitoringSessionIDs(initialRoot)

	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}

		if subPayload, err := r.getUnifiedMonitoringSessionSubPolicies(ctx, rawID); err == nil && strings.TrimSpace(subPayload) != "" {
			if subRoot, decodeErr := decodeJSONMap(subPayload); decodeErr == nil {
				if sessions := extractMonitoringSessions(subRoot); len(sessions) > 0 {
					return sessions, nil
				}
				combinedIDs = append(combinedIDs, extractMonitoringSessionIDs(subRoot)...)
			}
		}

		ums, _, err := r.getUnifiedMonitoringSession(ctx, rawID)
		if err == nil {
			combinedIDs = append(combinedIDs, ums.MonitoringSessionIds...)
		}

		if len(combinedIDs) > 0 {
			if sessions, hydrateErr := r.getMonitoringSessionsByID(ctx, combinedIDs); hydrateErr == nil && len(sessions) > 0 {
				return sessions, nil
			}
		}
	}

	return nil, fmt.Errorf("monitoring sessions are not yet available after split")
}

func findDestinationSession(rawSessions []any, dst *InlineVSeriesTunnelLinkDestinationModel) (map[string]any, error) {
	alias := strings.TrimSpace(valueString(dst.EntityAlias))
	id := strings.TrimSpace(valueString(dst.EntityId))
	if strings.EqualFold(valueString(dst.EntityType), "application") {
		if alias != "" {
			if session, err := findMonitoringSessionByApplicationAlias(rawSessions, alias); err == nil {
				return session, nil
			}
		}
		if strings.Contains(id, commonutils.TypedIDDelim) {
			var err error
			id, err = commonutils.UUIDFromTypedID(id)
			if err != nil {
				return nil, fmt.Errorf("invalid destination.entity_id %q: %w", valueString(dst.EntityId), err)
			}
		}
		if id != "" {
			if session, err := findMonitoringSessionByApplicationID(rawSessions, id); err == nil {
				return session, nil
			}
		}
		return nil, fmt.Errorf("unable to find monitoring session containing application %q", firstNonEmpty(id, alias))
	}
	if alias != "" {
		return findMonitoringSessionByEgressAlias(rawSessions, alias)
	}
	if strings.Contains(id, commonutils.TypedIDDelim) {
		var err error
		id, err = commonutils.UUIDFromTypedID(id)
		if err != nil {
			return nil, fmt.Errorf("invalid destination.entity_id %q: %w", valueString(dst.EntityId), err)
		}
	}
	return findMonitoringSessionByTunnelID(rawSessions, id)
}

func findSourceSession(rawSessions []any, src *InlineVSeriesTunnelLinkSourceModel, rawRefAlias, rawEndpointHint, sourceEgressAlias string) (map[string]any, error) {
	if isInlineEntityType(valueString(src.EntityType)) {
		if rawEndpointHint != "" {
			if session, err := findMonitoringSessionByRawEndpoint(rawSessions, rawEndpointHint, rawRefAlias); err == nil {
				return session, nil
			}
		}
		if sourceEgressAlias != "" {
			if session, err := findMonitoringSessionByEgressAlias(rawSessions, sourceEgressAlias); err == nil {
				return session, nil
			}
		}
		return findMonitoringSessionByRawEndpoint(rawSessions, "", rawRefAlias)
	}
	if strings.EqualFold(valueString(src.EntityType), "application") {
		alias := strings.TrimSpace(valueString(src.EntityAlias))
		if alias != "" {
			if session, err := findMonitoringSessionByApplicationAlias(rawSessions, alias); err == nil {
				return session, nil
			}
		}
		id := strings.TrimSpace(valueString(src.EntityId))
		if strings.Contains(id, commonutils.TypedIDDelim) {
			var err error
			id, err = commonutils.UUIDFromTypedID(id)
			if err != nil {
				return nil, fmt.Errorf("invalid source.entity_id %q: %w", valueString(src.EntityId), err)
			}
		}
		if id != "" {
			if session, err := findMonitoringSessionByApplicationID(rawSessions, id); err == nil {
				return session, nil
			}
		}
		return nil, fmt.Errorf("unable to find monitoring session containing application %q", firstNonEmpty(id, alias))
	}
	alias := strings.TrimSpace(valueString(src.EntityAlias))
	if alias != "" {
		return findMonitoringSessionByTunnelAlias(rawSessions, alias)
	}
	id := strings.TrimSpace(valueString(src.EntityId))
	if strings.Contains(id, commonutils.TypedIDDelim) {
		var err error
		id, err = commonutils.UUIDFromTypedID(id)
		if err != nil {
			return nil, fmt.Errorf("invalid source.entity_id %q: %w", valueString(src.EntityId), err)
		}
	}
	return findMonitoringSessionByTunnelID(rawSessions, id)
}

func resolveDestinationEgressID(session map[string]any, dst *InlineVSeriesTunnelLinkDestinationModel) (string, error) {
	if strings.EqualFold(valueString(dst.EntityType), "application") {
		alias := strings.TrimSpace(valueString(dst.EntityAlias))
		if alias != "" {
			if id, err := resolveTunnelIDByAlias(session, alias, "out"); err == nil {
				return id, nil
			}
		}
		id := strings.TrimSpace(valueString(dst.EntityId))
		if strings.Contains(id, commonutils.TypedIDDelim) {
			var err error
			id, err = commonutils.UUIDFromTypedID(id)
			if err != nil {
				return "", err
			}
		}
		if id != "" {
			if tunnelID, err := findConnectedTunnelIDForEntity(session, id, valueString(dst.EntityAlias), "out"); err == nil {
				return tunnelID, nil
			}
		}
		if tunnelID, err := resolveFirstTunnelIDByDirection(session, "in"); err == nil {
			return tunnelID, nil
		}
		return resolveFirstTunnelIDByDirection(session, "out")
	}

	alias := strings.TrimSpace(valueString(dst.EntityAlias))
	if alias != "" {
		return resolveTunnelIDByAlias(session, alias, "out")
	}
	id := strings.TrimSpace(valueString(dst.EntityId))
	if strings.Contains(id, commonutils.TypedIDDelim) {
		var err error
		id, err = commonutils.UUIDFromTypedID(id)
		if err != nil {
			return "", err
		}
	}
	if id == "" {
		return "", fmt.Errorf("destination egress tunnel alias or id is required")
	}
	return id, nil
}

func resolveSourceEgressID(session map[string]any, src *InlineVSeriesTunnelLinkSourceModel, preferredSourceEgressAlias, sourceEgressAlias string) (string, error) {
	if preferredSourceEgressAlias != "" {
		if id, err := resolveTunnelIDByAlias(session, preferredSourceEgressAlias, "out"); err == nil {
			return id, nil
		}
	}

	if strings.EqualFold(valueString(src.EntityType), "application") {
		alias := strings.TrimSpace(valueString(src.EntityAlias))
		if alias == "" {
			alias = sourceEgressAlias
		}
		id := strings.TrimSpace(valueString(src.EntityId))
		if strings.Contains(id, commonutils.TypedIDDelim) {
			var err error
			id, err = commonutils.UUIDFromTypedID(id)
			if err != nil {
				return "", err
			}
		}
		if alias != "" {
			if tunnelID, err := findConnectedTunnelIDForEntity(session, id, alias, "out"); err == nil {
				return tunnelID, nil
			}
		}
		if id != "" {
			if tunnelID, err := findConnectedTunnelIDForEntity(session, id, "", "out"); err == nil {
				return tunnelID, nil
			}
		}
	}
	alias := strings.TrimSpace(valueString(src.EntityAlias))
	if alias == "" {
		alias = sourceEgressAlias
	}
	if alias != "" {
		if id, err := resolveTunnelIDByAlias(session, alias, "out"); err == nil {
			return id, nil
		}
	}
	return resolveFirstTunnelIDByDirection(session, "out")
}

func appendOrMergeMapping(results []splitAssignmentResolved, incoming splitAssignmentResolved) []splitAssignmentResolved {
	for i := range results {
		if results[i].SubMonitoringSessionID != incoming.SubMonitoringSessionID {
			continue
		}
		if results[i].NodeGroupID == "" {
			results[i].NodeGroupID = incoming.NodeGroupID
		}
		if len(results[i].VseriesNodeIDs) == 0 {
			results[i].VseriesNodeIDs = incoming.VseriesNodeIDs
		}
		if results[i].IngressEndpointID == "" {
			results[i].IngressEndpointID = incoming.IngressEndpointID
			results[i].IngressIface = incoming.IngressIface
		}
		if results[i].EgressEndpointID == "" {
			results[i].EgressEndpointID = incoming.EgressEndpointID
			results[i].EgressIface = incoming.EgressIface
		}
		return results
	}
	return append(results, incoming)
}

func resolveFirstTunnelIDByDirection(sess map[string]any, direction string) (string, error) {
	tunnels, _ := sess["tunnels"].([]any)
	for _, t := range tunnels {
		tunnel, ok := t.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "trafficDirection"), direction) {
			id := candidateField(tunnel, "id")
			if id != "" {
				return id, nil
			}
		}
	}
	return "", fmt.Errorf("unable to resolve %s tunnel id", direction)
}

func findMonitoringSessionByEgressAlias(rawSessions []any, egressAlias string) (map[string]any, error) {
	for _, item := range rawSessions {
		sess, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tunnels, _ := sess["tunnels"].([]any)
		for _, t := range tunnels {
			tunnel, ok := t.(map[string]any)
			if !ok {
				continue
			}
			if strings.EqualFold(candidateField(tunnel, "alias"), egressAlias) &&
				strings.EqualFold(candidateField(tunnel, "trafficDirection"), "out") {
				return sess, nil
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing egress alias %q", egressAlias)
}

func findMonitoringSessionByTunnelAlias(rawSessions []any, alias string) (map[string]any, error) {
	for _, item := range rawSessions {
		session, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tunnels, _ := session["tunnels"].([]any)
		for _, item := range tunnels {
			tunnel, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if strings.EqualFold(candidateField(tunnel, "alias"), alias) {
				return session, nil
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing tunnel alias %q", alias)
}

func findMonitoringSessionByRawEndpoint(rawSessions []any, endpointID, alias string) (map[string]any, error) {
	normalizedTarget := normalizeTypedID(endpointID)
	for _, item := range rawSessions {
		session, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"rawEndPoints", "rawEndpoints"} {
			endpoints, _ := session[key].([]any)
			for _, item := range endpoints {
				endpoint, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if normalizedTarget != "" && strings.EqualFold(normalizeTypedID(candidateField(endpoint, "id")), normalizedTarget) {
					return session, nil
				}
				if alias != "" && strings.EqualFold(candidateField(endpoint, "alias"), alias) {
					return session, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing raw endpoint %q", firstNonEmpty(endpointID, alias))
}

func findMonitoringSessionByApplicationID(rawSessions []any, applicationID string) (map[string]any, error) {
	normalizedTarget := normalizeTypedID(applicationID)
	for _, item := range rawSessions {
		session, ok := item.(map[string]any)
		if !ok {
			continue
		}
		applications, _ := session["applications"].([]any)
		for _, item := range applications {
			app, ok := item.(map[string]any)
			if !ok {
				continue
			}
			appID := normalizeTypedID(candidateField(app, "id"))
			if normalizedTarget != "" && strings.EqualFold(appID, normalizedTarget) {
				return session, nil
			}
		}
		if normalizedTarget != "" {
			if links, ok := session["links"].([]any); ok {
				for _, linkItem := range links {
					link, ok := linkItem.(map[string]any)
					if !ok {
						continue
					}
					source, _ := link["source"].(map[string]any)
					dest, _ := link["dest"].(map[string]any)
					if source == nil && dest == nil {
						continue
					}
					seenApplicationEndpoint := false
					for _, endpoint := range []map[string]any{source, dest} {
						if endpoint == nil {
							continue
						}
						if strings.EqualFold(candidateField(endpoint, "type"), "application") {
							seenApplicationEndpoint = true
							break
						}
					}
					if !seenApplicationEndpoint {
						continue
					}
					sourceID := normalizeTypedID(candidateField(source, "id"))
					destID := normalizeTypedID(candidateField(dest, "id"))
					if strings.EqualFold(sourceID, normalizedTarget) || strings.EqualFold(destID, normalizedTarget) || strings.Contains(strings.ToLower(candidateField(source, "alias")), strings.ToLower(normalizedTarget)) || strings.Contains(strings.ToLower(candidateField(dest, "alias")), strings.ToLower(normalizedTarget)) || strings.Contains(strings.ToLower(candidateField(link, "alias")), strings.ToLower(normalizedTarget)) {
						return session, nil
					}
				}
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing application id %q", applicationID)
}

func findMonitoringSessionByApplicationAlias(rawSessions []any, alias string) (map[string]any, error) {
	for _, item := range rawSessions {
		session, ok := item.(map[string]any)
		if !ok {
			continue
		}
		applications, _ := session["applications"].([]any)
		for _, item := range applications {
			app, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if alias != "" && strings.EqualFold(candidateField(app, "alias"), alias) {
				return session, nil
			}
		}
		if alias != "" {
			if links, ok := session["links"].([]any); ok {
				for _, linkItem := range links {
					link, ok := linkItem.(map[string]any)
					if !ok {
						continue
					}
					source, _ := link["source"].(map[string]any)
					dest, _ := link["dest"].(map[string]any)
					if source == nil && dest == nil {
						continue
					}
					matchOnApplicationEndpoint := false
					for _, endpoint := range []map[string]any{source, dest} {
						if endpoint == nil {
							continue
						}
						if strings.EqualFold(candidateField(endpoint, "type"), "application") {
							matchOnApplicationEndpoint = true
							break
						}
					}
					if !matchOnApplicationEndpoint {
						continue
					}
					if strings.EqualFold(candidateField(source, "alias"), alias) || strings.EqualFold(candidateField(dest, "alias"), alias) || strings.EqualFold(candidateField(link, "alias"), alias) {
						return session, nil
					}
				}
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing application alias %q", alias)
}

func findConnectedTunnelIDForEntity(session map[string]any, entityID, entityAlias, preferredDirection string) (string, error) {
	normalizedEntityID := normalizeTypedID(entityID)
	links, _ := session["links"].([]any)
	for _, item := range links {
		link, ok := item.(map[string]any)
		if !ok {
			continue
		}
		source, _ := link["source"].(map[string]any)
		dest, _ := link["dest"].(map[string]any)
		if source == nil || dest == nil {
			continue
		}
		sourceID := candidateField(source, "id")
		sourceAlias := candidateField(source, "alias")
		destID := candidateField(dest, "id")
		destAlias := candidateField(dest, "alias")
		if normalizedEntityID != "" && (strings.EqualFold(normalizeTypedID(sourceID), normalizedEntityID) || strings.EqualFold(normalizeTypedID(destID), normalizedEntityID)) {
			if tunnelID, err := findTunnelIDByLinkEndpoint(session, source, dest, preferredDirection); err == nil {
				return tunnelID, nil
			}
		}
		if entityAlias != "" && (strings.EqualFold(sourceAlias, entityAlias) || strings.EqualFold(destAlias, entityAlias)) {
			if tunnelID, err := findTunnelIDByLinkEndpoint(session, source, dest, preferredDirection); err == nil {
				return tunnelID, nil
			}
		}
	}
	return "", fmt.Errorf("no connected %s tunnel found for entity %q", preferredDirection, firstNonEmpty(entityID, entityAlias))
}

func findTunnelIDByLinkEndpoint(session map[string]any, source, dest map[string]any, preferredDirection string) (string, error) {
	candidateIDs := []string{candidateField(source, "id"), candidateField(dest, "id")}
	candidateAliases := []string{candidateField(source, "alias"), candidateField(dest, "alias")}
	for _, candidateID := range candidateIDs {
		if strings.TrimSpace(candidateID) == "" {
			continue
		}
		if tunnelID, err := resolveTunnelIDByEntityID(session, candidateID, preferredDirection); err == nil {
			return tunnelID, nil
		}
	}
	for _, candidateAlias := range candidateAliases {
		if strings.TrimSpace(candidateAlias) == "" {
			continue
		}
		if tunnelID, err := resolveTunnelIDByEntityAlias(session, candidateAlias, preferredDirection); err == nil {
			return tunnelID, nil
		}
	}
	return "", fmt.Errorf("no matching %s tunnel id found in link", preferredDirection)
}

func resolveTunnelIDByEntityID(session map[string]any, candidateID, preferredDirection string) (string, error) {
	normalizedCandidate := normalizeTypedID(candidateID)
	tunnels, _ := session["tunnels"].([]any)
	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if normalizedCandidate != "" && strings.EqualFold(normalizeTypedID(candidateField(tunnel, "id")), normalizedCandidate) && strings.EqualFold(candidateField(tunnel, "trafficDirection"), preferredDirection) {
			return candidateField(tunnel, "id"), nil
		}
	}
	return "", fmt.Errorf("no tunnel id matched %q", candidateID)
}

func resolveTunnelIDByEntityAlias(session map[string]any, candidateAlias, preferredDirection string) (string, error) {
	tunnels, _ := session["tunnels"].([]any)
	for _, item := range tunnels {
		tunnel, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "alias"), candidateAlias) && strings.EqualFold(candidateField(tunnel, "trafficDirection"), preferredDirection) {
			return candidateField(tunnel, "id"), nil
		}
	}
	return "", fmt.Errorf("no tunnel alias matched %q", candidateAlias)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func unwrapUMSTopology(root map[string]any) map[string]any {
	for _, key := range []string{"unitedMonitoringSession", "unifiedMonitoringSession"} {
		if nested, ok := root[key].(map[string]any); ok {
			return nested
		}
	}
	return root
}

func findConnectedOutgoingTunnelAlias(root map[string]any, rawEndpointID, rawAlias string) string {
	if rawEndpointID == "" && rawAlias == "" {
		return ""
	}
	links, _ := root["links"].([]any)
	tunnels, _ := root["tunnels"].([]any)
	for _, item := range links {
		link, ok := item.(map[string]any)
		if !ok {
			continue
		}
		source, _ := link["source"].(map[string]any)
		dest, _ := link["dest"].(map[string]any)
		if source == nil || dest == nil {
			continue
		}
		sourceID := candidateField(source, "id")
		sourceAlias := candidateField(source, "alias")
		if (rawEndpointID != "" && strings.EqualFold(sourceID, rawEndpointID)) ||
			(rawAlias != "" && strings.EqualFold(sourceAlias, rawAlias)) {
			destID := candidateField(dest, "id")
			for _, item := range tunnels {
				tunnel, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if strings.EqualFold(candidateField(tunnel, "id"), destID) &&
					strings.EqualFold(candidateField(tunnel, "trafficDirection"), "out") {
					return candidateField(tunnel, "alias")
				}
			}
		}
	}
	return ""
}

func findEntityIDByAlias(root map[string]any, alias, entityType string) string {
	if strings.TrimSpace(alias) == "" {
		return ""
	}
	for _, key := range []string{"rawEndPoints", "rawEndpoints", "tunnels", "applications", "trafficMaps", "inclusionMaps", "exclusionMaps"} {
		items, _ := root[key].([]any)
		for _, item := range items {
			entity, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if strings.EqualFold(candidateField(entity, "alias"), alias) &&
				(entityType == "" || strings.EqualFold(candidateField(entity, "type", "entityType"), entityType) || key == "rawEndPoints" || key == "rawEndpoints") {
				return candidateField(entity, "id")
			}
		}
	}
	return ""
}

func findMonitoringSessionByTunnelID(rawSessions []any, tunnelID string) (map[string]any, error) {
	normalizedTarget := normalizeTypedID(tunnelID)
	for _, item := range rawSessions {
		sess, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tunnels, _ := sess["tunnels"].([]any)
		for _, t := range tunnels {
			tunnel, ok := t.(map[string]any)
			if !ok {
				continue
			}
			if normalizedTarget != "" && strings.EqualFold(normalizeTypedID(candidateField(tunnel, "id")), normalizedTarget) {
				return sess, nil
			}
		}
	}
	return nil, fmt.Errorf("unable to find monitoring session containing tunnel id %q", tunnelID)
}

func resolveTunnelIDByAlias(sess map[string]any, alias, preferredDirection string) (string, error) {
	tunnels, _ := sess["tunnels"].([]any)

	// 1. exact alias + preferred direction
	for _, t := range tunnels {
		tunnel, ok := t.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "alias"), alias) &&
			strings.EqualFold(candidateField(tunnel, "trafficDirection"), preferredDirection) {
			id := candidateField(tunnel, "id")
			if strings.TrimSpace(id) != "" {
				return id, nil
			}
		}
	}

	// 2. exact alias, any direction
	for _, t := range tunnels {
		tunnel, ok := t.(map[string]any)
		if !ok {
			continue
		}
		if strings.EqualFold(candidateField(tunnel, "alias"), alias) {
			id := candidateField(tunnel, "id")
			if strings.TrimSpace(id) != "" {
				return id, nil
			}
		}
	}

	return "", fmt.Errorf("unable to resolve tunnel id for alias %q", alias)
}

func extractMonitoringDomainIDFromSplit(rawSessions []any) (string, error) {
	for _, item := range rawSessions {
		sess, ok := item.(map[string]any)
		if !ok {
			continue
		}
		mdID := candidateField(sess, "monitoringDomainId")
		if strings.TrimSpace(mdID) != "" {
			return mdID, nil
		}
	}
	return "", fmt.Errorf("monitoringDomainId not found in monitoringSessions")
}

func (r *InlineVSeriesDeployment) fetchNodeGroupsByAlias(ctx context.Context, monitoringDomainID string) (map[string]string, error) {
	respBytes, err := r.fmClient.DoRequest(ctx, "GET", fmt.Sprintf("api/v1.3/cloud/nodeGroup/%s", monitoringDomainID), nil, nil, nil, "")
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(respBytes, &root); err != nil {
		return nil, fmt.Errorf("unable to decode nodeGroup response: %w", err)
	}
	out := map[string]string{}
	rawGroups, ok := root["nodeGroups"].([]any)
	if !ok {
		return out, nil
	}
	for _, item := range rawGroups {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		alias := candidateField(m, "alias")
		id := candidateField(m, "id")
		if alias != "" && id != "" {
			out[alias] = id
		}
	}
	return out, nil
}

// validateTunnelLinkNodeGroups fails before any UMS mutation when a tunnel_link references a node group unknown to the monitoring domain.
func (r *InlineVSeriesDeployment) validateTunnelLinkNodeGroups(ctx context.Context, monitoringDomainID string, tunnelLinks []InlineVSeriesTunnelLinkModel) error {
	if strings.TrimSpace(monitoringDomainID) == "" {
		return nil
	}
	nodeGroupsByAlias, err := r.fetchNodeGroupsByAlias(ctx, monitoringDomainID)
	if err != nil {
		return fmt.Errorf("unable to validate tunnel_link node groups: %w", err)
	}
	return checkTunnelLinkNodeGroups(nodeGroupsByAlias, tunnelLinks)
}

func checkTunnelLinkNodeGroups(nodeGroupsByAlias map[string]string, tunnelLinks []InlineVSeriesTunnelLinkModel) error {
	var problems []string
	for idx, tl := range tunnelLinks {
		if tl.Source != nil {
			if alias := strings.TrimSpace(valueString(tl.Source.NodeGroup)); nodeGroupsByAlias[alias] == "" {
				problems = append(problems, fmt.Sprintf("tunnel_link[%d].source.node_group %q", idx, alias))
			}
		}
		if tl.Destination != nil {
			if alias := strings.TrimSpace(valueString(tl.Destination.NodeGroup)); nodeGroupsByAlias[alias] == "" {
				problems = append(problems, fmt.Sprintf("tunnel_link[%d].destination.node_group %q", idx, alias))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}

	known := make([]string, 0, len(nodeGroupsByAlias))
	for alias := range nodeGroupsByAlias {
		known = append(known, fmt.Sprintf("%q", alias))
	}
	sort.Strings(known)
	return fmt.Errorf(
		"%s not found in the monitoring domain (known node groups: [%s]); check the aliases configured in the node group config resource",
		strings.Join(problems, ", "),
		strings.Join(known, ", "),
	)
}

// unsupportedApplicationError reports an FM split rejection (HTTP 406) for an application placed on an incompatible V-Series node group.
type unsupportedApplicationError struct {
	Application string
	NodeGroups  []string
	Err         error
}

func (e *unsupportedApplicationError) Error() string {
	app := "an application destination"
	if e.Application != "" {
		app = fmt.Sprintf("application %q", e.Application)
	}
	groups := make([]string, 0, len(e.NodeGroups))
	for _, g := range e.NodeGroups {
		groups = append(groups, fmt.Sprintf("%q", g))
	}
	return fmt.Sprintf(
		"%s is not supported on V-Series node group(s) [%s]. Use a V-Series AMI, software version, and instance type that support this application, or set tunnel_link.destination.node_group to a compatible node group.\nFM response: %v",
		app,
		strings.Join(groups, ", "),
		e.Err,
	)
}

func (e *unsupportedApplicationError) Unwrap() error {
	return e.Err
}

var fmUnsupportedApplicationRe = regexp.MustCompile(`(?i)application\s*\[([^\]]+)\]\s*is not supported`)

func newUnsupportedApplicationError(tunnelLinks []InlineVSeriesTunnelLinkModel, err error) *unsupportedApplicationError {
	out := &unsupportedApplicationError{Err: err}
	if m := fmUnsupportedApplicationRe.FindStringSubmatch(err.Error()); len(m) == 2 {
		out.Application = strings.TrimSpace(m[1])
	}

	var matched, allAppGroups []string
	for _, tl := range tunnelLinks {
		if tl.Destination == nil || !strings.EqualFold(valueString(tl.Destination.EntityType), "application") {
			continue
		}
		group := strings.TrimSpace(valueString(tl.Destination.NodeGroup))
		allAppGroups = appendUniqueString(allAppGroups, group)
		if out.Application != "" && strings.EqualFold(strings.TrimSpace(valueString(tl.Destination.EntityAlias)), out.Application) {
			matched = appendUniqueString(matched, group)
		}
	}
	out.NodeGroups = matched
	if len(out.NodeGroups) == 0 {
		out.NodeGroups = allAppGroups
	}
	return out
}

func appendUniqueString(list []string, v string) []string {
	for _, existing := range list {
		if existing == v {
			return list
		}
	}
	return append(list, v)
}

// addDeploymentErrorDiagnostic rolls back auto-generated UMS entities when FM rejects the split, so a corrected config can be re-applied cleanly.
func (r *InlineVSeriesDeployment) addDeploymentErrorDiagnostic(ctx context.Context, data *InlineVSeriesDeploymentModel, summary string, err error, diags *diag.Diagnostics) {
	var unsupported *unsupportedApplicationError
	if !errors.As(err, &unsupported) {
		diags.AddError(summary, err.Error())
		return
	}

	detail := err.Error()
	if rawID, idErr := inlineDeploymentUMSRawID(data.MonitoringSessionId.ValueString()); idErr == nil {
		if cleanupErr := r.undeployAndCleanupGeneratedEntities(ctx, rawID, "", valueString(data.ExistingRawRefAlias)); cleanupErr != nil {
			detail += fmt.Sprintf("\n\nAdditionally, cleanup of provider-generated tunnels and links in the unified monitoring session failed: %v", cleanupErr)
		} else {
			detail += "\n\nProvider-generated tunnels and links were removed from the unified monitoring session; no deployment was performed."
		}
	}
	diags.AddError("Application not supported on V-Series node group", detail)
}

func (r *InlineVSeriesDeployment) fetchVseriesNodesByNodeGroup(ctx context.Context, monitoringDomainID string, platform string) (map[string][]string, error) {
	// Support multiple platforms: AWS, Azure, OpenStack
	var endpoint string
	switch strings.ToLower(platform) {
	case strings.ToLower(string(commonutils.TypeAzure)):
		endpoint = fmt.Sprintf("api/v1.3/cloud/azure/fabricDeployment/vseriesNodes/distinct?fieldName=nodeGroupId&monitoringDomainId=%s", monitoringDomainID)
	case strings.ToLower(string(commonutils.TypeOpenStack)):
		endpoint = fmt.Sprintf("api/v1.3/cloud/openstack/fabricDeployment/vseriesNodes/distinct?fieldName=nodeGroupId&monitoringDomainId=%s", monitoringDomainID)
	default:
		// Default to AWS for backward compatibility
		endpoint = fmt.Sprintf("api/v1.3/cloud/aws/fabricDeployment/vseriesNodes/distinct?fieldName=nodeGroupId&monitoringDomainId=%s", monitoringDomainID)
	}
	
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		endpoint,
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
		return nil, fmt.Errorf("unable to decode vseriesNodes response: %w", err)
	}
	out := map[string][]string{}
	rawNodes, ok := root["vseriesNodes"].([]any)
	if !ok {
		return out, nil
	}
	for _, item := range rawNodes {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		nodeGroupID := candidateField(m, "nodeGroupId")
		nodeID := candidateField(m, "nodeId")
		if nodeGroupID == "" || nodeID == "" {
			continue
		}
		out[nodeGroupID] = append(out[nodeGroupID], nodeID)
	}
	return out, nil
}

func buildLegacyVmEndpointIfaceMappingsPayload(rawID string, mappings []InlineVSeriesDeploymentVmMappingModel) (string, error) {
	result := make([]map[string]any, 0, len(mappings))
	for _, mapping := range mappings {
		var nodeGroupIDs []types.String
		if diags := mapping.NodeGroupIds.ElementsAs(context.Background(), &nodeGroupIDs, false); diags.HasError() {
			return "", fmt.Errorf("invalid node_group_ids in vm_endpoint_iface_mapping block")
		}
		rawNodeGroupIDs := make([]string, 0, len(nodeGroupIDs))
		for _, nodeGroupID := range nodeGroupIDs {
			rawNodeGroupIDs = append(rawNodeGroupIDs, nodeGroupID.ValueString())
		}

		var nodeIDs []types.String
		if diags := mapping.VseriesNodeIds.ElementsAs(context.Background(), &nodeIDs, false); diags.HasError() {
			return "", fmt.Errorf("invalid vseries_node_ids in vm_endpoint_iface_mappings block")
		}
		rawNodeIDs := make([]string, 0, len(nodeIDs))
		for _, nodeID := range nodeIDs {
			rawNodeIDs = append(rawNodeIDs, nodeID.ValueString())
		}

		entries := make([]map[string]any, 0, len(mapping.MonitoringSessionEndpointMappings))
		for _, entry := range mapping.MonitoringSessionEndpointMappings {
			endpointID := entry.EndpointId.ValueString()
			if strings.Contains(endpointID, commonutils.TypedIDDelim) {
				rawEndpointID, err := commonutils.UUIDFromTypedID(endpointID)
				if err != nil {
					return "", err
				}
				endpointID = rawEndpointID
			}
			row := map[string]any{
				"iface":      entry.Iface.ValueString(),
				"endpointId": endpointID,
			}
			if !entry.RemoteIp.IsNull() && entry.RemoteIp.ValueString() != "" {
				row["remoteIp"] = entry.RemoteIp.ValueString()
			}
			entries = append(entries, row)
		}

		result = append(result, map[string]any{
			"monitoringSessionId":                    mapping.MonitoringSessionId.ValueString(),
			"nodeGroupIds":                           rawNodeGroupIDs,
			"vseriesNodeIds":                         rawNodeIDs,
			"monitoringSessionEndpointIfaceMappings": entries,
		})
	}

	body, err := json.Marshal(map[string]any{
		"monitoringSessionId":                    rawID,
		"monitoringSessionEndpointIfaceMappings": result,
	})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func buildVseriesEndpointIfaceMappingsPayload(rawID string, mappings []splitAssignmentResolved) (string, error) {
	items := make([]map[string]any, 0, len(mappings))
	for _, m := range mappings {
		endpointIfaceMappings := make([]map[string]any, 0, 2)
		if strings.TrimSpace(m.IngressEndpointID) != "" && strings.TrimSpace(m.IngressIface) != "" {
			endpointIfaceMappings = append(endpointIfaceMappings, map[string]any{
				"iface":      m.IngressIface,
				"endpointId": m.IngressEndpointID,
			})
		}
		if strings.TrimSpace(m.EgressEndpointID) != "" && strings.TrimSpace(m.EgressIface) != "" {
			endpointIfaceMappings = append(endpointIfaceMappings, map[string]any{
				"iface":      m.EgressIface,
				"endpointId": m.EgressEndpointID,
			})
		}
		if len(endpointIfaceMappings) == 0 {
			return "", fmt.Errorf("no endpointIfaceMappings derived for sub monitoring session %q", m.SubMonitoringSessionID)
		}

		items = append(items, map[string]any{
			"monitoringSessionId": m.SubMonitoringSessionID,
			"vseriesEndpointIfaceMappings": []map[string]any{
				{
					"vseriesNodeIds":        m.VseriesNodeIDs,
					"nodeGroupIds":          []string{m.NodeGroupID},
					"endpointIfaceMappings": endpointIfaceMappings,
				},
			},
		})
	}

	body, err := json.Marshal(map[string]any{
		"monitoringSessionId":                    rawID,
		"monitoringSessionEndpointIfaceMappings": items,
	})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func buildLegacyVmEndpointIfaceMappingsPayloadFromResolved(rawID string, mappings []splitAssignmentResolved) (string, error) {
	items := make([]map[string]any, 0, len(mappings))
	for _, m := range mappings {
		endpointMappings := make([]map[string]any, 0, 2)
		if strings.TrimSpace(m.IngressEndpointID) != "" && strings.TrimSpace(m.IngressIface) != "" {
			endpointMappings = append(endpointMappings, map[string]any{
				"iface":      m.IngressIface,
				"endpointId": m.IngressEndpointID,
			})
		}
		if strings.TrimSpace(m.EgressEndpointID) != "" && strings.TrimSpace(m.EgressIface) != "" {
			endpointMappings = append(endpointMappings, map[string]any{
				"iface":      m.EgressIface,
				"endpointId": m.EgressEndpointID,
			})
		}
		if len(endpointMappings) == 0 {
			return "", fmt.Errorf("no endpoint mappings derived for monitoring session %q", m.SubMonitoringSessionID)
		}

		items = append(items, map[string]any{
			"monitoringSessionId":                    m.SubMonitoringSessionID,
			"nodeGroupIds":                           []string{m.NodeGroupID},
			"vseriesNodeIds":                         m.VseriesNodeIDs,
			"monitoringSessionEndpointIfaceMappings": endpointMappings,
		})
	}

	body, err := json.Marshal(map[string]any{
		"monitoringSessionId":                    rawID,
		"monitoringSessionEndpointIfaceMappings": items,
	})
	if err != nil {
		return "", err
	}

	return string(body), nil
}

func valueString(v types.String) string {
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return v.ValueString()
}
