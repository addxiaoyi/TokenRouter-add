package oauthconnections

import (
	"context"
	"errors"
	"testing"
	"time"
)

type listStore struct {
	records []Record
	audits  []string
}

func (s *listStore) Upsert(_ context.Context, r Record) (int64, error) {
	r.ID = int64(len(s.records) + 1)
	s.records = append(s.records, r)
	return r.ID, nil
}
func (s *listStore) Get(_ context.Context, userID int64, provider string) (Record, error) {
	for i := len(s.records) - 1; i >= 0; i-- {
		if s.records[i].UserID == userID && s.records[i].Provider == provider {
			return s.records[i], nil
		}
	}
	return Record{}, errors.New("not found")
}
func (s *listStore) List(_ context.Context, userID int64) ([]Record, error) {
	var out []Record
	for _, r := range s.records {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *listStore) Revoke(_ context.Context, userID int64, provider string) error {
	for i := range s.records {
		if s.records[i].UserID == userID && s.records[i].Provider == provider {
			s.records[i].Status = "revoked"
		}
	}
	return nil
}
func (s *listStore) Audit(_ context.Context, _ *int64, _ int64, _, action, _ string) error {
	s.audits = append(s.audits, action)
	return nil
}

func TestVaultListHasCapabilityAndExpiry(t *testing.T) {
	ctx := context.Background()
	st := &listStore{}
	v := NewVault(st, fakeEnc{}, Flags{Enabled: true})
	if err := v.SaveGrant(ctx, Grant{UserID: 1, Provider: "github", ProviderSubject: "42",
		Capabilities: []string{"git.read"}, AccessToken: "live",
		ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := v.SaveGrant(ctx, Grant{UserID: 1, Provider: "google", ProviderSubject: "g1",
		Capabilities: []string{"calendar.read"}, AccessToken: "stale",
		RefreshToken: "refresh-1", ExpiresAt: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}

	summaries, err := v.List(ctx, 1)
	if err != nil || len(summaries) != 2 {
		t.Fatalf("list: %v %+v", err, summaries)
	}
	for _, s := range summaries {
		if s.Provider == "google" && !s.Expired {
			t.Fatal("google summary must be marked expired")
		}
		if s.Provider == "github" && (s.Expired || len(s.Capabilities) != 1) {
			t.Fatalf("github summary: %+v", s)
		}
	}

	if ok, err := v.HasCapability(ctx, 1, "github", "git.read"); err != nil || !ok {
		t.Fatalf("has git.read: %v %v", ok, err)
	}
	if ok, _ := v.HasCapability(ctx, 1, "github", "git.write"); ok {
		t.Fatal("unconsented capability must be false")
	}
	if ok, _ := v.HasCapability(ctx, 1, "google", "calendar.read"); ok {
		t.Fatal("expired grant must not satisfy HasCapability")
	}

	// Expired access token fails closed even with a refresh token...
	if _, err := v.LoadGrant(ctx, 1, "google", "calendar.read"); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expired LoadGrant: %v", err)
	}
	// ...but the refresh path returns only the refresh token.
	g, err := v.LoadGrantForRefresh(ctx, 1, "google", "calendar.read")
	if err != nil || g.RefreshToken != "refresh-1" || g.AccessToken != "" {
		t.Fatalf("refresh grant: %v %+v", err, g)
	}
	// No refresh token stored -> refresh path fails.
	if _, err := v.LoadGrantForRefresh(ctx, 1, "github", "git.read"); err == nil {
		t.Fatal("refresh without refresh token must fail")
	}

	// Stores without Lister report ErrListUnsupported, not a panic.
	plain := NewVault(&fakeStore{}, fakeEnc{}, Flags{Enabled: true})
	if _, err := plain.List(ctx, 1); !errors.Is(err, ErrListUnsupported) {
		t.Fatalf("list unsupported: %v", err)
	}
}
