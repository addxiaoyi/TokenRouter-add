package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"entgo.io/ent/dialect"
	"github.com/lib/pq"
)

// stars_balance.go loads Free-group stars balances for account responses so
// the panel can display them beside the wallet balance. Stars live in the
// site-managed helstare_stars_accounts table at one star per baseline dollar;
// deployments without that table report zero balances instead of failing
// ordinary account reads.

// loadStarsBalances returns stars balances by account ID. Empty input,
// Ent-only stores, non-PostgreSQL clients, and a missing stars table all
// return an empty map; storage failures on an existing table propagate.
func (r *UserStore) loadStarsBalances(ctx context.Context, userIDs []int64) (_ map[int64]float64, returnErr error) {
	balances := make(map[int64]float64, len(userIDs))
	if len(userIDs) == 0 || r.sql == nil {
		return balances, nil
	}
	if r.client != nil && r.client.Driver().Dialect() != dialect.Postgres {
		return balances, nil
	}
	existsRows, err := r.sql.QueryContext(ctx,
		`SELECT to_regclass('public.helstare_stars_accounts') IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("check stars account table: %w", err)
	}
	var exists bool
	if existsRows.Next() {
		err = existsRows.Scan(&exists)
	}
	closeErr := existsRows.Close()
	if err != nil {
		return nil, fmt.Errorf("read stars account table check: %w", err)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close stars account table check: %w", closeErr)
	}
	if !exists {
		return balances, nil
	}
	rows, err := r.sql.QueryContext(ctx,
		`SELECT user_id, balance::float8 FROM helstare_stars_accounts WHERE user_id = ANY($1::bigint[])`,
		pq.Array(userIDs))
	if err != nil {
		return nil, fmt.Errorf("load stars balances: %w", err)
	}
	defer func() { returnErr = errors.Join(returnErr, rows.Close()) }()
	for rows.Next() {
		var userID int64
		var balance float64
		if err := rows.Scan(&userID, &balance); err != nil {
			return nil, fmt.Errorf("read stars balance: %w", err)
		}
		balances[userID] = balance
	}
	if err := rows.Err(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return balances, nil
}
