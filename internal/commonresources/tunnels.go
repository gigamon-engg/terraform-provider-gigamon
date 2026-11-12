package commonresources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/commonutils"
	"terraform-provider-gigamon/internal/fmclient"
)

func NewTunnelOut() resource.Resource { return &tunnelOutResource{} }
func NewTunnelIn() resource.Resource  { return &tunnelInResource{} }

type tunnelOutResource struct{ fmClient *fmclient.FmClient }
type tunnelInResource struct{ fmClient *fmclient.FmClient }

var _ resource.Resource = &tunnelOutResource{}
var _ resource.Resource = &tunnelInResource{}

type L2GreConfig struct {
	Key types.Int32 `tfsdk:"key"`
}
type VxlanConfig struct {
	Vni             types.Int32 `tfsdk:"vni"`
	DestinationPort types.Int32 `tfsdk:"destination_port"`
}
type GeneveConfig struct {
	Vni             types.Int32 `tfsdk:"vni"`
	DestinationPort types.Int32 `tfsdk:"destination_port"`
}
type ErspanConfig struct {
	FlowId types.Int32 `tfsdk:"flow_id"`
}
type TlsPcapngConfig struct {
	TlsKeyAlias     types.String `tfsdk:"tls_key_alias"`
	TlsCipher       types.String `tfsdk:"tls_cipher"`
	TlsVersion      types.String `tfsdk:"tls_version"`
	TlsSAck         types.String `tfsdk:"tls_sack"`
	TlsSynRetries   types.Int32  `tfsdk:"tls_syn_retries"`
	TlsDelayAck     types.String `tfsdk:"tls_delay_ack"`
	SourcePort      types.Int32  `tfsdk:"source_port"`
	DestinationPort types.Int32  `tfsdk:"destination_port"`
}
type UdpConfig struct {
	SourcePort      types.Int32 `tfsdk:"source_port"`
	DestinationPort types.Int32 `tfsdk:"destination_port"`
}

type TunnelOutModel struct {
	MonitoringSessionId types.String     `tfsdk:"monitoring_session_id"`
	Alias               types.String     `tfsdk:"alias"`
	Id                  types.String     `tfsdk:"id"`
	Type                types.String     `tfsdk:"type"`
	TrafficDirection    types.String     `tfsdk:"traffic_direction"`
	Description         types.String     `tfsdk:"description"`
	RemoteIP            types.String     `tfsdk:"remote_ip"`
	Mtu                 types.Int32      `tfsdk:"mtu"`
	Ttl                 types.Int32      `tfsdk:"ttl"`
	Dscp                types.Int32      `tfsdk:"dscp"`
	Prec                types.Int32      `tfsdk:"prec"`
	FlowLabel           types.Int32      `tfsdk:"flow_label"`
	L2Gre               *L2GreConfig     `tfsdk:"l2gre"`
	Vxlan               *VxlanConfig     `tfsdk:"vxlan"`
	TlsPcapng           *TlsPcapngConfig `tfsdk:"tls_pcapng"`
	Udp                 *UdpConfig       `tfsdk:"udp"`
}

type TunnelInModel struct {
	MonitoringSessionId types.String     `tfsdk:"monitoring_session_id"`
	Alias               types.String     `tfsdk:"alias"`
	Id                  types.String     `tfsdk:"id"`
	Type                types.String     `tfsdk:"type"`
	TrafficDirection    types.String     `tfsdk:"traffic_direction"`
	Description         types.String     `tfsdk:"description"`
	RemoteIP            types.String     `tfsdk:"remote_ip"`
	L2Gre               *L2GreConfig     `tfsdk:"l2gre"`
	Vxlan               *VxlanConfig     `tfsdk:"vxlan"`
	Geneve              *GeneveConfig    `tfsdk:"geneve"`
	Erspan              *ErspanConfig    `tfsdk:"erspan"`
	TlsPcapng           *TlsPcapngConfig `tfsdk:"tls_pcapng"`
}

type FMTunnel struct {
	Type             string `json:"type,omitempty"`
	Id               string `json:"id,omitempty"`
	Alias            string `json:"alias,omitempty"`
	Description      string `json:"description,omitempty"`
	TrafficDirection string `json:"trafficDirection,omitempty"`
	IpVersion        string `json:"ipVersion,omitempty"`
	AdminState       string `json:"adminState,omitempty"`
	RemoteIP         string `json:"remoteIP,omitempty"`
	Mtu              int32  `json:"mtu,omitempty"`
	Ttl              int32  `json:"ttl,omitempty"`
	Dscp             int32  `json:"dscp,omitempty"`
	Prec             int32  `json:"prec,omitempty"`
	FlowLabel        int32  `json:"flowLabel,omitempty"`
	Key              int32  `json:"key,omitempty"`
	Vni              int32  `json:"vni,omitempty"`
	SPort            int32  `json:"sport,omitempty"`
	DPort            int32  `json:"dport,omitempty"`
	FlowId           int32  `json:"flowId,omitempty"`
	Mtls             string `json:"mtls,omitempty"`
	KeyAlias         string `json:"keyAlias,omitempty"`
	Cipher           string `json:"cipher,omitempty"`
	TlsVersion       string `json:"tlsVersion,omitempty"`
	SAck             string `json:"sAck,omitempty"`
	SynRetries       int32  `json:"synRetries,omitempty"`
	DelayAck         string `json:"delayAck,omitempty"`
}

func (r *tunnelOutResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel_out"
}
func (r *tunnelInResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel_in"
}

func l2GreBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{"key": schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(0), Validators: []validator.Int32{int32validator.AtLeast(0)}}}}
}
func vxlanBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{"vni": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 16777215)}}, "destination_port": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}}}}
}
func geneveBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{"vni": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 16777215)}}, "destination_port": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}}}}
}
func erspanBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{"flow_id": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 1023)}}}}
}
func baseTlsPcapngBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{
		"tls_key_alias":    schema.StringAttribute{Optional: true},
		"tls_cipher":       schema.StringAttribute{Optional: true},
		"tls_version":      schema.StringAttribute{Optional: true},
		"tls_sack":         schema.StringAttribute{Optional: true},
		"tls_syn_retries":  schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 6)}},
		"tls_delay_ack":    schema.StringAttribute{Optional: true},
		"source_port":      schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}},
		"destination_port": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}},
	}}
}
func tlsPcapngOutBlock() schema.SingleNestedBlock { return baseTlsPcapngBlock() }
func tlsPcapngInBlock() schema.SingleNestedBlock  { return baseTlsPcapngBlock() }
func udpBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{"source_port": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}}, "destination_port": schema.Int32Attribute{Optional: true, Validators: []validator.Int32{int32validator.Between(1, 65535)}}}}
}

func (r *tunnelOutResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"alias":                 schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"monitoring_session_id": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"type":                  schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"traffic_direction":     schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"description":           schema.StringAttribute{Optional: true},
			"remote_ip":             schema.StringAttribute{Required: true, Validators: []validator.String{ipLiteralValidator{}}},
			"mtu":                   schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(1500), Validators: []validator.Int32{int32validator.Between(1280, 9600)}},
			"ttl":                   schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(64), Validators: []validator.Int32{int32validator.Between(1, 255)}},
			"dscp":                  schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(0), Validators: []validator.Int32{int32validator.Between(0, 63)}},
			"prec":                  schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(0), Validators: []validator.Int32{int32validator.Between(0, 7)}},
			"flow_label":            schema.Int32Attribute{Optional: true, Computed: true, Default: int32default.StaticInt32(0), Validators: []validator.Int32{int32validator.Between(0, 1048575)}},
			"id":                    schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
		Blocks: map[string]schema.Block{"l2gre": l2GreBlock(), "vxlan": vxlanBlock(), "tls_pcapng": tlsPcapngOutBlock(), "udp": udpBlock()},
	}
}

func (r *tunnelInResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"alias":                 schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"monitoring_session_id": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"type":                  schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"traffic_direction":     schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"description":           schema.StringAttribute{Optional: true},
			"remote_ip":             schema.StringAttribute{Optional: true, Validators: []validator.String{ipLiteralValidator{}}},
			"id":                    schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
		Blocks: map[string]schema.Block{"l2gre": l2GreBlock(), "vxlan": vxlanBlock(), "geneve": geneveBlock(), "erspan": erspanBlock(), "tls_pcapng": tlsPcapngInBlock()},
	}
}

func (r *tunnelOutResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("l2gre"), path.MatchRoot("vxlan"), path.MatchRoot("tls_pcapng"), path.MatchRoot("udp")),
		tlsKeyAliasOutValidator{},
	}
}
func (r *tunnelInResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("l2gre"), path.MatchRoot("vxlan"), path.MatchRoot("geneve"), path.MatchRoot("erspan"), path.MatchRoot("tls_pcapng")),
	}
}

func (r *tunnelOutResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	tunnelConfigure(req, resp, &r.fmClient)
}
func (r *tunnelInResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	tunnelConfigure(req, resp, &r.fmClient)
}
func tunnelConfigure(req resource.ConfigureRequest, resp *resource.ConfigureResponse, client **fmclient.FmClient) {
	if req.ProviderData == nil {
		return
	}
	fmClient, ok := req.ProviderData.(*fmclient.FmClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *fmclient.FmClient, got: %T. Report the issue to Gigamon", req.ProviderData))
		return
	}
	*client = fmClient
}

func inferTunnelTypeFromBlocks(l2 *L2GreConfig, vx *VxlanConfig, ge *GeneveConfig, er *ErspanConfig, tls *TlsPcapngConfig, udp *UdpConfig) string {
	switch {
	case l2 != nil:
		return "l2gre"
	case vx != nil:
		return "vxlan"
	case ge != nil:
		return "geneve"
	case er != nil:
		return "erspan"
	case tls != nil:
		return "tlspcapng"
	case udp != nil:
		return "udp"
	default:
		return ""
	}
}
func inferIpVersionFromRemoteIP(remoteIP string) string {
	if ip := net.ParseIP(remoteIP); ip != nil {
		if ip.To4() != nil {
			return "IPV4"
		}
		return "IPV6"
	}
	return ""
}

type ipLiteralValidator struct{}

func (v ipLiteralValidator) Description(ctx context.Context) string {
	return "must be a valid IPv4 or IPv6 address literal"
}
func (v ipLiteralValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v ipLiteralValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if net.ParseIP(req.ConfigValue.ValueString()) == nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid IP address", fmt.Sprintf("remote_ip %q is not a valid IPv4 or IPv6 literal", req.ConfigValue.ValueString()))
	}
}

type tlsKeyAliasOutValidator struct{}

func (v tlsKeyAliasOutValidator) Description(ctx context.Context) string {
	return "tls_key_alias is not supported on TLS-PCAPNG egress tunnels"
}
func (v tlsKeyAliasOutValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v tlsKeyAliasOutValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data TunnelOutModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.TlsPcapng != nil && !data.TlsPcapng.TlsKeyAlias.IsNull() && !data.TlsPcapng.TlsKeyAlias.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("tls_pcapng").AtName("tls_key_alias"), "tls_key_alias not supported for TLS-PCAPNG egress tunnels", "tls_key_alias is only valid for ingress TLS-PCAPNG tunnels.")
	}
}

func createFMTunnelFromOut(data *TunnelOutModel) *FMTunnel {
	t := inferTunnelTypeFromBlocks(data.L2Gre, data.Vxlan, nil, nil, data.TlsPcapng, data.Udp)
	if t != "" {
		data.Type = types.StringValue(t)
	}
	fm := &FMTunnel{Alias: data.Alias.ValueString(), Description: data.Description.ValueString(), Type: t, TrafficDirection: "out", IpVersion: inferIpVersionFromRemoteIP(data.RemoteIP.ValueString()), RemoteIP: data.RemoteIP.ValueString(), Mtu: data.Mtu.ValueInt32(), Ttl: data.Ttl.ValueInt32(), Dscp: data.Dscp.ValueInt32(), Prec: data.Prec.ValueInt32(), FlowLabel: data.FlowLabel.ValueInt32(), AdminState: "enabled"}
	switch t {
	case "l2gre":
		if data.L2Gre != nil {
			fm.Key = data.L2Gre.Key.ValueInt32()
		}
	case "vxlan":
		if data.Vxlan != nil {
			fm.Vni = data.Vxlan.Vni.ValueInt32()
			fm.DPort = data.Vxlan.DestinationPort.ValueInt32()
		}
	case "udp":
		if data.Udp != nil {
			fm.SPort = data.Udp.SourcePort.ValueInt32()
			fm.DPort = data.Udp.DestinationPort.ValueInt32()
		}
	case "tlspcapng":
		if data.TlsPcapng != nil {
			fm.Mtls = "disable"
			fm.Cipher = data.TlsPcapng.TlsCipher.ValueString()
			fm.TlsVersion = data.TlsPcapng.TlsVersion.ValueString()
			fm.SAck = data.TlsPcapng.TlsSAck.ValueString()
			fm.SynRetries = data.TlsPcapng.TlsSynRetries.ValueInt32()
			fm.DelayAck = data.TlsPcapng.TlsDelayAck.ValueString()
			fm.SPort = data.TlsPcapng.SourcePort.ValueInt32()
			fm.DPort = data.TlsPcapng.DestinationPort.ValueInt32()
		}
	}
	return fm
}
func createFMTunnelFromIn(data *TunnelInModel) *FMTunnel {
	t := inferTunnelTypeFromBlocks(data.L2Gre, data.Vxlan, data.Geneve, data.Erspan, data.TlsPcapng, nil)
	if t != "" {
		data.Type = types.StringValue(t)
	}
	fm := &FMTunnel{Alias: data.Alias.ValueString(), Description: data.Description.ValueString(), Type: t, TrafficDirection: "in", AdminState: "enabled"}
	if !data.RemoteIP.IsNull() && !data.RemoteIP.IsUnknown() {
		fm.RemoteIP = data.RemoteIP.ValueString()
		fm.IpVersion = inferIpVersionFromRemoteIP(data.RemoteIP.ValueString())
	}
	switch t {
	case "l2gre":
		if data.L2Gre != nil {
			fm.Key = data.L2Gre.Key.ValueInt32()
		}
	case "vxlan":
		if data.Vxlan != nil {
			fm.Vni = data.Vxlan.Vni.ValueInt32()
			fm.DPort = data.Vxlan.DestinationPort.ValueInt32()
		}
	case "geneve":
		if data.Geneve != nil {
			fm.Vni = data.Geneve.Vni.ValueInt32()
			fm.DPort = data.Geneve.DestinationPort.ValueInt32()
		}
	case "erspan":
		if data.Erspan != nil {
			fm.FlowId = data.Erspan.FlowId.ValueInt32()
		}
	case "tlspcapng":
		if data.TlsPcapng != nil {
			fm.Mtls = "disable"
			fm.KeyAlias = data.TlsPcapng.TlsKeyAlias.ValueString()
			fm.Cipher = data.TlsPcapng.TlsCipher.ValueString()
			fm.TlsVersion = data.TlsPcapng.TlsVersion.ValueString()
			fm.SAck = data.TlsPcapng.TlsSAck.ValueString()
			fm.SynRetries = data.TlsPcapng.TlsSynRetries.ValueInt32()
			fm.DelayAck = data.TlsPcapng.TlsDelayAck.ValueString()
			fm.SPort = data.TlsPcapng.SourcePort.ValueInt32()
			fm.DPort = data.TlsPcapng.DestinationPort.ValueInt32()
		}
	}
	return fm
}

func updateOutTFStruct(data *TunnelOutModel, fmData *FMTunnel) {
	data.Alias = types.StringValue(fmData.Alias)
	if strings.TrimSpace(fmData.Description) != "" {
		data.Description = types.StringValue(fmData.Description)
	} else {
		data.Description = types.StringNull()
	}
	data.Type = types.StringValue(fmData.Type)
	data.TrafficDirection = types.StringValue(fmData.TrafficDirection)
	if fmData.RemoteIP != "" {
		data.RemoteIP = types.StringValue(fmData.RemoteIP)
	}
	data.Mtu = types.Int32Value(fmData.Mtu)
	data.Ttl = types.Int32Value(fmData.Ttl)
	data.Dscp = types.Int32Value(fmData.Dscp)
	data.Prec = types.Int32Value(fmData.Prec)
	data.FlowLabel = types.Int32Value(fmData.FlowLabel)
}
func updateInTFStruct(data *TunnelInModel, fmData *FMTunnel) {
	data.Alias = types.StringValue(fmData.Alias)
	if strings.TrimSpace(fmData.Description) != "" {
		data.Description = types.StringValue(fmData.Description)
	} else {
		data.Description = types.StringNull()
	}
	data.Type = types.StringValue(fmData.Type)
	data.TrafficDirection = types.StringValue(fmData.TrafficDirection)
	if fmData.RemoteIP != "" {
		data.RemoteIP = types.StringValue(fmData.RemoteIP)
	}
}

func getParentScope(msID types.String) (scope string, parentID string, err error) {
	if msID.IsNull() || msID.IsUnknown() || strings.TrimSpace(msID.ValueString()) == "" {
		return "", "", fmt.Errorf("monitoring_session_id must be set")
	}
	mod, err := commonutils.ModuleFromTypedID(msID.ValueString())
	if err != nil {
		return "", "", err
	}
	if mod == commonutils.ModuleUnifiedMonitoringSess {
		raw, e := commonutils.UUIDFromTypedID(msID.ValueString())
		if e != nil {
			return "", "", e
		}
		return "ums", raw, nil
	}
	return "ms", msID.ValueString(), nil
}

func tunnelUpdateEntities(ctx context.Context, rawUmsID string, op string, fmTunnel *FMTunnel, client *fmclient.FmClient) (string, error) {
	payloadMap := map[string]any{"requests": []map[string]any{{"entityType": "tunnel", "operation": op, "tunnel": fmTunnel}}}
	b, _ := json.Marshal(payloadMap)
	respBytes, err := client.DoRequest(ctx, "POST", fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s/updateEntities?deploymentMode=MANUAL", rawUmsID), nil, nil, bytes.NewBuffer(b), "application/json")
	if err != nil {
		return "", err
	}
	if op == "delete" {
		return "", nil
	}
	var root map[string]any
	if err := json.Unmarshal(respBytes, &root); err != nil {
		return "", err
	}
	responses, ok := root["operationResponses"].([]any)
	if !ok || len(responses) == 0 {
		return "", fmt.Errorf("updateEntities response missing operationResponses")
	}
	return tunnelExtractOperationResponseID(responses[0]), nil
}

func tunnelExtractOperationResponseID(value any) string {
	switch v := value.(type) {
	case map[string]any:
		if id, ok := v["id"].(string); ok && strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
		for _, nested := range v {
			if id := tunnelExtractOperationResponseID(nested); id != "" {
				return id
			}
		}
	case []any:
		for _, item := range v {
			if id := tunnelExtractOperationResponseID(item); id != "" {
				return id
			}
		}
	}
	return ""
}

func getUMSTunnelData(ctx context.Context, rawUmsID string, typedID string, tunnelData *FMTunnel, client *fmclient.FmClient) (bool, error) {
	rawID, err := commonutils.UUIDFromTypedID(typedID)
	if err != nil {
		return false, err
	}
	respBytes, err := client.DoRequest(ctx, "GET", fmt.Sprintf("api/v1.3/cloud/unitedMonitoringSessions/%s", rawUmsID), nil, nil, nil, "")
	if err != nil {
		return false, err
	}
	var root map[string]any
	if err := json.Unmarshal(respBytes, &root); err != nil {
		return false, err
	}
	sessionRoot := root
	if nested, ok := root["unitedMonitoringSession"].(map[string]any); ok {
		sessionRoot = nested
	}
	items, ok := sessionRoot["tunnels"].([]any)
	if !ok {
		return false, nil
	}
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if id, _ := m["id"].(string); id == rawID {
			b, _ := json.Marshal(m)
			if err := json.Unmarshal(b, tunnelData); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

func GetMSTunnelData(ctx context.Context, monitoringSessId, tunnelId, tunnelAlias string, tunnelData *FMTunnel, fmClient *fmclient.FmClient) (bool, error) {
	if tunnelId != "" {
		rawID, err := commonutils.UUIDFromTypedID(tunnelId)
		if err != nil {
			return false, err
		}
		tunnelId = rawID
	}
	fmResp := struct {
		Id      string     `json:"id,omitempty"`
		Tunnels []FMTunnel `json:"tunnels"`
	}{Id: monitoringSessId}
	if err := UpdateMSData(ctx, monitoringSessId, &fmResp, fmClient); err != nil {
		return false, err
	}
	for _, tnl := range fmResp.Tunnels {
		if tunnelId != "" && tunnelId == tnl.Id {
			*tunnelData = tnl
			return true, nil
		}
	}
	return false, nil
}

func (r *tunnelOutResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TunnelOutModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.TrafficDirection = types.StringValue("out")
	fmTunnel := createFMTunnelFromOut(&data)
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		resp.Diagnostics.AddError("Invalid scope", err.Error())
		return
	}
	var id string
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "create", Tunnel: fmTunnel}}}
		id, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		id, err = tunnelUpdateEntities(ctx, parentID, "create", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to create tunnel", err.Error())
		return
	}
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleTunnelOut, commonutils.Type(fmTunnel.Type), id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create typed ID", err.Error())
		return
	}
	data.Id = types.StringValue(typedID)
	var tunnelData FMTunnel
	var ok bool
	if scope == "ms" {
		ok, err = GetMSTunnelData(ctx, parentID, data.Id.ValueString(), data.Alias.ValueString(), &tunnelData, r.fmClient)
	} else {
		ok, err = getUMSTunnelData(ctx, parentID, data.Id.ValueString(), &tunnelData, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read tunnel after create", err.Error())
		return
	}
	if ok {
		updateOutTFStruct(&data, &tunnelData)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tunnelOutResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TunnelOutModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		resp.State.RemoveResource(ctx)
		return
	}
	var tunnelData FMTunnel
	var ok bool
	if scope == "ms" {
		ok, err = GetMSTunnelData(ctx, parentID, data.Id.ValueString(), data.Alias.ValueString(), &tunnelData, r.fmClient)
	} else {
		ok, err = getUMSTunnelData(ctx, parentID, data.Id.ValueString(), &tunnelData, r.fmClient)
	}
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read tunnel", err.Error())
		return
	}
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	updateOutTFStruct(&data, &tunnelData)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tunnelOutResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan TunnelOutModel
	var state TunnelOutModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.TrafficDirection = types.StringValue("out")
	fmTunnel := createFMTunnelFromOut(&plan)
	rawID, err := commonutils.UUIDFromTypedID(state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID", err.Error())
		return
	}
	fmTunnel.Id = rawID
	scope, parentID, err := getParentScope(state.MonitoringSessionId)
	if err != nil {
		resp.Diagnostics.AddError("Invalid scope", err.Error())
		return
	}
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "update", Tunnel: fmTunnel}}}
		_, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		_, err = tunnelUpdateEntities(ctx, parentID, "update", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to update tunnel", err.Error())
		return
	}
	plan.Id = state.Id
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tunnelOutResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TunnelOutModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rawID, err := commonutils.UUIDFromTypedID(data.Id.ValueString())
	if err != nil {
		return
	}
	fmTunnel := &FMTunnel{Id: rawID, Type: data.Type.ValueString()}
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		return
	}
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "delete", Tunnel: fmTunnel}}}
		_, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		_, err = tunnelUpdateEntities(ctx, parentID, "delete", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete tunnel", err.Error())
	}
}

func (r *tunnelInResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TunnelInModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.TrafficDirection = types.StringValue("in")
	fmTunnel := createFMTunnelFromIn(&data)
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		resp.Diagnostics.AddError("Invalid scope", err.Error())
		return
	}
	var id string
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "create", Tunnel: fmTunnel}}}
		id, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		id, err = tunnelUpdateEntities(ctx, parentID, "create", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to create tunnel", err.Error())
		return
	}
	typedID, err := commonutils.MakeTypedID(commonutils.ModuleTunnelIn, commonutils.Type(fmTunnel.Type), id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create typed ID", err.Error())
		return
	}
	data.Id = types.StringValue(typedID)
	var tunnelData FMTunnel
	var ok bool
	if scope == "ms" {
		ok, err = GetMSTunnelData(ctx, parentID, data.Id.ValueString(), data.Alias.ValueString(), &tunnelData, r.fmClient)
	} else {
		ok, err = getUMSTunnelData(ctx, parentID, data.Id.ValueString(), &tunnelData, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read tunnel after create", err.Error())
		return
	}
	if ok {
		updateInTFStruct(&data, &tunnelData)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tunnelInResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TunnelInModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		resp.State.RemoveResource(ctx)
		return
	}
	var tunnelData FMTunnel
	var ok bool
	if scope == "ms" {
		ok, err = GetMSTunnelData(ctx, parentID, data.Id.ValueString(), data.Alias.ValueString(), &tunnelData, r.fmClient)
	} else {
		ok, err = getUMSTunnelData(ctx, parentID, data.Id.ValueString(), &tunnelData, r.fmClient)
	}
	if err != nil {
		var fmErr *fmclient.FMErrors
		if errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read tunnel", err.Error())
		return
	}
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	updateInTFStruct(&data, &tunnelData)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tunnelInResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan TunnelInModel
	var state TunnelInModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.TrafficDirection = types.StringValue("in")
	fmTunnel := createFMTunnelFromIn(&plan)
	rawID, err := commonutils.UUIDFromTypedID(state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID", err.Error())
		return
	}
	fmTunnel.Id = rawID
	scope, parentID, err := getParentScope(state.MonitoringSessionId)
	if err != nil {
		resp.Diagnostics.AddError("Invalid scope", err.Error())
		return
	}
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "update", Tunnel: fmTunnel}}}
		_, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		_, err = tunnelUpdateEntities(ctx, parentID, "update", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to update tunnel", err.Error())
		return
	}
	plan.Id = state.Id
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tunnelInResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TunnelInModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rawID, err := commonutils.UUIDFromTypedID(data.Id.ValueString())
	if err != nil {
		return
	}
	fmTunnel := &FMTunnel{Id: rawID, Type: data.Type.ValueString()}
	scope, parentID, err := getParentScope(data.MonitoringSessionId)
	if err != nil {
		return
	}
	if scope == "ms" {
		updateReq := commonutils.UpdateReq{Requests: []commonutils.UpdateObject{{EntityType: "tunnel", Operation: "delete", Tunnel: fmTunnel}}}
		_, err = commonutils.UpdateMonSess(ctx, &updateReq, parentID, r.fmClient)
	} else {
		_, err = tunnelUpdateEntities(ctx, parentID, "delete", fmTunnel, r.fmClient)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete tunnel", err.Error())
	}
}
