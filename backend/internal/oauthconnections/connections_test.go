package oauthconnections

import (
	"context"
	"strings"
	"testing"
)

type fakeEnc struct{}

func (fakeEnc) Encrypt(s string) (string, error) { return "enc:" + s, nil }
func (fakeEnc) Decrypt(s string) (string, error) { return strings.TrimPrefix(s, "enc:"), nil }

type fakeStore struct {
	rec    Record
	audits []string
}

func (f *fakeStore) Upsert(_ context.Context, r Record) (int64, error) { f.rec = r; return 7, nil }
func (f *fakeStore) Get(_ context.Context, _ int64, _ string) (Record, error) {
	return f.rec, nil
}
func (f *fakeStore) Revoke(_ context.Context, _ int64, _ string) error {
	f.rec.Status = "revoked"
	return nil
}
func (f *fakeStore) Audit(_ context.Context, _ *int64, _ int64, _, action, _ string) error {
	f.audits = append(f.audits, action)
	return nil
}

func TestVaultEncryptsAndAudits(t *testing.T) {
	st := &fakeStore{}
	v := NewVault(st, fakeEnc{}, Flags{Enabled: true})
	err := v.SaveGrant(context.Background(), Grant{UserID: 1, Provider: "github", ProviderSubject: "42",
		Scopes: []string{"repo"}, Capabilities: []string{"git.read"}, AccessToken: "secret-token"})
	if err != nil {
		t.Fatal(err)
	}
	if st.rec.AccessTokenCiphertext == "secret-token" || !strings.HasPrefix(st.rec.AccessTokenCiphertext, "enc:") {
		t.Fatalf("token not encrypted: %q", st.rec.AccessTokenCiphertext)
	}
	g, err := v.LoadGrant(context.Background(), 1, "github", "git.read")
	if err != nil || g.AccessToken != "secret-token" {
		t.Fatalf("load: %v %+v", err, g)
	}
	if _, err := v.LoadGrant(context.Background(), 1, "github", "git.write"); err == nil {
		t.Fatal("unconsented capability must fail")
	}
	if err := v.Revoke(context.Background(), 1, "github"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.LoadGrant(context.Background(), 1, "github", "git.read"); err == nil {
		t.Fatal("revoked grant must fail")
	}
}

func TestVaultRefusesPlaintextAndDisabled(t *testing.T) {
	st := &fakeStore{}
	if err := NewVault(st, nil, Flags{Enabled: true}).SaveGrant(context.Background(), Grant{AccessToken: "x"}); err == nil {
		t.Fatal("nil encryptor must refuse")
	}
	if err := NewVault(st, fakeEnc{}, Flags{}).SaveGrant(context.Background(), Grant{AccessToken: "x"}); err == nil {
		t.Fatal("disabled feature must refuse")
	}
}

func TestAutoChargeNeedsPlatformApproval(t *testing.T) {
	f := FlagsFromSettings(map[string]string{
		"oauth_connections_enabled":                    "true",
		"oauth_capability_alipay:pay.periodic_enabled": "true",
	})
	for _, c := range Catalog {
		if c.Key == "pay.periodic" {
			if f.Allowed(c, false) {
				t.Fatal("auto-charge allowed without platform approval")
			}
			if !f.Allowed(c, true) {
				t.Fatal("auto-charge should allow after approval + flags")
			}
		}
	}
}
