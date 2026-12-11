package codec

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TokenFlux/TokenRouter/internal/provider"
	"github.com/TokenFlux/TokenRouter/internal/routing/accessview"
)

// Stored provider JSON carries credentials that the public Record encoder
// redacts, and group relations retain compatibility members and collection
// shape. These fixtures check full round trips, empty membership arrays and
// an existing nested group record.

// TestProviderWirePreservesHistoricalFields encodes a credential-bearing
// record with empty memberships and a hydrated group. It checks stored
// secrets, null compatibility fields, restored collection shape and public
// JSON redaction.
func TestProviderWirePreservesHistoricalFields(t *testing.T) {
	value := &provider.Record{ID: 1, Credentials: map[string]any{"access_token": "fixture-only"}, Extra: map[string]any{"counter": float64(3)}, Groups: []*accessview.GroupConfig{{ID: 7, AllowedProtocols: nil}}, ProviderGroups: []provider.GroupMembership{}}
	raw, err := MarshalProviderRecord(value)
	require.NoError(t, err)
	var stored map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &stored))
	require.JSONEq(t, `{"access_token":"fixture-only"}`, string(stored["Credentials"]))
	require.Equal(t, "[]", string(stored["ProviderGroups"]))
	var groups []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(stored["Groups"], &groups))
	require.Equal(t, "null", string(groups[0]["ProviderGroups"]))
	require.Equal(t, "null", string(groups[0]["AllowedProtocols"]))
	decoded, err := UnmarshalProviderRecord(raw)
	require.NoError(t, err)
	require.Equal(t, value.Credentials, decoded.Credentials)
	require.NotNil(t, decoded.ProviderGroups)
	require.Empty(t, decoded.ProviderGroups)
	require.Equal(t, value.Groups, decoded.Groups)
	// Compare storage with the public Record encoder because execution
	// credentials need persisted cache bytes while public API JSON must redact
	// this fixture secret.
	public, err := json.Marshal(value)
	require.NoError(t, err)
	require.NotContains(t, string(public), "fixture-only")
}

// TestProviderWireReadsExistingNestedGroup decodes a fixed nested membership
// payload with an empty protocol array. It checks retained group data and the
// compatibility ProviderGroups:null member after re-encoding.
func TestProviderWireReadsExistingNestedGroup(t *testing.T) {
	raw := []byte(`{"ID":1,"Credentials":{"api_key":"fixture-only"},"Groups":null,"ProviderGroups":[{"ProviderID":1,"GroupID":7,"Provider":null,"Group":{"ID":7,"Name":"historical","ProviderGroups":null,"AllowedProtocols":[]}}]}`)
	decoded, err := UnmarshalProviderRecord(raw)
	require.NoError(t, err)
	require.Nil(t, decoded.Groups)
	require.Len(t, decoded.ProviderGroups, 1)
	require.Equal(t, "historical", decoded.ProviderGroups[0].Group.Name)
	require.NotNil(t, decoded.ProviderGroups[0].Group.AllowedProtocols)
	again, err := MarshalProviderRecord(decoded)
	require.NoError(t, err)
	var stored map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(again, &stored))
	require.Contains(t, string(stored["ProviderGroups"]), `"ProviderGroups":null`)
}

// TestProviderWirePreservesMembershipBillingGroup round-trips a membership
// carrying a landed billing group and its rate multiplier, and decodes a
// historical payload without those fields. Assigned bindings must retain
// both values through scheduler storage, while historical bindings decode
// unset so entry-group billing applies.
func TestProviderWirePreservesMembershipBillingGroup(t *testing.T) {
	billingGroupID := int64(12)
	value := &provider.Record{ID: 1, ProviderGroups: []provider.GroupMembership{
		{ProviderID: 1, GroupID: 11, BillingGroupID: &billingGroupID, BillingGroupRateMultiplier: 0.5},
		{ProviderID: 1, GroupID: 13},
	}}
	raw, err := MarshalProviderRecord(value)
	require.NoError(t, err)
	decoded, err := UnmarshalProviderRecord(raw)
	require.NoError(t, err)
	require.Len(t, decoded.ProviderGroups, 2)
	require.NotNil(t, decoded.ProviderGroups[0].BillingGroupID)
	require.Equal(t, int64(12), *decoded.ProviderGroups[0].BillingGroupID)
	require.Equal(t, 0.5, decoded.ProviderGroups[0].BillingGroupRateMultiplier)
	require.Nil(t, decoded.ProviderGroups[1].BillingGroupID)
	require.Zero(t, decoded.ProviderGroups[1].BillingGroupRateMultiplier)

	historical, err := UnmarshalProviderRecord([]byte(`{"ID":1,"ProviderGroups":[{"ProviderID":1,"GroupID":11,"Provider":null,"Group":null}]}`))
	require.NoError(t, err)
	require.Len(t, historical.ProviderGroups, 1)
	require.Nil(t, historical.ProviderGroups[0].BillingGroupID)
	require.Zero(t, historical.ProviderGroups[0].BillingGroupRateMultiplier)
}

// TestFilterSchedulerProviderGroupsPreservesBillingGroup filters
// memberships for a scheduler snapshot. Surviving entries must keep their
// landed billing group and rate, with the ID pointer detached from the
// source record.
func TestFilterSchedulerProviderGroupsPreservesBillingGroup(t *testing.T) {
	billingGroupID := int64(12)
	filtered := filterSchedulerProviderGroups([]provider.GroupMembership{
		{ProviderID: 1, GroupID: 11, BillingGroupID: &billingGroupID, BillingGroupRateMultiplier: 0.5},
		{ProviderID: 1, GroupID: 0, BillingGroupID: &billingGroupID},
	})
	require.Len(t, filtered, 1)
	require.NotNil(t, filtered[0].BillingGroupID)
	require.Equal(t, int64(12), *filtered[0].BillingGroupID)
	require.Equal(t, 0.5, filtered[0].BillingGroupRateMultiplier)
	*filtered[0].BillingGroupID = 99
	require.Equal(t, int64(12), billingGroupID)
}
