//go:build integration

package promotion_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dbent "github.com/TokenFlux/TokenRouter/ent"
	billingpostgres "github.com/TokenFlux/TokenRouter/internal/billing/postgres"
	"github.com/TokenFlux/TokenRouter/internal/payment"
	paymentpostgres "github.com/TokenFlux/TokenRouter/internal/payment/postgres"
	promotionpostgres "github.com/TokenFlux/TokenRouter/internal/promotion/postgres"
)

// rebate_refund_scenario_integration_test.go exercises payment refund completion
// with promotion quota recovery and billing transfers in migrated PostgreSQL.
// Each case owns an independent database, uses real transaction participants,
// and inspects stored balances, deadlines, and negative ledger movements.
//
// The provider has already confirmed repayment when completion is invoked, so
// a local failure must retain the refund's prepared state for later recovery.
// The lifecycle cases keep original grants for history, check that cumulative
// recovery subtracts earlier offsets, and distinguish frozen credit from a
// deficit left after an earlier transfer into the main wallet.

// TestRebateRefunds_Lifecycle covers frozen, matured, available, and transferred
// earnings. Partial then full recovery offsets only outstanding credit, and a
// repeated cumulative refund leaves both quota and its ledger unchanged.
func TestRebateRefunds_Lifecycle(t *testing.T) {
	for _, state := range []string{"available", "frozen", "matured", "transferred"} {
		t.Run(state, func(t *testing.T) {
			ctx := t.Context()
			client := testEntClient(t)
			inviter, invitee, order := seedRefundRebate(t, client, state)
			repo := promotionpostgres.NewAffiliateRepository(client, func(tx *dbent.Tx) promotionpostgres.TransferBalance {
				return billingpostgres.BalanceInTx(tx)
			})
			if state == "transferred" {
				transferred, balance, err := repo.TransferQuotaToBalance(ctx, inviter.ID)
				require.NoError(t, err)
				require.Equal(t, 10.0, transferred)
				require.Equal(t, 13.0, balance)
			}
			for _, refund := range []struct {
				amount float64 // cumulative original-order credit
				want   float64 // newly reversed affiliate credit
			}{
				{amount: 50, want: 5},
				{amount: 50, want: 0},
				{amount: 100, want: 5},
				{amount: 100, want: 0},
			} {
				tx, err := client.Tx(ctx)
				require.NoError(t, err)
				t.Cleanup(func() { _ = tx.Rollback() })
				credit, err := promotionpostgres.NewRebateRefunds(tx.Client()).ReverseOrderRebate(
					dbent.NewTxContext(ctx, tx), order.ID, refund.amount, order.Amount)
				require.NoError(t, err)
				require.Equal(t, refund.want, credit)
				require.NoError(t, tx.Commit())
			}
			if state == "frozen" {
				// Advance grant and offset deadlines together; their net zero must
				// remain zero when the ordinary thaw operation subsequently runs.
				_, err := client.ExecContext(ctx, "UPDATE user_affiliate_ledger SET frozen_until = NOW() - INTERVAL '1 hour' WHERE source_order_id = $1", order.ID)
				require.NoError(t, err)
				thawed, err := repo.ThawFrozenQuota(ctx, inviter.ID)
				require.NoError(t, err)
				require.Zero(t, thawed)
			}
			wantQuota, wantBalance := 0.0, 3.0
			if state == "transferred" {
				wantQuota, wantBalance = -10, 13
			}
			require.Equal(t, wantQuota, querySingleFloat(t, ctx, client, "SELECT aff_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
			require.Zero(t, querySingleFloat(t, ctx, client, "SELECT aff_frozen_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
			require.Equal(t, 10.0, querySingleFloat(t, ctx, client, "SELECT aff_history_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
			stored, err := client.User.Get(ctx, inviter.ID)
			require.NoError(t, err)
			require.Equal(t, wantBalance, stored.Balance)
			require.Equal(t, 2, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE source_order_id = $1 AND source_user_id = $2 AND action = 'refund'", order.ID, invitee.ID))
			require.Equal(t, -10.0, querySingleFloat(t, ctx, client, "SELECT SUM(amount) FROM user_affiliate_ledger WHERE source_order_id = $1 AND action = 'refund'", order.ID))
		})
	}
}

// TestRebateRefunds_PartialThenThaw preserves eight-decimal grants across a
// freeze boundary. Full recovery subtracts the earlier rounded partial reversal,
// and replay after thaw leaves both quota and refund receipts unchanged.
func TestRebateRefunds_PartialThenThaw(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	inviter, _, order := seedRefundRebate(t, client, "frozen")
	_, err := client.ExecContext(ctx, "UPDATE user_affiliates SET aff_frozen_quota = 10.00000003, aff_history_quota = 10.00000003 WHERE user_id = $1", inviter.ID)
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, "UPDATE user_affiliate_ledger SET amount = 10.00000003 WHERE source_order_id = $1 AND action = 'accrue'", order.ID)
	require.NoError(t, err)
	for _, refund := range []struct {
		amount float64 // cumulative original-order credit
		want   float64 // newly reversed affiliate credit
	}{
		{amount: 50, want: 5.00000002},
		{amount: 100, want: 5.00000001},
		{amount: 100, want: 0},
	} {
		tx, err := client.Tx(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		credit, err := promotionpostgres.NewRebateRefunds(tx.Client()).ReverseOrderRebate(
			dbent.NewTxContext(ctx, tx), order.ID, refund.amount, order.Amount)
		require.NoError(t, err)
		require.Equal(t, refund.want, credit)
		require.NoError(t, tx.Commit())
		if refund.amount == 50 {
			// Move both deadlines together so thaw claims the grant and its partial
			// reversal before the next refund calculates the remaining cumulative amount.
			_, err = client.ExecContext(ctx, "UPDATE user_affiliate_ledger SET frozen_until = NOW() - INTERVAL '1 hour' WHERE source_order_id = $1", order.ID)
			require.NoError(t, err)
			repo := promotionpostgres.NewAffiliateRepository(client, nil)
			thawed, err := repo.ThawFrozenQuota(ctx, inviter.ID)
			require.NoError(t, err)
			require.Equal(t, 5.00000001, thawed)
			require.Zero(t, querySingleFloat(t, ctx, client, "SELECT aff_frozen_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
		}
	}
	require.Zero(t, querySingleFloat(t, ctx, client, "SELECT aff_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
	require.Equal(t, -10.00000003, querySingleFloat(t, ctx, client, "SELECT SUM(amount) FROM user_affiliate_ledger WHERE source_order_id = $1 AND action = 'refund'", order.ID))
	require.Equal(t, 2, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE source_order_id = $1 AND action = 'refund'", order.ID))
}

// TestRefundCompletion_RebateRollback forces finalization to fail after rebate
// recovery. The quota and negative ledger roll back with order state, and a
// subsequent successful completion writes the reversal and success audit together.
func TestRefundCompletion_RebateRollback(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	inviter, _, order := seedRefundRebate(t, client, "available")
	store := paymentpostgres.NewRefundStore(client, func(*dbent.Tx) payment.RefundRights { return nil }, func(tx *dbent.Tx) paymentpostgres.RefundRebates {
		return promotionpostgres.NewRebateRefunds(tx.Client())
	})
	// Read PostgreSQL's persisted timestamp so the refund claim compares the same
	// precision as an order observed by the production workflow.
	observed, err := store.Order(ctx, order.ID)
	require.NoError(t, err)
	plan := &payment.RefundPlan{
		OrderID: order.ID, Order: observed,
		RefundAmount: 100, GatewayAmount: 100,
		DeductionType: payment.DeductionTypeNone,
	}
	receipt, err := store.PrepareRefund(ctx, plan, func(context.Context, payment.RefundRights, *payment.RefundPlan) error { return nil })
	require.NoError(t, err)
	_, err = store.CompleteRefund(ctx, plan, receipt, func(context.Context, payment.RefundRights, *payment.RefundPlan) error {
		return fmt.Errorf("fixture rejects completion after rebate recovery")
	})
	require.ErrorContains(t, err, "fixture rejects completion")
	require.Equal(t, 10.0, querySingleFloat(t, ctx, client, "SELECT aff_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
	require.Zero(t, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE action = 'refund'"))
	prepared, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, payment.OrderStatusRefunding, prepared.Status)
	completed, err := store.CompleteRefund(ctx, plan, receipt, nil)
	require.NoError(t, err)
	require.True(t, completed.Success)
	require.Zero(t, querySingleFloat(t, ctx, client, "SELECT aff_quota FROM user_affiliates WHERE user_id = $1", inviter.ID))
	require.Equal(t, 1, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE action = 'refund'"))
	require.Equal(t, 1, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM payment_audit_logs WHERE action = 'REFUND_SUCCESS' AND detail::jsonb->>'rebateReversed' = '10'"))
	_, err = store.CompleteRefund(ctx, plan, receipt, nil)
	require.Error(t, err)
	require.Equal(t, 1, querySingleInt(t, ctx, client, "SELECT COUNT(*) FROM user_affiliate_ledger WHERE action = 'refund'"))
}

// seedRefundRebate saves one order-linked grant for an independent lifecycle
// scenario. The recipient starts with three wallet credits, and the ten-credit
// grant is either available, frozen, or already past its freeze deadline.
func seedRefundRebate(t *testing.T, client *dbent.Client, state string) (*dbent.User, *dbent.User, *dbent.PaymentOrder) {
	t.Helper()
	ctx := t.Context()
	inviter, err := client.User.Create().SetEmail("rebate-inviter@example.invalid").SetPasswordHash("fixture").SetBalance(3).Save(ctx)
	require.NoError(t, err)
	invitee, err := client.User.Create().SetEmail("rebate-invitee@example.invalid").SetPasswordHash("fixture").Save(ctx)
	require.NoError(t, err)
	order, err := client.PaymentOrder.Create().
		SetUserID(invitee.ID).SetUserEmail(invitee.Email).SetUserName(invitee.Username).
		SetAmount(100).SetPayAmount(100).SetFeeRate(0).
		SetRechargeCode("REBATE-REFUND").SetOutTradeNo("rebate_refund").
		SetPaymentType(payment.TypeStripe).SetPaymentTradeNo("pi_rebate").
		SetOrderType(payment.OrderTypeBalance).SetStatus(payment.OrderStatusCompleted).
		SetExpiresAt(time.Now().Add(time.Hour)).SetPaidAt(time.Now()).
		SetClientIP("127.0.0.1").SetSrcHost("example.invalid").Save(ctx)
	require.NoError(t, err)
	quota, frozen := 10.0, 0.0
	var deadline any
	if state == "frozen" || state == "matured" {
		quota, frozen = 0, 10
		deadline = time.Now().Add(24 * time.Hour)
		if state == "matured" {
			deadline = time.Now().Add(-time.Hour)
		}
	}
	_, err = client.ExecContext(ctx, `
INSERT INTO user_affiliates (user_id, aff_code, aff_quota, aff_frozen_quota, aff_history_quota)
VALUES ($1, 'REBATE_INVITER', $2, $3, 10)`, inviter.ID, quota, frozen)
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, `
INSERT INTO user_affiliate_ledger (user_id, action, amount, source_user_id, source_order_id, frozen_until)
VALUES ($1, 'accrue', 10, $2, $3, $4)`, inviter.ID, invitee.ID, order.ID, deadline)
	require.NoError(t, err)
	return inviter, invitee, order
}
