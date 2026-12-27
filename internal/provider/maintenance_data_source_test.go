// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hornc-greedy/terraform-provider-netcup/internal/mockapi"
	"github.com/hornc-greedy/terraform-provider-netcup/internal/scp"
)

func readMaintenance(t *testing.T, m *mockapi.Server) datasource.ReadResponse {
	t.Helper()
	ctx := context.Background()
	d := &maintenanceDataSource{client: scp.NewForServer(m.URL, mockapi.RefreshToken)}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{}, &resp)
	return resp
}

func TestMaintenanceIsEmptyWithoutEndpoint(t *testing.T) {
	m := mockapi.New(t)
	m.FailNext(http.MethodGet, "/api/v1/maintenance", http.StatusNotFound, 1)
	resp := readMaintenance(t, m)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read after status 404: got errors %v, want none", resp.Diagnostics)
	}
	if n := resp.Diagnostics.WarningsCount(); n != 1 {
		t.Errorf("Read after status 404: got %d warnings, want 1", n)
	}
	var got maintenanceModel
	if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
		t.Fatalf("State.Get: %v", diags)
	}
	want := maintenanceModel{StartAt: types.StringValue(""), FinishAt: types.StringValue("")}
	if got != want {
		t.Errorf("Read after status 404: got %+v, want %+v", got, want)
	}
}

func TestMaintenanceReportsOtherErrors(t *testing.T) {
	m := mockapi.New(t)
	m.FailNext(http.MethodGet, "/api/v1/maintenance", http.StatusForbidden, 1)
	if resp := readMaintenance(t, m); !resp.Diagnostics.HasError() {
		t.Error("Read after status 403: got no error, want one")
	}
}
