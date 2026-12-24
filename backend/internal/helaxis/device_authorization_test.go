package helaxis

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// device_authorization_test.go checks the supported-client registry behind the
// generic device flow: each client starts a pairing under its canonical name
// with its own verification page, and unknown clients are rejected before any
// pairing state is stored.

// recordingPairingStore captures created pairings without Redis.
type recordingPairingStore struct {
	created []Pairing // pairings passed to Create, in order
}

// Create records the pending ceremony instead of persisting it.
func (s *recordingPairingStore) Create(_ context.Context, pairing Pairing) error {
	s.created = append(s.created, pairing)
	return nil
}

// Pending is unused by start-only tests.
func (s *recordingPairingStore) Pending(context.Context, string, time.Time) (Pairing, error) {
	return Pairing{}, ErrDeviceCodeNotFound
}

// Approve is unused by start-only tests.
func (s *recordingPairingStore) Approve(context.Context, Pairing) error {
	return ErrDeviceCodeNotFound
}

// Consume is unused by start-only tests.
func (s *recordingPairingStore) Consume(context.Context, string, time.Time) (*Pairing, string, error) {
	return nil, StatusExpired, nil
}

// MarkConsumed is unused by start-only tests.
func (s *recordingPairingStore) MarkConsumed(context.Context, string) error { return nil }

// TestStartSupportedClients starts one pairing per registered client. helAxis
// keeps its historical verification page, Magpie and OpenCode use the generic
// page, and every pairing stores the canonical client name.
func TestStartSupportedClients(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC)
	for _, fixture := range []struct {
		requestedName   string // client_name sent by the desktop
		canonicalName   string // name stored on the pairing
		verificationURI string // expected browser approval page
		keyLifetimeDays int    // registered credential lifetime
	}{
		{requestedName: "helAxis", canonicalName: "helAxis", verificationURI: "https://site.example.com/helaxis/authorize", keyLifetimeDays: 30},
		{requestedName: "Magpie", canonicalName: "Magpie", verificationURI: "https://site.example.com/authorize", keyLifetimeDays: 365},
		{requestedName: " magpie ", canonicalName: "Magpie", verificationURI: "https://site.example.com/authorize", keyLifetimeDays: 365},
		{requestedName: "OpenCode", canonicalName: "OpenCode", verificationURI: "https://site.example.com/authorize", keyLifetimeDays: 365},
	} {
		t.Run(fixture.requestedName, func(t *testing.T) {
			t.Parallel()

			store := &recordingPairingStore{}
			service := &Service{Pairings: store}
			result, err := service.Start(t.Context(), fixture.requestedName, "https://site.example.com/", now)
			require.NoError(t, err)
			require.Equal(t, fixture.verificationURI, result.VerificationURI)
			require.Equal(t, fixture.verificationURI+"?user_code="+result.UserCode, result.VerificationURIComplete)
			require.NotEmpty(t, result.DeviceCode)
			require.Len(t, store.created, 1)
			require.Equal(t, fixture.canonicalName, store.created[0].ClientName)
			require.Equal(t, StatusPending, store.created[0].Status)

			profile, ok := lookupClient(fixture.canonicalName)
			require.True(t, ok)
			require.Equal(t, fixture.keyLifetimeDays, profile.keyLifetimeDays)
		})
	}
}

// TestStartRejectsUnknownClient ensures unregistered clients cannot create a
// pairing, so no consent page or credential lifetime is ever improvised.
func TestStartRejectsUnknownClient(t *testing.T) {
	t.Parallel()

	store := &recordingPairingStore{}
	service := &Service{Pairings: store}
	_, err := service.Start(t.Context(), "UnknownClient", "https://site.example.com", time.Now())
	require.ErrorIs(t, err, ErrInvalidClientName)
	require.Empty(t, store.created)
}
