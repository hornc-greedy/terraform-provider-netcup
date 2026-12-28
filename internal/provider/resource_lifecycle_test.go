// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"testing"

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
