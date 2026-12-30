// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/hornc-greedy/terraform-provider-netcup/internal/mockapi"
)

var cloudDNSDomainPath = fmt.Sprintf("/v1/domain/%d/", mockapi.CloudDNSDomainID)

func snapshotValues() map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"server_id": tftypes.NewValue(tftypes.Number, mockapi.DefaultServerID),
		"name":      tftypes.NewValue(tftypes.String, "s"),
		"disk_name": tftypes.NewValue(tftypes.String, "vda"),
	}
}

func interfaceValues() map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"server_id": tftypes.NewValue(tftypes.Number, mockapi.DefaultServerID),
		"vlan_id":   tftypes.NewValue(tftypes.Number, 100),
		"driver":    tftypes.NewValue(tftypes.String, "VIRTIO"),
	}
}

func cloudDNSRecordValues(rdata string) map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"domain_id": tftypes.NewValue(tftypes.Number, mockapi.CloudDNSDomainID),
		"name":      tftypes.NewValue(tftypes.String, "lifecycle"),
		"type":      tftypes.NewValue(tftypes.String, "A"),
		"rdata":     tftypes.NewValue(tftypes.String, rdata),
		"ttl":       tftypes.NewValue(tftypes.Number, 300),
	}
}

func isoValues(t *testing.T) map[string]tftypes.Value {
	t.Helper()
	return map[string]tftypes.Value{
		"key":    tftypes.NewValue(tftypes.String, "disk.iso"),
		"source": tftypes.NewValue(tftypes.String, testMockObjectFile(t, "disk.iso", "content")),
	}
}

func TestCreateKeepsObjectAfterFailedRead(t *testing.T) {
	server := fmt.Sprintf("/api/v1/servers/%d", mockapi.DefaultServerID)
	tests := []struct {
		typeName string
		values   map[string]tftypes.Value
		failRead func(m *mockapi.Server)
	}{
		{"netcup_server_snapshot", snapshotValues(), func(m *mockapi.Server) {
			m.FailNext(http.MethodGet, server+"/snapshots/s", http.StatusForbidden, 1)
		}},
		{"netcup_server_interface", interfaceValues(), func(m *mockapi.Server) {
			m.FailNextPrefix(http.MethodGet, server+"/interfaces/", http.StatusForbidden)
		}},
		{"netcup_clouddns_record", cloudDNSRecordValues("192.0.2.1"), func(m *mockapi.Server) {
			m.FailNextPrefix(http.MethodGet, cloudDNSDomainPath, http.StatusForbidden)
		}},
		{"netcup_user_iso", isoValues(t), func(m *mockapi.Server) {
			m.FailNext(http.MethodGet, fmt.Sprintf("/api/v1/users/%d/isos", mockapi.UserID), http.StatusForbidden, 1)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.typeName, func(t *testing.T) {
			m := mockapi.New(t)
			r := newProtocolResource(t, m, tt.typeName)
			plan := r.plan(r.null(), tt.values)
			tt.failRead(m)
			state, errs := r.apply(plan)
			if errs == "" {
				t.Fatal("create with a failed read: got no error, want one")
			}
			if r.attributes(state) == nil {
				t.Fatalf("create with a failed read (%s): got no state, want the created object", errs)
			}
			if r.attributes(r.read(state)) == nil {
				t.Error("refresh after a failed read: the saved state does not match the created object")
			}
		})
	}
}

func TestDestroyAcceptsMissingObject(t *testing.T) {
	tests := map[string]map[string]tftypes.Value{
		"netcup_server_snapshot":  snapshotValues(),
		"netcup_server_interface": interfaceValues(),
		"netcup_clouddns_record":  cloudDNSRecordValues("192.0.2.1"),
		"netcup_ssh_key": {
			"name": tftypes.NewValue(tftypes.String, "k"),
			"key":  tftypes.NewValue(tftypes.String, testAccSSHPubKey),
		},
		"netcup_firewall_policy": {
			"name": tftypes.NewValue(tftypes.String, "p"),
		},
	}
	for typeName, values := range tests {
		t.Run(typeName, func(t *testing.T) {
			r := newProtocolResource(t, mockapi.New(t), typeName)
			state := r.create(values)
			if errs := r.destroy(state); errs != "" {
				t.Fatalf("destroy: %s", errs)
			}
			if errs := r.destroy(state); errs != "" {
				t.Errorf("destroy of a missing object: got %s, want no error", errs)
			}
		})
	}
}

// netcup answers a GET for an IP or a server of another account with 404. The
// specification does not say it.
func TestObjectOfLostServer(t *testing.T) {
	tests := []struct {
		typeName string
		values   map[string]tftypes.Value
		path     string
	}{
		{"netcup_reverse_dns", map[string]tftypes.Value{
			"ip":       tftypes.NewValue(tftypes.String, mockapi.DefaultIPv4),
			"hostname": tftypes.NewValue(tftypes.String, "mail.example.com"),
		}, "/api/v1/rdns/ipv4/" + mockapi.DefaultIPv4},
		{"netcup_server_iso", map[string]tftypes.Value{
			"server_id": tftypes.NewValue(tftypes.Number, mockapi.DefaultServerID),
			"iso_id":    tftypes.NewValue(tftypes.Number, 1),
		}, fmt.Sprintf("/api/v1/servers/%d/iso", mockapi.DefaultServerID)},
	}
	for _, tt := range tests {
		t.Run(tt.typeName+"/refresh", func(t *testing.T) {
			m := mockapi.New(t)
			r := newProtocolResource(t, m, tt.typeName)
			state := r.create(tt.values)
			m.FailNext(http.MethodGet, tt.path, http.StatusNotFound, 1)
			if r.attributes(r.read(state)) != nil {
				t.Error("refresh after a 404: the object is still in the state")
			}
		})
		t.Run(tt.typeName+"/destroy", func(t *testing.T) {
			m := mockapi.New(t)
			r := newProtocolResource(t, m, tt.typeName)
			state := r.create(tt.values)
			m.FailNext(http.MethodDelete, tt.path, http.StatusNotFound, 1)
			if errs := r.destroy(state); errs != "" {
				t.Errorf("destroy after a 404: got %s, want no error", errs)
			}
		})
	}
}

func TestServerFirewallDestroyAfterLostInterface(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_server_firewall")
	state := r.create(map[string]tftypes.Value{
		"server_id": tftypes.NewValue(tftypes.Number, mockapi.DefaultServerID),
		"mac":       tftypes.NewValue(tftypes.String, mockapi.DefaultMAC),
	})
	path := fmt.Sprintf("/api/v1/servers/%d/interfaces/%s/firewall", mockapi.DefaultServerID, mockapi.DefaultMAC)
	m.FailNext(http.MethodPut, path, http.StatusNotFound, 1)
	if errs := r.destroy(state); errs != "" {
		t.Errorf("destroy after a 404: got %s, want no error", errs)
	}
}

func TestCloudDNSRecordAfterDomainLeftCloudDNS(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	state := r.create(cloudDNSRecordValues("192.0.2.1"))
	m.LeaveCloudDNS()
	if errs := r.destroy(state); errs != "" {
		t.Errorf("destroy: got %s, want no error", errs)
	}
	if r.attributes(r.read(state)) != nil {
		t.Error("refresh: the record is still in the state")
	}
}

func TestCloudDNSRecordRefreshAfterMissingDomain(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	state := r.create(cloudDNSRecordValues("192.0.2.1"))
	m.FailNext(http.MethodGet, cloudDNSDomainPath+"dns/revision", http.StatusNotFound, 1)
	if r.attributes(r.read(state)) != nil {
		t.Error("refresh after a 404: the record is still in the state")
	}
}

func TestServerInterfaceDestroyReportsRejectedDelete(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_server_interface")
	state := r.create(interfaceValues())
	m.FailNextPrefix(http.MethodDelete, fmt.Sprintf("/api/v1/servers/%d/interfaces/", mockapi.DefaultServerID), http.StatusUnprocessableEntity)
	if errs := r.destroy(state); errs == "" {
		t.Error("destroy of an existing interface that netcup rejects: got no error, want one")
	}
}

func TestCloudDNSRecordDestroyReportsRejectedDelete(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	state := r.create(cloudDNSRecordValues("192.0.2.1"))
	m.FailNext(http.MethodPost, cloudDNSDomainPath+"changeset", http.StatusUnprocessableEntity, 1)
	if errs := r.destroy(state); errs == "" {
		t.Error("destroy of an existing record that netcup rejects: got no error, want one")
	}
}

func TestCloudDNSRecordDestroyReportsFailedDeleteAndRead(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	state := r.create(cloudDNSRecordValues("192.0.2.1"))
	m.FailNext(http.MethodPost, cloudDNSDomainPath+"changeset", http.StatusUnprocessableEntity, 1)
	m.FailNextPrefix(http.MethodGet, cloudDNSDomainPath, http.StatusForbidden)
	if errs := r.destroy(state); errs == "" {
		t.Error("destroy with a rejected delete and a failed read: got no error, want one")
	}
}

func TestCloudDNSRecordDestroyAfterNormalizedRData(t *testing.T) {
	m := mockapi.New(t)
	m.NormalizeRData()
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	state, errs := r.apply(r.plan(r.null(), cloudDNSRecordValues("192.0.2.1")))
	if errs == "" {
		t.Fatal("create of a record that netcup stores in another form: got no error, want one")
	}
	if errs := r.destroy(state); errs != "" {
		t.Errorf("destroy after the failed create: got %s, want no error", errs)
	}
}

// recordWithoutTTL is the state of an imported record that has no TTL at netcup.
func recordWithoutTTL(t *testing.T, r *protocolResource) *tfprotov6.DynamicValue {
	t.Helper()
	values := cloudDNSRecordValues("192.0.2.1")
	values["ttl"] = tftypes.NewValue(tftypes.Number, nil)
	return r.read(protocolObject(t, r.schema, values))
}

func TestCloudDNSRecordDestroyWithoutTTL(t *testing.T) {
	m := mockapi.New(t)
	m.AddRecordWithoutTTL("lifecycle", "A", "192.0.2.1")
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	if errs := r.destroy(recordWithoutTTL(t, r)); errs != "" {
		t.Errorf("destroy of a record without a TTL: got %s, want no error", errs)
	}
	if got := m.RecordRData("lifecycle", "A"); len(got) != 0 {
		t.Errorf("records after destroy = %q, want none", got)
	}
}

func TestCloudDNSRecordUpdateWithoutTTL(t *testing.T) {
	m := mockapi.New(t)
	m.AddRecordWithoutTTL("lifecycle", "A", "192.0.2.1")
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	if _, errs := r.apply(r.plan(recordWithoutTTL(t, r), cloudDNSRecordValues("192.0.2.2"))); errs != "" {
		t.Errorf("update of a record without a TTL: got %s, want no error", errs)
	}
	if got := m.RecordRData("lifecycle", "A"); len(got) != 1 || got[0] != "192.0.2.2" {
		t.Errorf("records after update = %q, want only 192.0.2.2", got)
	}
}

// timeoutsValue is a timeouts attribute with the same limit for create and
// delete.
func timeoutsValue(limit string) tftypes.Value {
	return tftypes.NewValue(
		tftypes.Object{AttributeTypes: map[string]tftypes.Type{"create": tftypes.String, "delete": tftypes.String}},
		map[string]tftypes.Value{
			"create": tftypes.NewValue(tftypes.String, limit),
			"delete": tftypes.NewValue(tftypes.String, limit),
		},
	)
}

func TestSnapshotCreateKeepsSnapshotAfterTimeout(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_server_snapshot")
	values := snapshotValues()
	values["timeouts"] = timeoutsValue("1s")
	m.HoldTasks()
	state, errs := r.apply(r.plan(r.null(), values))
	if errs == "" {
		t.Fatal("create with a task that does not end in time: got no error, want one")
	}
	if r.attributes(state) == nil {
		t.Fatalf("create with a task that does not end in time (%s): got no state, want the snapshot", errs)
	}
	if r.attributes(r.read(state)) == nil {
		t.Error("refresh after the timeout: the saved state does not match the created snapshot")
	}
}

func TestSnapshotCreateKeepsNoStateAfterRejection(t *testing.T) {
	m := mockapi.New(t)
	m.AddSnapshot("s")
	r := newProtocolResource(t, m, "netcup_server_snapshot")
	state, errs := r.apply(r.plan(r.null(), snapshotValues()))
	if errs == "" {
		t.Fatal("create of a snapshot whose name is taken: got no error, want one")
	}
	if r.attributes(state) != nil {
		t.Error("create of a snapshot whose name is taken: got the snapshot of someone else in the state, want none")
	}
}

func rescueSystemValues() map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"server_id": tftypes.NewValue(tftypes.Number, mockapi.DefaultServerID),
		"timeouts":  timeoutsValue("1s"),
	}
}

func TestRescueSystemStartsServerAfterTimeout(t *testing.T) {
	const start = `{"state":"ON"}`

	t.Run("create", func(t *testing.T) {
		m := mockapi.New(t)
		r := newProtocolResource(t, m, "netcup_server_rescue_system")
		m.HoldTasksNamed("ServerActivateRescueSystem")
		if _, errs := r.apply(r.plan(r.null(), rescueSystemValues())); errs == "" {
			t.Fatal("create with a task that does not end in time: got no error, want one")
		}
		if got := m.PatchBodies(); got[len(got)-1] != start {
			t.Errorf("server changes = %q, want %s last", got, start)
		}
	})

	t.Run("destroy", func(t *testing.T) {
		m := mockapi.New(t)
		r := newProtocolResource(t, m, "netcup_server_rescue_system")
		state := r.create(rescueSystemValues())
		created := len(m.PatchBodies())
		m.HoldTasksNamed("ServerDeactivateRescueSystem")
		if errs := r.destroy(state); errs == "" {
			t.Fatal("destroy with a task that does not end in time: got no error, want one")
		}
		if got := m.PatchBodies()[created:]; len(got) != 1 || got[0] != start {
			t.Errorf("server changes during destroy = %q, want only %s", got, start)
		}
	})
}

func TestRescueSystemDestroyLeavesServerAloneAfterRejection(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_server_rescue_system")
	state := r.create(rescueSystemValues())
	created := len(m.PatchBodies())
	m.FailNext(http.MethodDelete, fmt.Sprintf("/api/v1/servers/%d/rescuesystem", mockapi.DefaultServerID), http.StatusForbidden, 1)
	if errs := r.destroy(state); errs == "" {
		t.Fatal("destroy that netcup rejects: got no error, want one")
	}
	if got := m.PatchBodies()[created:]; len(got) != 0 {
		t.Errorf("server changes during a rejected destroy = %q, want none", got)
	}
}

func TestCloudDNSRecordUpdateKeepsRecordAfterFailedRead(t *testing.T) {
	m := mockapi.New(t)
	r := newProtocolResource(t, m, "netcup_clouddns_record")
	plan := r.plan(r.create(cloudDNSRecordValues("192.0.2.1")), cloudDNSRecordValues("192.0.2.2"))
	m.FailNextPrefix(http.MethodGet, cloudDNSDomainPath, http.StatusForbidden)
	state, errs := r.apply(plan)
	if errs == "" {
		t.Fatal("update with a failed read: got no error, want one")
	}
	if r.attributes(r.read(state)) == nil {
		t.Error("refresh after a failed read: the saved state does not match the updated record")
	}
}
