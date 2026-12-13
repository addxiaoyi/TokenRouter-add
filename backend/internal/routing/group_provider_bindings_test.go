package routing

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	infraerrors "github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// group_provider_bindings_test.go checks landed-group billing validation in
// group administration. The copy fixture supplies stored groups and
// bindings, so enabling routing-only and assigning billing groups can be
// exercised without a database; rejected operations must leave the stored
// group and bindings untouched.

// landedBillingFixture builds administration over one entry group, one
// ordinary billing group, and one routing-only group, with the entry
// group's bindings supplied by the caller.
func landedBillingFixture(bindings []GroupProviderBinding) (*groupProviderCopyRepoStub, *GroupAdmin, *Group) {
	entry := &Group{ID: 11, Name: "auto", Status: StatusActive, RateMultiplier: 1}
	billing := &Group{ID: 12, Name: "paid", Status: StatusActive, RateMultiplier: 0.5}
	routingOnly := &Group{ID: 13, Name: "router", Status: StatusActive, RateMultiplier: 1, RoutingOnly: true}
	repo := &groupProviderCopyRepoStub{
		groupRepoStubForAdmin: &groupRepoStubForAdmin{},
		groupsByID:            map[int64]*Group{entry.ID: entry, billing.ID: billing, routingOnly.ID: routingOnly},
		bindings:              bindings,
	}
	svc := &GroupAdmin{groupRepo: repo, options: GroupAdminOptions{Mutate: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }}}
	return repo, svc, entry
}

// landedBillingPtr allocates a billing group ID for binding fixtures.
func landedBillingPtr(id int64) *int64 { return &id }

// TestUpdateGroupRoutingOnlyRequiresBillingGroups enables routing-only on
// a group with one assigned and one unset binding. The update must fail
// with a 400 naming the unset provider and must not persist the group.
func TestUpdateGroupRoutingOnlyRequiresBillingGroups(t *testing.T) {
	repo, svc, entry := landedBillingFixture([]GroupProviderBinding{
		{ProviderID: 21, ProviderName: "assigned", BillingGroupID: landedBillingPtr(12)},
		{ProviderID: 22, ProviderName: "unset-provider"},
	})
	enable := true

	_, err := svc.UpdateGroup(context.Background(), entry.ID, &UpdateGroupInput{RoutingOnly: &enable})

	require.Error(t, err)
	require.Equal(t, infraerrors.Category(400), infraerrors.CategoryOf(err))
	require.Equal(t, "ROUTING_ONLY_BINDINGS_UNSET", infraerrors.Reason(err))
	require.Contains(t, err.Error(), "22 (unset-provider)")
	require.NotContains(t, err.Error(), "21 (assigned)")
	require.Nil(t, repo.updated)
}

// TestUpdateGroupRoutingOnlyWithAssignedBindings enables routing-only when
// every binding names a valid billing group. The update persists and the
// returned group carries the flag.
func TestUpdateGroupRoutingOnlyWithAssignedBindings(t *testing.T) {
	repo, svc, entry := landedBillingFixture([]GroupProviderBinding{
		{ProviderID: 21, ProviderName: "assigned", BillingGroupID: landedBillingPtr(12)},
	})
	enable := true

	updated, err := svc.UpdateGroup(context.Background(), entry.ID, &UpdateGroupInput{RoutingOnly: &enable})

	require.NoError(t, err)
	require.True(t, updated.RoutingOnly)
	require.Same(t, entry, repo.updated)
}

// TestUpdateGroupRoutingOnlyRejectsReferencedBillingGroup enables
// routing-only on a group that other bindings price from. The update must
// fail before persisting, even when its own bindings are fully assigned.
func TestUpdateGroupRoutingOnlyRejectsReferencedBillingGroup(t *testing.T) {
	repo, svc, entry := landedBillingFixture([]GroupProviderBinding{
		{ProviderID: 21, ProviderName: "assigned", BillingGroupID: landedBillingPtr(12)},
	})
	repo.billingRefCount = 3
	enable := true

	_, err := svc.UpdateGroup(context.Background(), entry.ID, &UpdateGroupInput{RoutingOnly: &enable})

	require.Error(t, err)
	require.Equal(t, infraerrors.Category(400), infraerrors.CategoryOf(err))
	require.Equal(t, "GROUP_IS_BILLING_GROUP", infraerrors.Reason(err))
	require.Nil(t, repo.updated)
}

// TestCreateGroupRoutingOnlyRejectsCopiedProviders creates a routing-only
// group copying providers from another group. Copied bindings carry no
// billing group, so creation must fail naming the copied provider IDs.
func TestCreateGroupRoutingOnlyRejectsCopiedProviders(t *testing.T) {
	repo, svc, _ := landedBillingFixture(nil)
	repo.sourceProviderIDs = []int64{31, 32}

	_, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
		Name:                      "new-router",
		RateMultiplier:            1,
		RoutingOnly:               true,
		CopyProvidersFromGroupIDs: []int64{12},
	})

	require.Error(t, err)
	require.Equal(t, infraerrors.Category(400), infraerrors.CategoryOf(err))
	require.Contains(t, err.Error(), "31, 32")
	require.Nil(t, repo.created)
}

// TestUpdateGroupProviderBindingsValidation rejects assignments naming an
// unbound provider, the group itself, a missing group, and a routing-only
// group. Each rejection is a 400 and writes nothing.
func TestUpdateGroupProviderBindingsValidation(t *testing.T) {
	cases := []struct {
		name   string
		update GroupProviderBindingUpdate
		reason string
	}{
		{"unbound provider", GroupProviderBindingUpdate{ProviderID: 99, BillingGroupID: landedBillingPtr(12)}, "UNKNOWN_PROVIDER_BINDING"},
		{"self target", GroupProviderBindingUpdate{ProviderID: 21, BillingGroupID: landedBillingPtr(11)}, "INVALID_BILLING_GROUP"},
		{"missing target", GroupProviderBindingUpdate{ProviderID: 21, BillingGroupID: landedBillingPtr(404)}, "INVALID_BILLING_GROUP"},
		{"routing-only target", GroupProviderBindingUpdate{ProviderID: 21, BillingGroupID: landedBillingPtr(13)}, "INVALID_BILLING_GROUP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, svc, entry := landedBillingFixture([]GroupProviderBinding{{ProviderID: 21, ProviderName: "bound"}})

			_, err := svc.UpdateGroupProviderBindings(context.Background(), entry.ID, []GroupProviderBindingUpdate{tc.update})

			require.Error(t, err)
			require.Equal(t, infraerrors.Category(400), infraerrors.CategoryOf(err))
			require.Equal(t, tc.reason, infraerrors.Reason(err))
			require.Nil(t, repo.bindingUpdates)
			require.Nil(t, repo.bindings[0].BillingGroupID)
		})
	}
}

// TestUpdateGroupProviderBindingsAppliesAssignments assigns one binding a
// billing group and clears another on an ordinary group. The returned list
// reflects both writes in provider order.
func TestUpdateGroupProviderBindingsAppliesAssignments(t *testing.T) {
	_, svc, entry := landedBillingFixture([]GroupProviderBinding{
		{ProviderID: 21, ProviderName: "first"},
		{ProviderID: 22, ProviderName: "second", BillingGroupID: landedBillingPtr(12)},
	})

	bindings, err := svc.UpdateGroupProviderBindings(context.Background(), entry.ID, []GroupProviderBindingUpdate{
		{ProviderID: 21, BillingGroupID: landedBillingPtr(12)},
		{ProviderID: 22, BillingGroupID: nil},
	})

	require.NoError(t, err)
	require.Len(t, bindings, 2)
	require.NotNil(t, bindings[0].BillingGroupID)
	require.Equal(t, int64(12), *bindings[0].BillingGroupID)
	require.Nil(t, bindings[1].BillingGroupID)
}

// TestUpdateGroupProviderBindingsClearWhileRoutingOnly clears a binding's
// billing group on a routing-only group. The clear must be rejected so
// landed requests keep their price source.
func TestUpdateGroupProviderBindingsClearWhileRoutingOnly(t *testing.T) {
	repo, svc, _ := landedBillingFixture([]GroupProviderBinding{
		{ProviderID: 21, ProviderName: "bound", BillingGroupID: landedBillingPtr(12)},
	})

	_, err := svc.UpdateGroupProviderBindings(context.Background(), 13, []GroupProviderBindingUpdate{
		{ProviderID: 21, BillingGroupID: nil},
	})

	require.Error(t, err)
	require.Equal(t, infraerrors.Category(400), infraerrors.CategoryOf(err))
	require.Nil(t, repo.bindingUpdates)
}

// TestListGroupProviderBindingsMissingGroup lists bindings for a group
// that does not exist. The lookup error surfaces unchanged.
func TestListGroupProviderBindingsMissingGroup(t *testing.T) {
	_, svc, _ := landedBillingFixture(nil)

	_, err := svc.ListGroupProviderBindings(context.Background(), 404)

	require.ErrorIs(t, err, ErrGroupNotFound)
}
