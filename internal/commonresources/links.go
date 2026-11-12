package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

var _ resource.Resource = &Link{}
var _ resource.ResourceWithImportState = &Link{}

func NewLink() resource.Resource {
	return &Link{}
}

type Link struct {
	fmClient *fmclient.FmClient
}

type LinkModel struct {
	Id                  types.String `tfsdk:"id"`
	MonitoringSessionId types.String `tfsdk:"monitoring_session_id"`
	Alias               types.String `tfsdk:"alias"`
	SourceId            types.String `tfsdk:"source_id"`
	SourceType          types.String `tfsdk:"source_type"`
	DestId              types.String `tfsdk:"dest_id"`
	DestType            types.String `tfsdk:"dest_type"`
	SourceAepId         types.Int64  `tfsdk:"source_aep_id"`
}

type FMLink struct {
	Alias  string         `json:"alias,omitempty"`
	Id     string         `json:"id,omitempty"`
	Source FMLinkEndpoint `json:"source,omitempty"`
	Dest   FMLinkEndpoint `json:"dest,omitempty"`
}

type FMLinkEndpoint struct {
	Id    string `json:"id,omitempty"`
	Type  string `json:"type,omitempty"`
	AepId int64  `json:"aepId,omitempty"`
}

func (r *Link) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_link"
}

func (r *Link) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
			},
			"monitoring_session_id": schema.StringAttribute{
				Required: true,
			},
			"alias": schema.StringAttribute{
				Optional: true,
			},
			"source_id": schema.StringAttribute{
				Required: true,
			},
			"source_type": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"dest_id": schema.StringAttribute{
				Required: true,
			},
			"dest_type": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"source_aep_id": schema.Int64Attribute{
				Optional: true,
				Computed: true,
			},
		},
	}
}

func (r *Link) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *fmclient.FmClient, got: %T", req.ProviderData),
		)
		return
	}
	r.fmClient = fmClient
}

func (r *Link) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data LinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateLinkScope(data); err != nil {
		resp.Diagnostics.AddError("Invalid scope", err.Error())
		return
	}

	if isUMSParentID(data.MonitoringSessionId.ValueString()) {
		// Keep the existing UMS validation and create flow unchanged.
		if !data.SourceAepId.IsNull() && !data.SourceAepId.IsUnknown() {
			if !isMapOrLBApp(data.SourceId.ValueString()) {
				resp.Diagnostics.AddError(
					"Invalid source_aep_id",
					fmt.Sprintf("source_aep_id is only valid when source_id is a typed map or load balancing app id; got %q", data.SourceId.ValueString()),
				)
				return
			}
		}

		if err := r.createUMSLink(ctx, &data); err != nil {
			resp.Diagnostics.AddError("Unable to create link on Unified Monitoring Session", err.Error())
			return
		}
	} else {
		if err := r.createMSLink(ctx, &data); err != nil {
			resp.Diagnostics.AddError("Unable to create link on Monitoring Session", err.Error())
			return
		}
	}

	// Optional+Computed attributes may still be unknown when omitted. Resolve them
	// before saving state; for UMS these remain null unless the user configured them.
	if data.SourceType.IsUnknown() {
		data.SourceType = types.StringNull()
	}
	if data.DestType.IsUnknown() {
		data.DestType = types.StringNull()
	}
	if data.SourceAepId.IsUnknown() {
		data.SourceAepId = types.Int64Null()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Link) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data LinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// UMS state refresh behavior is intentionally unchanged.
	if isUMSParentID(data.MonitoringSessionId.ValueString()) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	linkData := FMLink{}
	err := GetMSLinkData(
		ctx,
		data.MonitoringSessionId.ValueString(),
		data.Id.ValueString(),
		&linkData,
		r.fmClient,
	)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Unable to get link details from Monitoring Session",
			fmt.Sprintf("unable to get link details: %s", err),
		)
		return
	}

	updateMSLinkState(&data, &linkData)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Link) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data LinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Keep the pre-existing UMS state-only update behavior unchanged.
	if isUMSParentID(data.MonitoringSessionId.ValueString()) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	resp.Diagnostics.AddError(
		"Link does not support in-place modifications",
		"Regular Monitoring Session links can only be created or deleted. Recreate the resource if changes are needed.",
	)
}

func (r *Link) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data LinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Preserve the existing UMS state-only delete behavior.
	if isUMSParentID(data.MonitoringSessionId.ValueString()) {
		resp.State.RemoveResource(ctx)
		return
	}

	linkID := data.Id.ValueString()
	// Resolve IDs written by the previous regular-MS implementation, which
	// synthesized link::<source UUID>::<destination UUID> instead of storing FM's ID.
	if strings.HasPrefix(linkID, "link::") {
		legacyLink := FMLink{}
		if err := GetMSLinkData(ctx, data.MonitoringSessionId.ValueString(), linkID, &legacyLink, r.fmClient); err != nil {
			var fmErr *fmclient.FMErrors
			if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
				return
			}
			resp.Diagnostics.AddError("Unable to resolve legacy link ID", err.Error())
			return
		}
		linkID = legacyLink.Id
	}

	deletePayload := struct {
		Id string `json:"id"`
	}{
		Id: linkID,
	}
	updateReq := commonutils.UpdateReq{
		Requests: []commonutils.UpdateObject{{
			EntityType: "link",
			Operation:  "delete",
			Link:       deletePayload,
		}},
	}
	_, err := commonutils.UpdateMonSess(
		ctx,
		&updateReq,
		data.MonitoringSessionId.ValueString(),
		r.fmClient,
	)
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			return
		}
		resp.Diagnostics.AddError("Unable to delete link", fmt.Sprintf("link deletion failed: %s", err))
	}
}

func (r *Link) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Import not implemented for link")
}

func validateLinkScope(data LinkModel) error {
	if data.MonitoringSessionId.IsNull() || data.MonitoringSessionId.IsUnknown() || strings.TrimSpace(data.MonitoringSessionId.ValueString()) == "" {
		return fmt.Errorf("monitoring_session_id must be set")
	}
	if _, err := commonutils.ModuleFromTypedID(data.MonitoringSessionId.ValueString()); err != nil {
		return err
	}
	return nil
}

func isUMSParentID(typedID string) bool {
	mod, err := commonutils.ModuleFromTypedID(typedID)
	if err != nil {
		return false
	}
	return mod == commonutils.ModuleUnifiedMonitoringSess
}

func isMapOrLBApp(sourceID string) bool {
	l := strings.ToLower(sourceID)
	return strings.Contains(l, "trafficmap::") ||
		strings.Contains(l, "inclusionmap::") ||
		strings.Contains(l, "exclusionmap::") ||
		strings.Contains(l, "loadbalancingapp::")
}

func fmTypeFromTypedID(typedID string) (string, error) {
	parts, err := commonutils.ParseTypedID(typedID)
	if err != nil {
		return "", fmt.Errorf("invalid typed ID %q: %w", typedID, err)
	}
	switch parts.Module {
	case commonutils.ModuleMap:
		return "map", nil
	case commonutils.ModuleApp:
		return "application", nil
	case commonutils.ModuleTunnelIn, commonutils.ModuleTunnelOut:
		return "tunnel", nil
	case commonutils.ModuleRawEndpoint:
		return "raw", nil
	default:
		return "", fmt.Errorf("typed ID %q has module %q which is not a valid link endpoint", typedID, parts.Module)
	}
}

func validateSourceAepForMS(sourceTyped string, sourceAep types.Int64) error {
	parts, err := commonutils.ParseTypedID(sourceTyped)
	if err != nil {
		return fmt.Errorf("invalid source_id %q: %w", sourceTyped, err)
	}

	isMap := parts.Module == commonutils.ModuleMap
	isLBApp := parts.Module == commonutils.ModuleApp && parts.Type == commonutils.TypeLoadBalancing
	isAMIApp := parts.Module == commonutils.ModuleApp && parts.Type == commonutils.TypeAmi
	requiresAep := isMap || isLBApp || isAMIApp

	if sourceAep.IsNull() || sourceAep.IsUnknown() {
		if requiresAep {
			return fmt.Errorf("source_aep_id is required when source_id refers to a map, load balancing app, or AMI app")
		}
		return nil
	}

	if !requiresAep {
		return fmt.Errorf("source_aep_id is only valid for map, load balancing app, or AMI app sources; got module=%q type=%q", parts.Module, parts.Type)
	}
	if value := sourceAep.ValueInt64(); value < 1 || value > 64 {
		return fmt.Errorf("source_aep_id must be between 1 and 64; got %d", value)
	}
	return nil
}

func (r *Link) createMSLink(ctx context.Context, data *LinkModel) error {
	sourceTyped := data.SourceId.ValueString()
	destTyped := data.DestId.ValueString()

	sourceID, err := commonutils.UUIDFromTypedID(sourceTyped)
	if err != nil {
		return fmt.Errorf("source_id %q is not a valid typed ID: %w", sourceTyped, err)
	}
	destID, err := commonutils.UUIDFromTypedID(destTyped)
	if err != nil {
		return fmt.Errorf("dest_id %q is not a valid typed ID: %w", destTyped, err)
	}

	sourceType, err := fmTypeFromTypedID(sourceTyped)
	if err != nil {
		return fmt.Errorf("failed to derive FM source type from %q: %w", sourceTyped, err)
	}
	destType, err := fmTypeFromTypedID(destTyped)
	if err != nil {
		return fmt.Errorf("failed to derive FM destination type from %q: %w", destTyped, err)
	}
	if err := validateSourceAepForMS(sourceTyped, data.SourceAepId); err != nil {
		return err
	}

	if data.SourceType.IsNull() || data.SourceType.IsUnknown() {
		data.SourceType = types.StringValue(sourceType)
	}
	if data.DestType.IsNull() || data.DestType.IsUnknown() {
		data.DestType = types.StringValue(destType)
	}

	link := &FMLink{
		Alias: valueStringOrEmpty(data.Alias),
		Source: FMLinkEndpoint{
			Id:   sourceID,
			Type: sourceType,
		},
		Dest: FMLinkEndpoint{
			Id:   destID,
			Type: destType,
		},
	}
	if !data.SourceAepId.IsNull() && !data.SourceAepId.IsUnknown() {
		link.Source.AepId = data.SourceAepId.ValueInt64()
	}

	updateReq := commonutils.UpdateReq{
		Requests: []commonutils.UpdateObject{{
			EntityType: "link",
			Operation:  "create",
			Link:       link,
		}},
	}
	id, err := commonutils.UpdateMonSess(ctx, &updateReq, data.MonitoringSessionId.ValueString(), r.fmClient)
	if err != nil {
		return fmt.Errorf("link creation failed: %w", err)
	}
	data.Id = types.StringValue(id)
	return nil
}

func (r *Link) createUMSLink(ctx context.Context, data *LinkModel) error {
	rawUMSID, err := commonutils.UUIDFromTypedID(data.MonitoringSessionId.ValueString())
	if err != nil {
		return err
	}

	topology, err := r.getUMSTopology(ctx, rawUMSID)
	if err != nil {
		return err
	}

	sourceID := normalizeSpecialUMSEndpoint(data.SourceId.ValueString(), topology)
	destID := normalizeSpecialUMSEndpoint(data.DestId.ValueString(), topology)

	if sourceID == "AUTO_INLINE_SOURCE" {
		inlineID, err := findInlineSourceEntityID(topology, "FmAuto-inline-source")
		if err != nil {
			return err
		}
		sourceID = inlineID
	}

	if !hasOutgoingLinkFromSource(topology, sourceID) {
		if inlineID, err := findInlineSourceEntityID(topology, "FmAuto-inline-source"); err == nil && inlineID == sourceID {
			// explicit inline source link: allowed
		}
	}

	link := map[string]any{
		"alias": valueStringOrEmpty(data.Alias),
		"source": map[string]any{
			"id":   sourceID,
			"type": defaultString(valueStringOrEmpty(data.SourceType), inferUMSEntityType(topology, sourceID)),
		},
		"dest": map[string]any{
			"id":   destID,
			"type": defaultString(valueStringOrEmpty(data.DestType), inferUMSEntityType(topology, destID)),
		},
	}
	if !data.SourceAepId.IsNull() && !data.SourceAepId.IsUnknown() {
		link["source"].(map[string]any)["aepId"] = data.SourceAepId.ValueInt64()
	}

	reqBody := map[string]any{
		"requests": []map[string]any{
			{
				"entityType": "link",
				"operation":  "create",
				"link":       link,
			},
		},
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	_, err = r.fmClient.DoRequest(
		ctx,
		"POST",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/updateEntities?deploymentMode=MANUAL", rawUMSID),
		nil,
		nil,
		bytes.NewBuffer(payload),
		"application/json",
	)
	if err != nil {
		return fmt.Errorf("link creation failed: %w", err)
	}

	data.Id = types.StringValue("umsLink::" + sourceID + "::" + destID)
	return nil
}

func (r *Link) getUMSTopology(ctx context.Context, rawUMSID string) (map[string]any, error) {
	respBytes, err := r.fmClient.DoRequest(
		ctx,
		"GET",
		fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawUMSID),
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

func normalizeTypedID(id string) string {
	if strings.Contains(id, commonutils.TypedIDDelim) {
		raw, err := commonutils.UUIDFromTypedID(id)
		if err == nil {
			return raw
		}
	}
	return id
}

func normalizeSpecialUMSEndpoint(id string, topology map[string]any) string {
	if id == "AUTO_INLINE_SOURCE" {
		return id
	}
	return normalizeTypedID(id)
}

func inferUMSEntityType(topology map[string]any, id string) string {
	for _, key := range []struct {
		Name string
		Type string
	}{
		{"rawEndPoints", "raw"},
		{"rawEndpoints", "raw"},
		{"tunnels", "tunnel"},
		{"applications", "application"},
		{"trafficMaps", "trafficMap"},
		{"inclusionMaps", "inclusionMap"},
		{"exclusionMaps", "exclusionMap"},
	} {
		if arr, ok := topology[key.Name].([]any); ok {
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if candidateField(m, "id") == id {
					return key.Type
				}
			}
		}
	}
	return ""
}

func hasOutgoingLinkFromSource(topology map[string]any, sourceID string) bool {
	links, ok := topology["links"].([]any)
	if !ok {
		return false
	}
	for _, l := range links {
		m, ok := l.(map[string]any)
		if !ok {
			continue
		}
		src, _ := m["source"].(map[string]any)
		if strings.EqualFold(candidateField(src, "id"), sourceID) {
			return true
		}
	}
	return false
}

func findInlineSourceEntityID(topology map[string]any, configuredAlias string) (string, error) {
	for _, key := range []string{"rawEndPoints", "rawEndpoints", "rawEndPoint", "rawEndpoint"} {
		if raw, ok := topology[key]; ok {
			if id := findInlineSourceEntityIDInValue(raw, configuredAlias); id != "" {
				return id, nil
			}
		}
	}

	if strings.TrimSpace(configuredAlias) != "" {
		id, err := findExistingEntityID(topology, entityLookupHint{
			EntityType: "raw",
			Alias:      configuredAlias,
		})
		if err == nil && strings.TrimSpace(id) != "" {
			return id, nil
		}
	}

	for _, alias := range []string{"FmAuto-inline-source", "inline-source", "inline source", "Inline-Source"} {
		id, err := findExistingEntityID(topology, entityLookupHint{
			EntityType: "raw",
			Alias:      alias,
		})
		if err == nil && strings.TrimSpace(id) != "" {
			return id, nil
		}
	}

	return "", fmt.Errorf("no existing inline source raw endpoint found")
}

type entityLookupHint struct {
	EntityType string
	Alias      string
	Name       string
}

func findInlineSourceEntityIDInValue(value any, configuredAlias string) string {
	switch typed := value.(type) {
	case map[string]any:
		entityType := candidateField(typed, "type", "entityType")
		alias := candidateField(typed, "alias")
		name := candidateField(typed, "name")
		id := candidateField(typed, "id")

		if strings.TrimSpace(id) != "" {
			if strings.TrimSpace(configuredAlias) != "" &&
				(strings.EqualFold(alias, configuredAlias) || strings.EqualFold(name, configuredAlias)) {
				return id
			}
			if strings.EqualFold(entityType, "raw") || entityType == "" {
				if strings.EqualFold(alias, "FmAuto-inline-source") ||
					strings.EqualFold(alias, "inline-source") ||
					strings.EqualFold(name, "FmAuto-inline-source") ||
					strings.EqualFold(name, "inline-source") {
					return id
				}
			}
		}

		for _, nested := range typed {
			if id := findInlineSourceEntityIDInValue(nested, configuredAlias); id != "" {
				return id
			}
		}
	case []any:
		for _, item := range typed {
			if id := findInlineSourceEntityIDInValue(item, configuredAlias); id != "" {
				return id
			}
		}
	}
	return ""
}

func findExistingEntityID(topology map[string]any, hint entityLookupHint) (string, error) {
	var matches []map[string]any
	collectEntityMatches(topology, hint, &matches)

	if len(matches) == 0 {
		return "", fmt.Errorf("no existing entity matched type=%q alias=%q name=%q", hint.EntityType, hint.Alias, hint.Name)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("multiple existing entities matched type=%q alias=%q name=%q", hint.EntityType, hint.Alias, hint.Name)
	}

	id := candidateField(matches[0], "id")
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("matched entity missing id")
	}
	return id, nil
}

func collectEntityMatches(value any, hint entityLookupHint, matches *[]map[string]any) {
	switch typed := value.(type) {
	case map[string]any:
		if entityMatchesHint(typed, hint) {
			*matches = append(*matches, typed)
		}
		for _, nested := range typed {
			collectEntityMatches(nested, hint, matches)
		}
	case []any:
		for _, item := range typed {
			collectEntityMatches(item, hint, matches)
		}
	}
}

func entityMatchesHint(entity map[string]any, hint entityLookupHint) bool {
	entityType := candidateField(entity, "type", "entityType")
	if strings.TrimSpace(hint.EntityType) != "" && entityType != "" && !strings.EqualFold(strings.TrimSpace(hint.EntityType), entityType) {
		return false
	}
	if alias := strings.TrimSpace(hint.Alias); alias != "" && !strings.EqualFold(alias, candidateField(entity, "alias")) {
		return false
	}
	if name := strings.TrimSpace(hint.Name); name != "" && !strings.EqualFold(name, candidateField(entity, "name")) {
		return false
	}
	if strings.TrimSpace(candidateField(entity, "id")) == "" {
		return false
	}
	return true
}

func GetMSLinkData(
	ctx context.Context,
	monitoringSessId, linkId string,
	linkData *FMLink,
	fmClient *fmclient.FmClient,
) error {
	fmResp := struct {
		Id    string   `json:"id,omitempty"`
		Links []FMLink `json:"links"`
	}{Id: monitoringSessId}

	if err := UpdateMSData(ctx, monitoringSessId, &fmResp, fmClient); err != nil {
		return fmt.Errorf("failed to get monitoring session %q links: %w", monitoringSessId, err)
	}
	for _, link := range fmResp.Links {
		if link.Id == "" {
			return fmt.Errorf("monitoring session %q contains link with empty id field", monitoringSessId)
		}
		if link.Id == linkId || legacyLinkMatches(linkId, &link) {
			*linkData = link
			return nil
		}
	}
	return fmclient.NewFMError(
		fmclient.ObjectNotFound,
		fmt.Sprintf("monitoring session link not found: monitoring_session_id=%s link_id=%s", monitoringSessId, linkId),
		nil,
	)
}

func legacyLinkMatches(linkId string, link *FMLink) bool {
	if !strings.HasPrefix(linkId, "link::") {
		return false
	}
	parts := strings.SplitN(strings.TrimPrefix(linkId, "link::"), "::", 2)
	return len(parts) == 2 && link.Source.Id == parts[0] && link.Dest.Id == parts[1]
}

func updateMSLinkState(data *LinkModel, fmData *FMLink) {
	if data.SourceType.IsNull() || data.SourceType.IsUnknown() {
		data.SourceType = types.StringValue(fmData.Source.Type)
	}
	if data.DestType.IsNull() || data.DestType.IsUnknown() {
		data.DestType = types.StringValue(fmData.Dest.Type)
	}
	if fmData.Source.AepId != 0 {
		data.SourceAepId = types.Int64Value(fmData.Source.AepId)
	} else {
		data.SourceAepId = types.Int64Null()
	}
	// Alias is user-configurable (not computed); leave it as configured.
	if fmData.Id != "" {
		data.Id = types.StringValue(fmData.Id)
	}
}

func GetMSLinks(ctx context.Context, monitoringSessId string, fmClient *fmclient.FmClient) ([]FMLink, error) {
	fmResp := struct {
		Id    string   `json:"id,omitempty"`
		Links []FMLink `json:"links"`
	}{
		Id: monitoringSessId,
	}

	if err := UpdateMSData(ctx, monitoringSessId, &fmResp, fmClient); err != nil {
		return nil, fmt.Errorf("failed to get monitoring session %q links: %w", monitoringSessId, err)
	}

	return fmResp.Links, nil
}

func candidateField(candidate map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := candidate[key]; ok {
			if s, ok := value.(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func valueStringOrEmpty(v types.String) string {
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return v.ValueString()
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
