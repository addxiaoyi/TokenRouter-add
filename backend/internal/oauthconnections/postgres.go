package oauthconnections

import (
	"context"
	"database/sql"
	"fmt"
)

// PostgresStore persists connection records in oauth_connections (migration 331).
type PostgresStore struct{ DB *sql.DB }

func (s PostgresStore) Upsert(ctx context.Context, r Record) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
INSERT INTO oauth_connections (user_id, provider, provider_subject, status, scopes, capabilities,
  access_token_ciphertext, refresh_token_ciphertext, token_expires_at, consent_version, consented_at)
VALUES ($1,$2,$3,'active',$4,$5,$6,$7,$8,$9,now())
ON CONFLICT (user_id, provider, provider_subject) DO UPDATE SET
  status='active', scopes=EXCLUDED.scopes, capabilities=EXCLUDED.capabilities,
  access_token_ciphertext=EXCLUDED.access_token_ciphertext,
  refresh_token_ciphertext=EXCLUDED.refresh_token_ciphertext,
  token_expires_at=EXCLUDED.token_expires_at, consent_version=EXCLUDED.consent_version,
  consented_at=now(), revoked_at=NULL, updated_at=now()
RETURNING id`, r.UserID, r.Provider, r.ProviderSubject, r.Scopes, r.Capabilities,
		r.AccessTokenCiphertext, r.RefreshTokenCiphertext, r.TokenExpiresAt, r.ConsentVersion).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert oauth connection: %w", err)
	}
	return id, nil
}

func (s PostgresStore) Get(ctx context.Context, userID int64, provider string) (Record, error) {
	var r Record
	err := s.DB.QueryRowContext(ctx, `
SELECT id, user_id, provider, provider_subject, status, scopes, capabilities,
  access_token_ciphertext, refresh_token_ciphertext, token_expires_at, consent_version
FROM oauth_connections WHERE user_id=$1 AND provider=$2 ORDER BY updated_at DESC LIMIT 1`,
		userID, provider).Scan(&r.ID, &r.UserID, &r.Provider, &r.ProviderSubject, &r.Status,
		&r.Scopes, &r.Capabilities, &r.AccessTokenCiphertext, &r.RefreshTokenCiphertext,
		&r.TokenExpiresAt, &r.ConsentVersion)
	if err != nil {
		return Record{}, fmt.Errorf("get oauth connection: %w", err)
	}
	return r, nil
}

func (s PostgresStore) Revoke(ctx context.Context, userID int64, provider string) error {
	_, err := s.DB.ExecContext(ctx, `
UPDATE oauth_connections SET status='revoked', access_token_ciphertext='',
  refresh_token_ciphertext='', revoked_at=now(), updated_at=now()
WHERE user_id=$1 AND provider=$2`, userID, provider)
	if err != nil {
		return fmt.Errorf("revoke oauth connection: %w", err)
	}
	return nil
}

func (s PostgresStore) Audit(ctx context.Context, connectionID *int64, userID int64, provider, action, detail string) error {
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO oauth_connection_audit (connection_id, user_id, provider, action, detail)
VALUES ($1,$2,$3,$4,$5)`, connectionID, userID, provider, action, detail)
	if err != nil {
		return fmt.Errorf("audit oauth connection: %w", err)
	}
	return nil
}
