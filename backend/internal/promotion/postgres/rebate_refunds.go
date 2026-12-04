package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"math"

	"github.com/shopspring/decimal"

	dbent "github.com/TokenFlux/TokenRouter/ent"
)

// rebate_refunds.go reverses order-linked affiliate grants when a payment
// refund completes. Original grants remain in the ledger, and negative refund
// entries reduce the corresponding frozen or available quota. Refund amounts
// use the original order's units, so currency conversion and payment fees do
// not change the proportion of inference credit being reversed.
//
// The payment transaction owns completion. Profile locks precede thaw and
// ledger reads so transfers, accruals, and refunds observe consistent totals.
// Each reversal targets the cumulative refunded proportion and subtracts
// earlier reversals, making repeated completion safe. Already transferred
// grants leave a negative available quota that future grants offset; lifetime
// history and the main wallet retain their original recorded movements.

// RebateRefunds supplies order-linked reversal inside a caller-owned transaction.
type RebateRefunds struct {
	client *dbent.Client // borrowed transaction client
}

// rebateRefundBucket groups grants and reversals sharing a recipient and deadline.
type rebateRefundBucket struct {
	userID       int64           // affiliate recipient identity
	sourceUserID sql.NullInt64   // original invited account
	frozenUntil  sql.NullTime    // retained freeze deadline
	granted      decimal.Decimal // original inference credit
	reversed     decimal.Decimal // previously reversed credit
}

// NewRebateRefunds borrows the payment transaction client for rebate recovery.
// The caller commits or rolls back that transaction together with the refund;
// this participant opens no independent transaction and retains no connection ownership.
func NewRebateRefunds(client *dbent.Client) *RebateRefunds {
	return &RebateRefunds{client: client}
}

// ReverseOrderRebate offsets grants by the cumulative refunded order proportion.
// Callers hold the source payment order lock and supply finite positive amounts
// in that order's original units. The returned credit is the new reversal only.
//
// Profiles are locked before thawing and reading their ledger. Negative entries
// preserve original grants and deadlines, while prior reversals reduce the
// remaining target. An available-quota deficit survives earlier transfers and
// offsets future earnings. Any failure leaves transaction rollback to the
// payment owner, so refund completion and its rebate movements commit together.
func (r *RebateRefunds) ReverseOrderRebate(ctx context.Context, orderID int64, refundAmount, orderAmount float64) (float64, error) {
	if orderID <= 0 || orderAmount <= 0 || refundAmount <= 0 || math.IsNaN(orderAmount) || math.IsNaN(refundAmount) || math.IsInf(orderAmount, 0) || math.IsInf(refundAmount, 0) {
		return 0, fmt.Errorf("invalid rebate refund amounts for order %d", orderID)
	}
	// Lock recipients before reading deadlines. Separate statements after these
	// locks see a concurrent thaw or transfer that committed while acquiring them.
	rows, err := r.client.QueryContext(ctx, `
SELECT user_id FROM user_affiliates
WHERE user_id IN (
    SELECT user_id FROM user_affiliate_ledger WHERE source_order_id = $1 AND action = 'accrue'
)
ORDER BY user_id FOR UPDATE`, orderID)
	if err != nil {
		return 0, fmt.Errorf("lock rebate refund recipients: %w", err)
	}
	var recipients []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			_ = rows.Close()
			return 0, err
		}
		recipients = append(recipients, userID)
	}
	readErr := rows.Err()
	closeErr := rows.Close()
	if readErr != nil {
		return 0, readErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	for _, userID := range recipients {
		if _, err := thawFrozenQuotaTx(ctx, r.client, userID); err != nil {
			return 0, err
		}
	}
	buckets, err := r.refundBuckets(ctx, orderID)
	if err != nil {
		return 0, err
	}
	ratio := decimal.NewFromFloat(refundAmount).Div(decimal.NewFromFloat(orderAmount))
	ratio = decimal.Min(ratio, decimal.NewFromInt(1))
	reversed := decimal.Zero
	for _, bucket := range buckets {
		// Ledger credit uses eight decimal places, independently of the currency's
		// minor unit. Subtract saved reversals before writing another offset receipt.
		amount := bucket.granted.Mul(ratio).Round(8).Sub(bucket.reversed)
		if !amount.IsPositive() {
			continue
		}
		if err := r.reverseBucket(ctx, orderID, bucket, amount); err != nil {
			return 0, err
		}
		reversed = reversed.Add(amount)
	}
	credit, _ := reversed.Float64()
	return credit, nil
}

// refundBuckets reads original grants and previous offsets after recipient locks.
// Matured deadlines have already been cleared in this transaction, so each
// returned bucket identifies either available credit or a future frozen deadline.
func (r *RebateRefunds) refundBuckets(ctx context.Context, orderID int64) ([]rebateRefundBucket, error) {
	rows, err := r.client.QueryContext(ctx, `
SELECT user_id, source_user_id, frozen_until,
       SUM(CASE WHEN action = 'accrue' THEN amount ELSE 0 END)::text,
       (-SUM(CASE WHEN action = 'refund' THEN amount ELSE 0 END))::text
FROM user_affiliate_ledger
WHERE source_order_id = $1 AND action IN ('accrue', 'refund')
GROUP BY user_id, source_user_id, frozen_until
ORDER BY user_id, source_user_id, frozen_until`, orderID)
	if err != nil {
		return nil, fmt.Errorf("read order rebate grants: %w", err)
	}
	// Deferred close covers failed reads; the explicit close below reports cleanup
	// errors after a successful read before the transaction owner continues.
	defer func() { _ = rows.Close() }()
	var buckets []rebateRefundBucket
	for rows.Next() {
		var bucket rebateRefundBucket
		if err := rows.Scan(&bucket.userID, &bucket.sourceUserID, &bucket.frozenUntil, &bucket.granted, &bucket.reversed); err != nil {
			return nil, err
		}
		buckets = append(buckets, bucket)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buckets, rows.Close()
}

// reverseBucket reduces quota and saves a negative receipt for its source order.
// Callers hold the recipient's profile lock in the owning payment transaction.
// The amount is positive credit in the original grant's units. Both writes remain
// in that transaction: a ledger failure rolls the quota change back, and later
// cumulative recovery sees only committed offsets. Frozen offsets retain the
// original grant deadline so thaw transfers the remaining net credit together.
func (r *RebateRefunds) reverseBucket(ctx context.Context, orderID int64, bucket rebateRefundBucket, amount decimal.Decimal) error {
	column := "aff_quota"
	if bucket.frozenUntil.Valid {
		column = "aff_frozen_quota"
	}
	// Preserve negative available quota when earlier earnings were transferred.
	// Future accrual offsets that deficit before any additional transfer is allowed.
	if _, err := r.client.ExecContext(ctx, "UPDATE user_affiliates SET "+column+" = "+column+" - $1, updated_at = NOW() WHERE user_id = $2", amount.String(), bucket.userID); err != nil {
		return fmt.Errorf("reverse affiliate quota: %w", err)
	}
	if _, err := r.client.ExecContext(ctx, `
INSERT INTO user_affiliate_ledger (user_id, action, amount, source_user_id, source_order_id, frozen_until, created_at, updated_at)
VALUES ($1, 'refund', $2, $3, $4, $5, NOW(), NOW())`, bucket.userID, amount.Neg().String(), bucket.sourceUserID, orderID, bucket.frozenUntil); err != nil {
		return fmt.Errorf("record affiliate refund: %w", err)
	}
	return nil
}
