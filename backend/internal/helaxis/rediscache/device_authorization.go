package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/TokenFlux/TokenRouter/internal/helaxis"
)

// device_authorization.go stores helAxis pairing state in Redis. Human approval
// codes resolve to pending requests while native capability digests resolve to
// both their owner and their one-time approved result.
//
// The paired indexes share the ceremony lifetime, so Redis expiration removes
// both access paths together. Approval retains the original pending deadline and
// publishes its native-only result atomically. Polling removes that result once,
// and a separate terminal marker lets later requests report consumption after
// credential creation begins.

// These key prefixes isolate human review, opaque polling, ownership, and delivery state.
const (
	deviceStatePrefix = "helaxis:device:state:"
	deviceReadyPrefix = "helaxis:device:ready:"
	deviceClaimPrefix = "helaxis:device:claim:"
	deviceOwnerPrefix = "helaxis:device:owner:"
)

var (
	// startDeviceScript reserves the user code and capability owner in one Redis operation.
	startDeviceScript = redis.NewScript("if redis.call('EXISTS', KEYS[1]) ~= 0 or redis.call('EXISTS', KEYS[2]) ~= 0 then return 0 end\n" +
		"redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[3])\n" +
		"redis.call('SET', KEYS[2], ARGV[2], 'PX', ARGV[3])\n" +
		"return 1")

	// approveDeviceScript retains the first decision and pending-state deadline.
	approveDeviceScript = redis.NewScript("local state = redis.call('GET', KEYS[1])\n" +
		"if not state then return 0 end\n" +
		"local ok, decoded = pcall(cjson.decode, state)\n" +
		"if not ok then return 0 end\n" +
		"if decoded.status ~= 'pending' then return 2 end\n" +
		"if not redis.call('GET', KEYS[3]) then return 0 end\n" +
		"local ttl = redis.call('PTTL', KEYS[1])\n" +
		"if ttl <= 0 then return 3 end\n" +
		"redis.call('SET', KEYS[1], ARGV[1], 'PX', ttl)\n" +
		"redis.call('SET', KEYS[2], ARGV[1], 'PX', ttl)\n" +
		"return 1")
)

// Store implements helAxis pairing persistence with the application-owned Redis client.
type Store struct {
	rdb *redis.Client // caller-owned client kept open through route shutdown
}

// New retains the Redis client used for helAxis pairing state.
func New(rdb *redis.Client) *Store { return &Store{rdb: rdb} }

// Create saves the pending ceremony and opaque device-code ownership index together.
func (s *Store) Create(ctx context.Context, pairing helaxis.Pairing) error {
	payload, err := json.Marshal(pairing)
	if err != nil {
		return fmt.Errorf("encode helAxis device authorization: %w", err)
	}
	created, err := startDeviceScript.Run(ctx, s.rdb, []string{
		deviceStatePrefix + pairing.UserCode, deviceOwnerPrefix + pairing.DeviceDigest,
	}, string(payload), pairing.UserCode, int64(helaxis.PairingLifetime/time.Millisecond)).Int()
	if err != nil {
		return fmt.Errorf("store helAxis device authorization: %w", err)
	}
	if created != 1 {
		return helaxis.ErrAuthorizationUnavailable
	}
	return nil
}

// Pending reads a normalized user code and requires its current undecided state.
func (s *Store) Pending(ctx context.Context, userCode string, now time.Time) (helaxis.Pairing, error) {
	payload, err := s.rdb.Get(ctx, deviceStatePrefix+userCode).Bytes()
	if errors.Is(err, redis.Nil) {
		return helaxis.Pairing{}, helaxis.ErrDeviceCodeNotFound
	}
	if err != nil {
		return helaxis.Pairing{}, fmt.Errorf("read helAxis device authorization: %w", err)
	}
	var pairing helaxis.Pairing
	if err = json.Unmarshal(payload, &pairing); err != nil {
		return helaxis.Pairing{}, fmt.Errorf("decode helAxis device authorization: %w", err)
	}
	if !now.Before(pairing.ExpiresAt) {
		return helaxis.Pairing{}, helaxis.ErrDeviceCodeExpired
	}
	if pairing.Status != helaxis.StatusPending {
		return helaxis.Pairing{}, helaxis.ErrDeviceAlreadyApproved
	}
	return pairing, nil
}

// Approve atomically records a single browser decision and its native delivery payload.
func (s *Store) Approve(ctx context.Context, pairing helaxis.Pairing) error {
	payload, err := json.Marshal(pairing)
	if err != nil {
		return fmt.Errorf("encode helAxis approved pairing: %w", err)
	}
	approved, err := approveDeviceScript.Run(ctx, s.rdb, []string{
		deviceStatePrefix + pairing.UserCode,
		deviceReadyPrefix + pairing.DeviceDigest,
		deviceOwnerPrefix + pairing.DeviceDigest,
	}, string(payload)).Int()
	if err != nil {
		return fmt.Errorf("save helAxis device approval: %w", err)
	}
	switch approved {
	case 1:
		return nil
	case 2:
		return helaxis.ErrDeviceAlreadyApproved
	case 3:
		return helaxis.ErrDeviceCodeExpired
	default:
		return helaxis.ErrDeviceCodeNotFound
	}
}

// Consume returns an approved decision once or its current native polling state.
func (s *Store) Consume(ctx context.Context, digest string, now time.Time) (*helaxis.Pairing, string, error) {
	userCode, err := s.rdb.Get(ctx, deviceOwnerPrefix+digest).Result()
	if errors.Is(err, redis.Nil) {
		return nil, helaxis.StatusExpired, nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("read helAxis polling owner: %w", err)
	}
	payload, err := s.rdb.GetDel(ctx, deviceReadyPrefix+digest).Bytes()
	if errors.Is(err, redis.Nil) {
		status, statusErr := s.waitingStatus(ctx, digest, userCode, now)
		return nil, status, statusErr
	}
	if err != nil {
		return nil, "", fmt.Errorf("consume helAxis device authorization: %w", err)
	}
	var pairing helaxis.Pairing
	if err = json.Unmarshal(payload, &pairing); err != nil {
		return nil, "", fmt.Errorf("decode helAxis ready authorization: %w", err)
	}
	if !now.Before(pairing.ExpiresAt) {
		return nil, helaxis.StatusExpired, nil
	}
	if pairing.UserID <= 0 || (!pairing.AccountScoped && (pairing.Group == nil || pairing.Group.ID <= 0)) || pairing.DeviceDigest != digest {
		return nil, "", helaxis.ErrDeviceCodeNotFound
	}
	return &pairing, helaxis.StatusApproved, nil
}

// MarkConsumed publishes terminal delivery state before API Key creation begins.
func (s *Store) MarkConsumed(ctx context.Context, digest string) error {
	if err := s.rdb.Set(ctx, deviceClaimPrefix+digest, helaxis.StatusConsumed, helaxis.PairingLifetime).Err(); err != nil {
		return fmt.Errorf("record helAxis credential consumption: %w", err)
	}
	return nil
}

// waitingStatus distinguishes a pending decision from an already consumed result.
func (s *Store) waitingStatus(ctx context.Context, digest string, userCode string, now time.Time) (string, error) {
	consumed, err := s.rdb.Exists(ctx, deviceClaimPrefix+digest).Result()
	if err != nil {
		return "", fmt.Errorf("read helAxis exchange state: %w", err)
	}
	if consumed > 0 {
		return helaxis.StatusConsumed, nil
	}
	ready, err := s.rdb.Exists(ctx, deviceReadyPrefix+digest).Result()
	if err != nil {
		return "", fmt.Errorf("read helAxis ready state: %w", err)
	}
	if ready > 0 {
		// GETDEL can run immediately before the approval Lua script. The ready
		// record proves delivery remains available, so polling stays pending.
		return helaxis.StatusPending, nil
	}
	_, err = s.Pending(ctx, userCode, now)
	if err == nil {
		return helaxis.StatusPending, nil
	}
	if errors.Is(err, helaxis.ErrDeviceAlreadyApproved) {
		return helaxis.StatusConsumed, nil
	}
	if errors.Is(err, helaxis.ErrDeviceCodeNotFound) || errors.Is(err, helaxis.ErrDeviceCodeExpired) {
		return helaxis.StatusExpired, nil
	}
	return "", err
}
