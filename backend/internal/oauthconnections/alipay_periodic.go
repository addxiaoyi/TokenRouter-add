package oauthconnections

// Alipay periodic-deduction (周期扣款) framework types. This is scaffolding
// only: no charger implementation ships enabled, no HTTP calls are made,
// and no money moves. Enabling it later requires, in order: Alipay
// platform product approval, the user signing the platform agreement
// (recorded as consent for the pay.periodic capability), and an explicit
// flag flip. PeriodicAllowed encodes that gate so a flag alone can never
// turn on auto-charging.

import (
	"context"
	"errors"
	"time"
)

// ErrPeriodicDisabled is returned by every charge attempt while the
// periodic-deduction product is not approved/enabled.
var ErrPeriodicDisabled = errors.New("oauthconnections: alipay periodic deduction is disabled pending platform approval")

// PeriodicStatus is the lifecycle state of a periodic agreement/plan.
type PeriodicStatus string

const (
	PeriodicPending   PeriodicStatus = "pending"   // awaiting user agreement signing
	PeriodicActive    PeriodicStatus = "active"    // signed, charges may be attempted
	PeriodicPaused    PeriodicStatus = "paused"    // user/admin paused
	PeriodicCancelled PeriodicStatus = "cancelled" // agreement terminated
)

// PeriodicPlan describes one user's recurring charge mandate. AmountFen
// is integer fen to avoid float money. AgreementNo is the Alipay-side
// agreement identifier once signed; it is not a credential.
type PeriodicPlan struct {
	ID             int64
	UserID         int64
	AgreementNo    string
	AmountFen      int64
	IntervalDays   int
	Status         PeriodicStatus
	NextChargeAt   time.Time
	ConsentVersion string
}

// Validate checks plan invariants. It does not enable charging.
func (p PeriodicPlan) Validate() error {
	if p.UserID <= 0 {
		return errors.New("oauthconnections: periodic plan requires a user")
	}
	if p.AmountFen <= 0 {
		return errors.New("oauthconnections: periodic amount must be positive")
	}
	if p.IntervalDays < 1 || p.IntervalDays > 366 {
		return errors.New("oauthconnections: periodic interval out of range")
	}
	switch p.Status {
	case PeriodicPending, PeriodicActive, PeriodicPaused, PeriodicCancelled:
	default:
		return errors.New("oauthconnections: unknown periodic status")
	}
	if p.Status == PeriodicActive && p.AgreementNo == "" {
		return errors.New("oauthconnections: active periodic plan requires a signed agreement")
	}
	return nil
}

// Due reports whether an active plan is due at now. A zero NextChargeAt
// is never due (fail closed).
func (p PeriodicPlan) Due(now time.Time) bool {
	return p.Status == PeriodicActive && !p.NextChargeAt.IsZero() && !p.NextChargeAt.After(now)
}

// Advance returns the next charge time one interval after from.
func (p PeriodicPlan) Advance(from time.Time) time.Time {
	return from.AddDate(0, 0, p.IntervalDays)
}

// PeriodicChargeRequest is one attempted deduction. IdempotencyKey must
// be stable per (plan, period) so retries cannot double-charge.
type PeriodicChargeRequest struct {
	Plan           PeriodicPlan
	IdempotencyKey string
	Subject        string
}

// PeriodicChargeResult is the outcome of an attempted deduction.
type PeriodicChargeResult struct {
	TradeNo   string
	AmountFen int64
	ChargedAt time.Time
}

// PeriodicCharger is the interface a future approved implementation
// would satisfy.
type PeriodicCharger interface {
	Charge(ctx context.Context, req PeriodicChargeRequest) (PeriodicChargeResult, error)
}

// DisabledPeriodicCharger is the only charger that exists today: every
// attempt fails closed with ErrPeriodicDisabled.
type DisabledPeriodicCharger struct{}

func (DisabledPeriodicCharger) Charge(context.Context, PeriodicChargeRequest) (PeriodicChargeResult, error) {
	return PeriodicChargeResult{}, ErrPeriodicDisabled
}

// PeriodicAllowed is the full gate for offering/running periodic
// deduction: feature flags on, platform product approved, and the user
// has signed the platform agreement. All three are required.
func PeriodicAllowed(flags Flags, platformApproved, agreementSigned bool) bool {
	if !agreementSigned {
		return false
	}
	for _, c := range Catalog {
		if c.Provider == "alipay" && c.Key == "pay.periodic" {
			return flags.Allowed(c, platformApproved)
		}
	}
	return false
}
