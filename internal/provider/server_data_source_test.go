// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/hornc-greedy/terraform-provider-netcup/internal/mockapi"
	"github.com/hornc-greedy/terraform-provider-netcup/internal/scp"
)

func TestServerLiveInfoInterfaces(t *testing.T) {
	ctx := context.Background()
	m := mockapi.New(t)
	client := scp.NewForServer(m.URL, mockapi.RefreshToken)
	const vlanID = 100
	vlanMAC, err := client.CreateInterface(ctx, mockapi.DefaultServerID, vlanID, "VIRTIO")
	if err != nil {
		t.Fatalf("CreateInterface: %v", err)
	}
	d := &serverDataSource{client: client}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
	if diags := state.SetAttribute(ctx, path.Root("id"), int64(mockapi.DefaultServerID)); diags.HasError() {
		t.Fatalf("set id: %v", diags)
	}

	resp := datasource.ReadResponse{State: state}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config(state)}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", resp.Diagnostics)
	}

	var got []serverLiveInterface
	interfaces := path.Root("server_live_info").AtName("interfaces")
	if diags := resp.State.GetAttribute(ctx, interfaces, &got); diags.HasError() {
		t.Fatalf("get %s: %v", interfaces, diags)
	}
	want := []serverLiveInterface{{
		Mac:                    types.StringValue(mockapi.DefaultMAC),
		Driver:                 types.StringValue("VIRTIO"),
		MTU:                    types.Int64Value(1500),
		SpeedInMBits:           types.Int64Value(2500),
		RxMonthlyInMiB:         types.Int64Value(2048),
		TxMonthlyInMiB:         types.Int64Value(1024),
		IPv4Addresses:          []string{mockapi.DefaultIPv4},
		IPv6LinkLocalAddresses: []string{"fe80::1"},
		IPv6NetworkPrefixes:    []string{"2001:db8::/64"},
		TrafficThrottled:       types.BoolValue(false),
		VlanInterface:          types.BoolValue(false),
		VlanID:                 types.Int64Null(),
	}, {
		Mac:                    types.StringValue(vlanMAC),
		Driver:                 types.StringValue("VIRTIO"),
		MTU:                    types.Int64Value(1500),
		SpeedInMBits:           types.Int64Value(2500),
		RxMonthlyInMiB:         types.Int64Value(2048),
		TxMonthlyInMiB:         types.Int64Value(1024),
		IPv4Addresses:          []string{},
		IPv6LinkLocalAddresses: []string{},
		IPv6NetworkPrefixes:    []string{},
		TrafficThrottled:       types.BoolValue(false),
		VlanInterface:          types.BoolValue(true),
		VlanID:                 types.Int64Value(vlanID),
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\ngot  %+v\nwant %+v", interfaces, got, want)
	}
}
