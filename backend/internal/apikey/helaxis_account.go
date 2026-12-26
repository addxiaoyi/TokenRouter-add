package apikey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/billing"
)

// helaxis_account.go provisions device-specific account credentials and loads
// their current personal permissions. Each completed device exchange creates
// its own revocable credential, with an absent expiry and dynamic group/model
// prefixes. The ordinary Key service retains credential storage and billing.
//
// Authentication reloads both the credential and its owner before rebuilding
// bindings. Cached group grants therefore cannot outlive a permission change,
// disabled account, or deleted device credential. Website management projects
// public grant metadata separately from secrets and validates ownership before
// deletion. Concurrent device exchanges produce independently revocable grants
// instead of sharing one account secret across installations.

// HelAxisAccountKeyStore enumerates all current grants for website management.
type HelAxisAccountKeyStore interface {
	// ListHelAxisAccountKeys returns every nondeleted personal account grant for
	// this owner. Management callers project metadata before returning HTTP data,
	// and keep stored credential values inside the service boundary.
	ListHelAxisAccountKeys(context.Context, int64) ([]APIKey, error)
}

// HelAxisAccountUserStore reads the signed-in owner for browser-safe quota views.
type HelAxisAccountUserStore interface {
	GetByID(context.Context, int64) (*User, error)
}

// HelAxisAccountGrant contains browser-safe metadata for one desktop installation.
type HelAxisAccountGrant struct {
	ID         int64      `json:"id"`           // revocable grant identifier
	Name       string     `json:"name"`         // persisted device label
	Status     string     `json:"status"`       // active or disabled state
	CreatedAt  time.Time  `json:"created_at"`   // server creation timestamp
	LastUsedAt *time.Time `json:"last_used_at"` // optional latest request
	ExpiresAt  *time.Time `json:"expires_at"`   // nil means permanent
}

// HelAxisSubscriptionQuota describes the current remaining subscription allowance.
type HelAxisSubscriptionQuota struct {
	ID        int64     `json:"id"`         // active subscription identifier
	Name      string    `json:"name"`       // localized subscription label
	Remaining float64   `json:"remaining"`  // USD, negative means unbounded
	ExpiresAt time.Time `json:"expires_at"` // subscription entitlement deadline
}

// HelAxisAccountQuota keeps wallet and subscription funding observations distinct.
type HelAxisAccountQuota struct {
	Balance       float64                    `json:"balance"`       // current wallet USD
	Unit          string                     `json:"unit"`          // monetary unit USD
	Subscriptions []HelAxisSubscriptionQuota `json:"subscriptions"` // current subscription allowances
}

// IsHelAxisAccountKey identifies a personal credential provisioned by account consent.
func IsHelAxisAccountKey(key *APIKey) bool {
	return key != nil && key.TeamID == nil && key.ManagedBy != nil && *key.ManagedBy == HelAxisAccountManagedBy
}

// CreateHelAxisAccountKey creates one permanent grant after explicit account
// consent. The caller consumes its one-time device decision first, so repeated
// polling cannot create another credential for that same exchange.
func (s *APIKeyService) CreateHelAxisAccountKey(ctx context.Context, userID int64) (*APIKey, error) {
	return s.Create(ctx, userID, CreateAPIKeyRequest{
		Name: "helAxis account", Scope: "personal", IsComposite: true, ManagedBy: HelAxisAccountManagedBy,
	})
}

// ListHelAxisAccountGrants returns complete grant metadata for the signed-in
// owner. A repository lacking the dedicated account query reports an explicit
// configuration error instead of returning a truncated name-search result.
func (s *APIKeyService) ListHelAxisAccountGrants(ctx context.Context, userID int64) ([]HelAxisAccountGrant, error) {
	store, ok := s.apiKeyRepo.(HelAxisAccountKeyStore)
	if !ok {
		return nil, fmt.Errorf("HelAxis account grant storage is unavailable")
	}
	keys, err := store.ListHelAxisAccountKeys(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list HelAxis account grants: %w", err)
	}
	grants := make([]HelAxisAccountGrant, 0, len(keys))
	for i := range keys {
		key := &keys[i]
		if !IsHelAxisAccountKey(key) || key.UserID != userID {
			continue
		}
		grants = append(grants, HelAxisAccountGrant{
			ID: key.ID, Name: key.Name, Status: key.Status, CreatedAt: key.CreatedAt,
			LastUsedAt: key.LastUsedAt, ExpiresAt: key.ExpiresAt,
		})
	}
	return grants, nil
}

// RevokeHelAxisAccountGrant removes one creator-owned account credential.
// Foreign and unmanaged records share the missing-Key response. Successful
// deletion precedes cache invalidation, and later account authentication also
// reloads persistence to observe revocation across running instances.
func (s *APIKeyService) RevokeHelAxisAccountGrant(ctx context.Context, userID, id int64) error {
	key, err := s.apiKeyRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !IsHelAxisAccountKey(key) || key.UserID != userID {
		return ErrAPIKeyNotFound
	}
	if err := s.apiKeyRepo.DeleteWithAudit(ctx, id); err != nil {
		return fmt.Errorf("revoke HelAxis account grant: %w", err)
	}
	s.InvalidateAuthCacheByKey(ctx, key.Key)
	return nil
}

// HelAxisQuota returns wallet and effective subscription allowances for an
// authenticated account credential. The supplied Key comes from current
// account authentication. A failed subscription read rejects the snapshot so
// the widget can retain previous values with visible retry feedback.
func (s *APIKeyService) HelAxisQuota(ctx context.Context, key *APIKey, language string) (HelAxisAccountQuota, error) {
	if !IsHelAxisAccountKey(key) || key.User == nil {
		return HelAxisAccountQuota{}, ErrAPIKeyNotFound
	}
	quota := HelAxisAccountQuota{
		Balance: key.User.Balance, Unit: "USD",
		Subscriptions: make([]HelAxisSubscriptionQuota, 0),
	}
	if s.userSubRepo == nil {
		return quota, nil
	}
	subscriptions, err := s.userSubRepo.ListActiveByUserID(ctx, key.UserID)
	if err != nil {
		return HelAxisAccountQuota{}, fmt.Errorf("load HelAxis account subscriptions: %w", err)
	}
	for i := range subscriptions {
		subscription := &subscriptions[i]
		if !subscription.IsEffective() || subscription.Plan == nil {
			continue
		}
		quota.Subscriptions = append(quota.Subscriptions, HelAxisSubscriptionQuota{
			ID: subscription.ID, Name: billing.LocalizePlan(subscription.Plan, language).Name,
			Remaining: billing.SubscriptionRemainingForDisplay(subscription), ExpiresAt: subscription.ExpiresAt,
		})
	}
	return quota, nil
}

// HelAxisQuotaForUser returns the current account balance and subscription
// allowance without requiring the browser to possess a desktop credential.
func (s *APIKeyService) HelAxisQuotaForUser(ctx context.Context, userID int64, language string) (HelAxisAccountQuota, error) {
	users, ok := s.userRepo.(HelAxisAccountUserStore)
	if !ok {
		return HelAxisAccountQuota{}, fmt.Errorf("HelAxis account owner storage is unavailable")
	}
	user, err := users.GetByID(ctx, userID)
	if err != nil {
		return HelAxisAccountQuota{}, fmt.Errorf("load HelAxis account owner: %w", err)
	}
	if user == nil || !user.IsActive() {
		return HelAxisAccountQuota{}, ErrAPIKeyNotFound
	}
	quota := HelAxisAccountQuota{Balance: user.Balance, Unit: "USD", Subscriptions: make([]HelAxisSubscriptionQuota, 0)}
	if s.userSubRepo == nil {
		return quota, nil
	}
	subscriptions, err := s.userSubRepo.ListActiveByUserID(ctx, userID)
	if err != nil {
		return HelAxisAccountQuota{}, fmt.Errorf("load HelAxis account subscriptions: %w", err)
	}
	for i := range subscriptions {
		subscription := &subscriptions[i]
		if !subscription.IsEffective() || subscription.Plan == nil {
			continue
		}
		quota.Subscriptions = append(quota.Subscriptions, HelAxisSubscriptionQuota{
			ID: subscription.ID, Name: billing.LocalizePlan(subscription.Plan, language).Name,
			Remaining: billing.SubscriptionRemainingForDisplay(subscription), ExpiresAt: subscription.ExpiresAt,
		})
	}
	return quota, nil
}

// prepareHelAxisAccountKey rebuilds a request view from current storage. A
// cached grant only supplies its lookup identity, so deleted credentials,
// inactive owners, and removed group permissions reject immediately on the
// next request. Dynamic bindings carry current group records and never write
// static permissions back into the device credential. Each request owns its
// Key and payer copies, keeping simultaneous requests independent while the
// gateway applies ordinary protocol, rate, quota, and settlement rules.
func (s *APIKeyService) prepareHelAxisAccountKey(ctx context.Context, cached *APIKey) (*APIKey, error) {
	stored, err := s.KeyLookupAPIKeyForAuth(ctx, cached.Key)
	if err != nil {
		return nil, err
	}
	if !IsHelAxisAccountKey(stored) || stored.ID != cached.ID || stored.UserID != cached.UserID || !stored.IsActive() {
		return nil, ErrAPIKeyNotFound
	}
	owner, err := s.userRepo.GetByID(ctx, stored.UserID)
	if err != nil {
		return nil, fmt.Errorf("load HelAxis account owner: %w", err)
	}
	if owner == nil || !owner.IsActive() {
		return nil, ErrAPIKeyNotFound
	}
	_, _, subscription, err := s.KeyResolveAPIKeyBillingConfiguration(
		ctx, stored.UserID, stored.BillingMode, stored.PreferredSubscriptionID,
	)
	if err != nil {
		return nil, fmt.Errorf("load current HelAxis account funding: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("load current HelAxis account groups: %w", err)
	}
	key := CopyAPIKey(stored)
	user := *owner
	key.Key, key.User, key.ActorUser = cached.Key, &user, &user
	key.IsComposite, key.GroupID, key.Group = true, nil, nil
	key.CompositeGroups = make([]APIKeyCompositeGroup, 0, len(groups))
	for i := range groups {
		group := &groups[i]
		if !group.IsActive() || group.ClaudeCodeOnly || !s.KeyCanUserBindGroup(ctx, &user, group) {
			continue
		}
		if subscription != nil && subscription.Plan != nil && !subscriptionPlanIncludesGroup(subscription.Plan, group.ID) {
			continue
		}
		prefix := "g" + strconv.FormatInt(group.ID, 10)
		key.CompositeGroups = append(key.CompositeGroups, APIKeyCompositeGroup{
			GroupID: group.ID, Prefix: prefix, NormalizedPrefix: prefix,
			SortOrder: len(key.CompositeGroups), Group: group,
		})
	}
	return key, nil
}
