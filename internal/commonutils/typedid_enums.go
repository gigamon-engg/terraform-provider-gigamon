//  Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.
//
//  Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)
//
//  This program is free software: you can redistribute it and/or modify
//  it under the terms of the GNU General Public License as published by
//  the Free Software Foundation, version 3 of the License.
//
//  This program is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of
//  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
//  GNU General Public License for more details.
//
//  You should have received a copy of the GNU General Public License
//  along with this program. If not, see <https://www.gnu.org/licenses/>

package commonutils

// Modules
const (
	ModuleMonitoringDomain        Module = "monitoringDomain"
	ModuleConnection              Module = "connection"
	ModuleAWSCredential           Module = "awsCredential"
	ModuleAzureCredential         Module = "azureCredential"
	ModuleMonitoringSess          Module = "monitoringSession"
	ModuleUnifiedMonitoringSess   Module = "unifiedMonitoringSession"
	ModuleInlineVSeriesDeployment Module = "inlineVSeriesDeployment"
	ModuleMap                     Module = "map"
	ModuleApp                     Module = "app"
	ModuleTunnelIn                Module = "tunnelIn"
	ModuleTunnelOut               Module = "tunnelOut"
	ModuleFabric                  Module = "fabric"
	ModuleNodeGroupConfig         Module = "nodeGroupConfig"
	ModuleRawEndpoint             Module = "rawEndpoint"
	ModuleEndpointIfaceMapping    Module = "endpointIfaceMapping"
)

// Cloud Platforms Types
const (
	// Internal FM APIs for Third Party Orchestration still refer anyCloud
	TypeThirdPartyOrchestration Type = "anyCloud"
	TypeVMWareESXi              Type = "vmwareEsxi"
	TypeAWS                     Type = "aws"
	TypeAzure                   Type = "azure"
	TypeOpenStack               Type = "openstack"
)

// Map Types
const (
	TypeTrafficMap          Type = "trafficMap"
	TypeInclusionMap        Type = "inclusionMap"
	TypeExclusionMap        Type = "exclusionMap"
	TypeEsxiVMWareSelection Type = "esxiVmwareSelection"
)

// App Types
const (
	TypeDedup           Type = "dedup"
	TypeMasking         Type = "masking"
	TypeSlicing         Type = "slicing"
	TypeHeaderStripping Type = "headerStripping"
	TypeLoadBalancing   Type = "loadBalancing"
	TypeAmi             Type = "ami"
	TypeAmx             Type = "amx"
	TypeAppViz          Type = "appviz"
	TypeUMSAppViz       Type = "umsAppviz"
	Type5GCloud         Type = "5GCloud"
	Type5GEvp           Type = "5GEvp"
	Type5GSBI           Type = "5GSBI"
	TypePCapNG          Type = "PCapNG"
	TypeGVHTTP2         Type = "GVHTTP2"
)

// Tunnel Types
const (
	TypeVxLAN     Type = "vxlan"
	TypeL2GRE     Type = "l2gre"
	TypeGeneve    Type = "geneve"
	TypeErspan    Type = "erspan"
	TypeTlsPcapng Type = "tlspcapng"
	TypeUdpTunnel Type = "udp"
)

// Raw Endpoint Types
const (
	TypeRawEndpoint Type = "raw"
)

const (
	TypeEndpointIfaceMapping Type = "mapping"
)
