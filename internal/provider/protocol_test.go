// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/hornc-greedy/terraform-provider-netcup/internal/mockapi"
)

// protocolResource runs one resource type through the plugin protocol without a
// Terraform binary, so a test can act between plan and apply.
type protocolResource struct {
	t        *testing.T
	server   tfprotov6.ProviderServer
	typeName string
	schema   *tfprotov6.Schema
}

func newProtocolResource(t *testing.T, m *mockapi.Server, typeName string) *protocolResource {
	t.Helper()
	ctx := context.Background()
	server := providerserver.NewProtocol6(New("test")())()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %v", err)
	}
	config := protocolObject(t, schemas.Provider, map[string]tftypes.Value{
		"scp_refresh_token": tftypes.NewValue(tftypes.String, mockapi.RefreshToken),
		"scp_base_url":      tftypes.NewValue(tftypes.String, m.URL),
		"clouddns_api_key":  tftypes.NewValue(tftypes.String, mockapi.APIKey),
		"clouddns_base_url": tftypes.NewValue(tftypes.String, m.URL),
	})
	resp, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: config})
	if err != nil {
		t.Fatalf("ConfigureProvider: %v", err)
	}
	if text := protocolErrors(resp.Diagnostics); text != "" {
		t.Fatalf("ConfigureProvider: %s", text)
	}
	return &protocolResource{t: t, server: server, typeName: typeName, schema: schemas.ResourceSchemas[typeName]}
}

// protocolObject encodes an object with null for every attribute not in values.
func protocolObject(t *testing.T, schema *tfprotov6.Schema, values map[string]tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	object, ok := schema.ValueType().(tftypes.Object)
	if !ok {
		t.Fatalf("schema type = %s, want an object", schema.ValueType())
	}
	all := make(map[string]tftypes.Value, len(object.AttributeTypes))
	for name, attributeType := range object.AttributeTypes {
		all[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range values {
		all[name] = value
	}
	encoded, err := tfprotov6.NewDynamicValue(object, tftypes.NewValue(object, all))
	if err != nil {
		t.Fatalf("encode %v: %v", values, err)
	}
	return &encoded
}

// protocolErrors joins the errors among the diagnostics. It returns "" without
// one.
func protocolErrors(diagnostics []*tfprotov6.Diagnostic) string {
	var text string
	for _, d := range diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			text += d.Summary + ": " + d.Detail + "\n"
		}
	}
	return text
}

// null returns the state of a resource that does not exist.
func (r *protocolResource) null() *tfprotov6.DynamicValue {
	r.t.Helper()
	encoded, err := tfprotov6.NewDynamicValue(r.schema.ValueType(), tftypes.NewValue(r.schema.ValueType(), nil))
	if err != nil {
		r.t.Fatalf("encode null state of %s: %v", r.typeName, err)
	}
	return &encoded
}

// attributes decodes a state. It returns nil if the resource does not exist.
func (r *protocolResource) attributes(state *tfprotov6.DynamicValue) map[string]tftypes.Value {
	r.t.Helper()
	value, err := state.Unmarshal(r.schema.ValueType())
	if err != nil {
		r.t.Fatalf("decode state of %s: %v", r.typeName, err)
	}
	if value.IsNull() {
		return nil
	}
	var out map[string]tftypes.Value
	if err := value.As(&out); err != nil {
		r.t.Fatalf("decode state of %s: %v", r.typeName, err)
	}
	return out
}

// protocolPlan is a planned change with everything its apply needs.
type protocolPlan struct {
	*tfprotov6.PlanResourceChangeResponse
	prior, config *tfprotov6.DynamicValue
}

// plan proposes the prior state for computed attributes without a value, as
// Terraform does.
func (r *protocolResource) plan(prior *tfprotov6.DynamicValue, values map[string]tftypes.Value) protocolPlan {
	r.t.Helper()
	proposed := map[string]tftypes.Value{}
	state := r.attributes(prior)
	for _, attribute := range r.schema.Block.Attributes {
		if value, ok := state[attribute.Name]; ok && attribute.Computed {
			proposed[attribute.Name] = value
		}
	}
	for name, value := range values {
		proposed[name] = value
	}
	config := protocolObject(r.t, r.schema, values)
	resp, err := r.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName:         r.typeName,
		PriorState:       prior,
		ProposedNewState: protocolObject(r.t, r.schema, proposed),
		Config:           config,
	})
	if err != nil {
		r.t.Fatalf("PlanResourceChange of %s: %v", r.typeName, err)
	}
	if text := protocolErrors(resp.Diagnostics); text != "" {
		r.t.Fatalf("PlanResourceChange of %s: %s", r.typeName, text)
	}
	return protocolPlan{PlanResourceChangeResponse: resp, prior: prior, config: config}
}

// apply returns the new state and the errors, which a test may expect.
func (r *protocolResource) apply(plan protocolPlan) (*tfprotov6.DynamicValue, string) {
	r.t.Helper()
	resp, err := r.server.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName:       r.typeName,
		PriorState:     plan.prior,
		PlannedState:   plan.PlannedState,
		Config:         plan.config,
		PlannedPrivate: plan.PlannedPrivate,
	})
	if err != nil {
		r.t.Fatalf("ApplyResourceChange of %s: %v", r.typeName, err)
	}
	return resp.NewState, protocolErrors(resp.Diagnostics)
}

// read refreshes a state, which must succeed.
func (r *protocolResource) read(state *tfprotov6.DynamicValue) *tfprotov6.DynamicValue {
	r.t.Helper()
	resp, err := r.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{TypeName: r.typeName, CurrentState: state})
	if err != nil {
		r.t.Fatalf("ReadResource of %s: %v", r.typeName, err)
	}
	if text := protocolErrors(resp.Diagnostics); text != "" {
		r.t.Fatalf("ReadResource of %s: %s", r.typeName, text)
	}
	return resp.NewState
}

// destroy returns the errors, which a test may expect.
func (r *protocolResource) destroy(state *tfprotov6.DynamicValue) string {
	r.t.Helper()
	_, errs := r.apply(protocolPlan{
		PlanResourceChangeResponse: &tfprotov6.PlanResourceChangeResponse{PlannedState: r.null()},
		prior:                      state,
		config:                     r.null(),
	})
	return errs
}

// create plans and applies a new resource, which must succeed.
func (r *protocolResource) create(values map[string]tftypes.Value) *tfprotov6.DynamicValue {
	r.t.Helper()
	state, errs := r.apply(r.plan(r.null(), values))
	if errs != "" {
		r.t.Fatalf("create %s: %s", r.typeName, errs)
	}
	return state
}
