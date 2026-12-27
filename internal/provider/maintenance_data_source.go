// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hornc-greedy/terraform-provider-netcup/internal/scp"
)

var (
	_ datasource.DataSource              = (*maintenanceDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*maintenanceDataSource)(nil)
)

const maintenanceDeprecation = "netcup removes the underlying SCP endpoint GET /api/v1/maintenance by 31.12.2026. " +
	"Without the endpoint, both attributes are empty and the provider warns. " +
	"This data source will be removed in the next major version."

type maintenanceDataSource struct {
	client *scp.Client
}

// NewMaintenanceDataSource is the data source factory.
func NewMaintenanceDataSource() datasource.DataSource {
	return &maintenanceDataSource{}
}

type maintenanceModel struct {
	StartAt  types.String `tfsdk:"start_at"`
	FinishAt types.String `tfsdk:"finish_at"`
}

func (d *maintenanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_maintenance"
}

func (d *maintenanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Scheduled SCP system maintenance window, if any (SCP REST API).\n\n" +
			"~> **Deprecated:** " + maintenanceDeprecation,
		DeprecationMessage: maintenanceDeprecation,
		Attributes: map[string]schema.Attribute{
			"start_at":  schema.StringAttribute{Computed: true, MarkdownDescription: "Maintenance start (empty if none scheduled)."},
			"finish_at": schema.StringAttribute{Computed: true, MarkdownDescription: "Maintenance finish (empty if none scheduled)."},
		},
	}
}

func (d *maintenanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	data := providerDataFrom(req.ProviderData, &resp.Diagnostics)
	if data == nil {
		return
	}
	d.client = requireSCP(data, &resp.Diagnostics)
}

func (d *maintenanceDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	m, err := d.client.GetMaintenance(ctx)
	if scp.IsNotFound(err) {
		resp.Diagnostics.AddWarning("netcup no longer reports maintenance windows",
			"The SCP endpoint GET /api/v1/maintenance is gone, so start_at and finish_at are empty even if a maintenance is scheduled. "+
				"Remove netcup_maintenance from the configuration.")
		// null would fail every configuration that uses the values in a string template.
		m = &scp.Maintenance{}
	} else if err != nil {
		resp.Diagnostics.AddError("Error reading maintenance", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, maintenanceModel{
		StartAt:  types.StringValue(m.StartAt),
		FinishAt: types.StringValue(m.FinishAt),
	})...)
}
