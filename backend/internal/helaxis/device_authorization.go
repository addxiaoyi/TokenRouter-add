package helaxis

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TokenFlux/TokenRouter/internal/apikey"
	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
	"github.com/TokenFlux/TokenRouter/internal/protocol"
	"github.com/TokenFlux/TokenRouter/internal/routing"
)

// device_authorization.go pairs native desktop clients (helAxis, Magpie, and
// OpenCode) with authenticated website approvals through a generic OAuth-style
// device flow. helAxis grants durable account scope with permissions rebuilt on
// each gateway request. Magpie and OpenCode retain explicit personal group
// selection and their registered credential lifetimes. Only the polling client
// receives the resulting credential and configured protocol endpoints.
//
// Redis stores the device-code digest separately from the short human code.
// Approval atomically changes pending state before one polling request consumes
// that decision. Credential creation follows consumption, so an abandoned or
// repeated approval creates no API Key. A failed credential exchange requires a
// new pairing; existing request admission, billing, and website Key management
// continue to own the issued credential after the exchange completes.

// Pairing durations and Redis prefixes separate short-lived browser review
// state from opaque native polling capabilities and consumed delivery markers.
const (
	PairingLifetime  = 10 * time.Minute
	PollingInterval  = 3 * time.Second
	deviceCodeSize   = 32
	deviceCodeLength = 43
	userCodeSize     = 5
	StatusPending    = "pending"
	StatusApproved   = "approved"
	StatusExpired    = "expired"
	StatusConsumed   = "consumed"
)

var (
	// Authorization failures distinguish expired, completed, unavailable, and
	// malformed ceremonies while keeping device credentials outside error text.
	// Error codes keep their historical HELAXIS_* spelling for client
	// compatibility even though the messages now describe the generic flow.
	ErrDeviceCodeNotFound       = apperror.NotFound("HELAXIS_DEVICE_NOT_FOUND", "The device authorization request is unavailable")
	ErrDeviceCodeExpired        = apperror.New(410, "HELAXIS_DEVICE_EXPIRED", "The device authorization request expired; start again from your client")
	ErrDeviceAlreadyApproved    = apperror.Conflict("HELAXIS_DEVICE_COMPLETED", "The device authorization request is already completed")
	ErrInvalidClientName        = apperror.BadRequest("HELAXIS_CLIENT_INVALID", "The supported desktop clients are helAxis, Magpie, and OpenCode")
	ErrGroupNoChatModels        = apperror.BadRequest("HELAXIS_GROUP_NO_CHAT_MODELS", "The selected group has no chat models compatible with this client")
	ErrAuthorizationUnavailable = apperror.ServiceUnavailable("HELAXIS_AUTHORIZATION_UNAVAILABLE", "Device authorization is unavailable; try again")

	// clientChatProtocols lists client protocols supported by the native model
	// adapters. Groups expose only models intersecting this set and configured endpoints.
	clientChatProtocols = map[protocol.ProtocolID]struct{}{
		protocol.ProtocolAnthropicMessages:     {},
		protocol.ProtocolOpenAIResponses:       {},
		protocol.ProtocolResponsesCompact:      {},
		protocol.ProtocolOpenAIChatCompletions: {},
		protocol.ProtocolGeminiGenerateContent: {},
	}

	// supportedClients is the closed registry of desktop clients allowed to start
	// a device pairing. helAxis uses its account authorization page; Magpie and
	// OpenCode retain the generic page and a one-year group credential.
	supportedClients = []clientProfile{
		{name: "helAxis", verificationURI: "/helaxis/authorize", keyLifetimeDays: 30, accountScoped: true},
		{name: "Magpie", verificationURI: "/authorize", keyLifetimeDays: 365},
		{name: "OpenCode", verificationURI: "/authorize", keyLifetimeDays: 365},
	}
)

// clientProfile fixes one supported desktop client's canonical name, browser
// verification page, and authorization scope. Non-account credentials carry a
// bounded lifetime shown before approval.
type clientProfile struct {
	name            string // canonical client label stored on the pairing and Key
	verificationURI string // website path (below the frontend URL) for browser approval
	keyLifetimeDays int    // issued API Key validity in days
	accountScoped   bool   // helAxis authorizes the account and all current groups
}

// ProtocolBaseURLs maps supported client protocols to deployment-derived endpoints.
type ProtocolBaseURLs map[protocol.ProtocolID]string

// GroupChoice contains the selected group's current model choices and price metadata.
type GroupChoice struct {
	Prefix             string   `json:"prefix"`
	ID                 int64    `json:"id"`                             // persisted routing group
	Name               string   `json:"name"`                           // canonical group label
	DisplayName        string   `json:"display_name"`                   // localized display label
	RateMultiplier     float64  `json:"rate_multiplier"`                // configured group price factor
	UserRateMultiplier *float64 `json:"user_rate_multiplier,omitempty"` // effective account price override
	RoutingOnly        bool     `json:"routing_only"`                   // landed group sets pricing
	// Available and UnavailableReason determine whether the browser can approve
	// this group for a native chat client and explain disabled choices.
	Available         bool                             `json:"available"`                    // usable by the native chat adapter
	UnavailableReason string                           `json:"unavailable_reason,omitempty"` // stable disabled-state reason
	Models            []string                         `json:"models"`                       // nonnil request model identifiers
	ModelProtocols    map[string][]protocol.ProtocolID `json:"model_protocols"`              // client protocols per model
}

// Pairing retains the current decision and the client capability's digest.
type Pairing struct {
	ClientName    string       `json:"client_name"`              // canonical supported client label
	UserCode      string       `json:"user_code"`                // human-readable pairing identifier
	DeviceDigest  string       `json:"device_digest"`            // native capability storage key
	Status        string       `json:"status"`                   // pending or approved decision
	ExpiresAt     time.Time    `json:"expires_at"`               // absolute pairing deadline
	UserID        int64        `json:"user_id,omitempty"`        // approving personal account
	Group         *GroupChoice `json:"group,omitempty"`          // approved current group view
	AccountScoped bool         `json:"account_scoped,omitempty"` // account-level approval marker
}

// StartResult supplies website navigation and native-only polling information.
type StartResult struct {
	DeviceCode              string `json:"device_code"`               // client-held polling capability
	UserCode                string `json:"user_code"`                 // browser approval code
	VerificationURI         string `json:"verification_uri"`          // configured website approval page
	VerificationURIComplete string `json:"verification_uri_complete"` // approval address carrying the user code
	ExpiresIn               int64  `json:"expires_in"`                // pairing validity seconds
	Interval                int64  `json:"interval"`                  // native polling interval seconds
}

// Review contains public pending metadata and current account group choices.
type Review struct {
	ClientName      string        `json:"client_name"`       // canonical supported client label
	UserCode        string        `json:"user_code"`         // displayed approval code
	ExpiresAt       time.Time     `json:"expires_at"`        // absolute pairing deadline
	KeyLifetimeDays int           `json:"key_lifetime_days"` // issued credential validity disclosed for consent
	AccountScoped   bool          `json:"account_scoped"`    // approval covers all current groups
	Groups          []GroupChoice `json:"groups"`            // current personal group choices
}

// Credential is delivered once to the polling client's native process.
type Credential struct {
	AccessToken      string           `json:"access_token"`             // new gateway credential
	ExpiresAt        *time.Time       `json:"expires_at"`               // nil means permanent
	BaseURL          string           `json:"base_url"`                 // OpenAI/Responses endpoint retained for older clients
	ProtocolBaseURLs ProtocolBaseURLs `json:"protocol_base_urls"`       // configured endpoint for each supported protocol
	Group            *GroupChoice     `json:"group,omitempty"`          // legacy selected group view
	Groups           []GroupChoice    `json:"groups,omitempty"`         // all account-authorized groups
	AccountScoped    bool             `json:"account_scoped,omitempty"` // account-level credential marker
}

// StatusResult reports a pairing's state and carries its single credential delivery.
type StatusResult struct {
	Status     string      `json:"status"`               // pending, approved, expired, or consumed
	Credential *Credential `json:"credential,omitempty"` // native-only completed exchange
}

// Service owns pairing persistence and group-authorized credential issuance.
type Service struct {
	// Pairings, Keys, and Catalogue remain usable until the application stops
	// serving authorization routes; their lifecycle belongs to application assembly.
	Pairings  PairingStore                  // shared temporary authorization storage
	Keys      *apikey.APIKeyService         // existing Key permission and lifecycle service
	Catalogue *routing.RequestableCatalogue // current group model resolver
}

// PairingStore retains pending ceremonies and publishes each browser decision once.
type PairingStore interface {
	// Create saves a pending ceremony and its native capability index together.
	// A colliding code returns ErrAuthorizationUnavailable while preserving the
	// ceremony already stored under that code.
	Create(context.Context, Pairing) error
	// Pending reads a canonical user code and requires an undecided ceremony.
	// Missing, expired, and approved ceremonies return their corresponding domain
	// errors so browser requests receive the current state.
	Pending(context.Context, string, time.Time) (Pairing, error)
	// Approve publishes one decision while preserving the original ceremony deadline.
	// A competing approval returns ErrDeviceAlreadyApproved, and an expired or
	// missing ceremony returns its corresponding domain error.
	Approve(context.Context, Pairing) error
	// Consume removes an approved decision for the polling capability. A nonnil
	// pairing belongs to this exchange, while a nil pairing carries its pending,
	// expired, or consumed status.
	Consume(context.Context, string, time.Time) (*Pairing, string, error)
	// MarkConsumed publishes the terminal delivery marker before credential creation.
	// Storage errors stop the exchange so the caller can report that issuance
	// could not complete for this ceremony.
	MarkConsumed(context.Context, string) error
}

// lookupClient resolves a requested or stored client name to its profile.
// Matching ignores case and surrounding space, and the canonical profile name
// is what gets stored, displayed, and stamped on the issued Key.
func lookupClient(clientName string) (clientProfile, bool) {
	for _, profile := range supportedClients {
		if strings.EqualFold(strings.TrimSpace(clientName), profile.name) {
			return profile, true
		}
	}
	return clientProfile{}, false
}

// Start creates a short-lived ceremony for a supported native client. The
// caller passes configured public URLs; request Host values never determine
// where a user signs in or where the client sends credentials. The client's
// registered verification page decides where the browser approves the code.
func (s *Service) Start(ctx context.Context, clientName string, frontendURL string, now time.Time, accountScoped ...bool) (StartResult, error) {
	profile, ok := lookupClient(clientName)
	if !ok {
		return StartResult{}, ErrInvalidClientName
	}
	if len(accountScoped) > 0 && accountScoped[0] && !profile.accountScoped {
		return StartResult{}, apperror.BadRequest("HELAXIS_SCOPE_INVALID", "This client supports group authorization")
	}
	deviceBytes := make([]byte, deviceCodeSize)
	if _, err := rand.Read(deviceBytes); err != nil {
		return StartResult{}, fmt.Errorf("generate device code: %w", err)
	}
	deviceCode := base64.RawURLEncoding.EncodeToString(deviceBytes)
	userBytes := make([]byte, userCodeSize)
	if _, err := rand.Read(userBytes); err != nil {
		return StartResult{}, fmt.Errorf("generate approval code: %w", err)
	}
	encodedUserCode := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(userBytes)
	userCode := encodedUserCode[:4] + "-" + encodedUserCode[4:]
	digest := deviceDigest(deviceCode)
	pairing := Pairing{
		ClientName: profile.name, UserCode: userCode, DeviceDigest: digest,
		Status: StatusPending, ExpiresAt: now.Add(PairingLifetime),
		AccountScoped: profile.accountScoped && len(accountScoped) > 0 && accountScoped[0],
	}
	if err := s.Pairings.Create(ctx, pairing); err != nil {
		return StartResult{}, err
	}
	verificationURI := strings.TrimRight(frontendURL, "/") + profile.verificationURI
	return StartResult{
		DeviceCode: deviceCode, UserCode: userCode,
		VerificationURI:         verificationURI,
		VerificationURIComplete: verificationURI + "?user_code=" + userCode,
		ExpiresIn:               int64(PairingLifetime.Seconds()), Interval: int64(PollingInterval.Seconds()),
	}, nil
}

// Review loads an undecided request and current personal group choices.
// The authenticated account is used only for the choices and is rechecked when
// approval is submitted, so viewing a request does not reserve account authority.
func (s *Service) Review(ctx context.Context, userID int64, rawUserCode string, language string, protocolBaseURLs ProtocolBaseURLs, now time.Time) (Review, error) {
	pairing, err := s.pending(ctx, rawUserCode, now)
	if err != nil {
		return Review{}, err
	}
	profile, ok := lookupClient(pairing.ClientName)
	if !ok {
		return Review{}, ErrInvalidClientName
	}
	groups, err := s.groupChoices(ctx, userID, language, protocolBaseURLs, pairing.AccountScoped)
	if err != nil {
		return Review{}, err
	}
	if pairing.AccountScoped {
		for i := range groups {
			groups[i].Prefix = "g" + strconv.FormatInt(groups[i].ID, 10)
		}
	}
	keyLifetimeDays := profile.keyLifetimeDays
	if pairing.AccountScoped {
		keyLifetimeDays = 0
	}
	return Review{
		ClientName: profile.name, UserCode: pairing.UserCode, ExpiresAt: pairing.ExpiresAt,
		KeyLifetimeDays: keyLifetimeDays, AccountScoped: pairing.AccountScoped, Groups: groups,
	}, nil
}

// Approve atomically records one authenticated browser decision. Group choices
// are resolved again with current endpoint availability before the state
// transition, and competing browsers receive a completed response rather than
// replacing an already approved payer or group.
func (s *Service) Approve(ctx context.Context, userID int64, rawUserCode string, groupID int64, language string, protocolBaseURLs ProtocolBaseURLs, now time.Time, accountScoped ...bool) (GroupChoice, error) {
	pairing, err := s.pending(ctx, rawUserCode, now)
	if err != nil {
		return GroupChoice{}, err
	}
	wantsAccountScope := len(accountScoped) > 0 && accountScoped[0]
	profile, _ := lookupClient(pairing.ClientName)
	if wantsAccountScope != pairing.AccountScoped || (wantsAccountScope && (!profile.accountScoped || groupID != 0)) {
		return GroupChoice{}, apperror.BadRequest("HELAXIS_SCOPE_INVALID", "Approve the authorization scope requested by the device")
	}
	var group GroupChoice
	if !wantsAccountScope {
		group, err = s.selectedGroup(ctx, userID, groupID, language, protocolBaseURLs)
		if err != nil {
			return GroupChoice{}, err
		}
	} else {
		if _, err := s.groupChoices(ctx, userID, language, protocolBaseURLs, true); err != nil {
			return GroupChoice{}, err
		}
	}
	pairing.Status = StatusApproved
	pairing.UserID = userID
	pairing.AccountScoped = wantsAccountScope
	if !wantsAccountScope {
		pairing.Group = &group
	}
	if err := s.Pairings.Approve(ctx, pairing); err != nil {
		return GroupChoice{}, err
	}
	return group, nil
}

// Poll consumes a ready decision and creates its group credential with the
// approving client's registered lifetime.
// The ready payload is removed before Key creation, so a failed exchange requires
// a new pairing and a repeated poll never creates an additional credential.
func (s *Service) Poll(ctx context.Context, rawDeviceCode string, baseURL string, protocolBaseURLs ProtocolBaseURLs, now time.Time) (StatusResult, error) {
	if baseURL == "" || protocolBaseURLs[protocol.ProtocolOpenAIResponses] == "" {
		return StatusResult{}, ErrAuthorizationUnavailable
	}
	deviceCode := strings.TrimSpace(rawDeviceCode)
	decoded, err := base64.RawURLEncoding.DecodeString(deviceCode)
	if err != nil || len(deviceCode) != deviceCodeLength || len(decoded) != deviceCodeSize {
		return StatusResult{}, ErrDeviceCodeNotFound
	}
	digest := deviceDigest(deviceCode)
	pairing, status, err := s.Pairings.Consume(ctx, digest, now)
	if err != nil {
		return StatusResult{}, err
	}
	if pairing == nil {
		return StatusResult{Status: status}, nil
	}
	if pairing.UserID <= 0 || pairing.DeviceDigest != digest || (!pairing.AccountScoped && (pairing.Group == nil || pairing.Group.ID <= 0)) {
		return StatusResult{}, ErrDeviceCodeNotFound
	}
	profile, ok := lookupClient(pairing.ClientName)
	if !ok {
		return StatusResult{}, ErrInvalidClientName
	}
	var group GroupChoice
	var groups []GroupChoice
	if pairing.AccountScoped {
		groups, err = s.groupChoices(ctx, pairing.UserID, "", protocolBaseURLs, true)
		if err != nil {
			return StatusResult{}, err
		}
		for i := range groups {
			groups[i].Prefix = "g" + strconv.FormatInt(groups[i].ID, 10)
			if groups[i].Available {
				if group.ID == 0 {
					group = groups[i]
				}
			}
		}
	} else {
		group, err = s.selectedGroup(ctx, pairing.UserID, pairing.Group.ID, "", protocolBaseURLs)
		if err != nil {
			return StatusResult{}, err
		}
	}
	// Record consumption before database work begins; another native poll sees
	// the terminal marker while this request performs the sole credential creation.
	if err = s.Pairings.MarkConsumed(ctx, digest); err != nil {
		return StatusResult{}, err
	}
	var key *apikey.APIKey
	if pairing.AccountScoped {
		key, err = s.Keys.CreateHelAxisAccountKey(ctx, pairing.UserID)
	} else {
		expiresInDays := profile.keyLifetimeDays
		fallbackUnavailableGroup := false
		key, err = s.Keys.Create(ctx, pairing.UserID, apikey.CreateAPIKeyRequest{
			Name:  profile.name + " · " + group.DisplayName,
			Scope: "personal", GroupID: &group.ID,
			ExpiresInDays:                &expiresInDays,
			FallbackWhenGroupUnavailable: &fallbackUnavailableGroup,
		})
	}
	if err != nil {
		return StatusResult{}, err
	}
	if key == nil || (!pairing.AccountScoped && key.ExpiresAt == nil) || key.Key == "" {
		return StatusResult{}, ErrAuthorizationUnavailable
	}
	credential := &Credential{
		AccessToken: key.Key, ExpiresAt: key.ExpiresAt,
		BaseURL: strings.TrimRight(baseURL, "/"), ProtocolBaseURLs: protocolBaseURLs,
		Groups: groups, AccountScoped: pairing.AccountScoped,
	}
	if !pairing.AccountScoped {
		credential.Group = &group
	}
	return StatusResult{Status: StatusApproved, Credential: credential}, nil
}

// pending decodes a normalized short code and accepts only its undecided record.
func (s *Service) pending(ctx context.Context, rawUserCode string, now time.Time) (Pairing, error) {
	userCode, err := normalizeUserCode(rawUserCode)
	if err != nil {
		return Pairing{}, err
	}
	return s.Pairings.Pending(ctx, userCode, now)
}

// selectedGroup requires current personal group eligibility before returning model choices.
func (s *Service) selectedGroup(ctx context.Context, userID int64, groupID int64, language string, protocolBaseURLs ProtocolBaseURLs) (GroupChoice, error) {
	group, err := s.Keys.GetAvailableGroupForScope(ctx, userID, "personal", groupID)
	if err != nil {
		return GroupChoice{}, err
	}
	if group.ClaudeCodeOnly {
		return GroupChoice{}, apikey.ErrGroupNotAllowed
	}
	rates, err := s.Keys.GetUserGroupRates(ctx, userID)
	if err != nil {
		return GroupChoice{}, err
	}
	resolved := s.Catalogue.ResolveRequestableModels(ctx, &group.ID, "")
	if resolved.Err != nil {
		return GroupChoice{}, resolved.Err
	}
	choice := newGroupChoice(*group, language, protocolBaseURLs, resolved, rates)
	if !choice.Available {
		return GroupChoice{}, ErrGroupNoChatModels
	}
	return choice, nil
}

// groupChoices resolves currently permitted groups and their configured client models.
func (s *Service) groupChoices(ctx context.Context, userID int64, language string, protocolBaseURLs ProtocolBaseURLs, accountScoped bool) ([]GroupChoice, error) {
	groups, err := s.Keys.GetAvailableGroupsForScopeWithSubscription(ctx, userID, "personal", nil)
	if err != nil {
		return nil, err
	}
	rates, err := s.Keys.GetUserGroupRates(ctx, userID)
	if err != nil {
		return nil, err
	}
	prefetched, prefetchedOK, prefetchErr := s.Catalogue.Prefetch(ctx)
	if prefetchErr != nil {
		prefetchedOK = false
	}
	choices := make([]GroupChoice, 0, len(groups))
	for _, group := range groups {
		if group.ClaudeCodeOnly {
			if accountScoped {
				choice := newGroupChoice(group, language, protocolBaseURLs, routing.RequestableModelsResult{}, rates)
				choice.UnavailableReason = "client-restricted"
				choices = append(choices, choice)
			}
			continue
		}
		var resolved routing.RequestableModelsResult
		if prefetchedOK {
			providers := routing.ProvidersForGroup(prefetched, group.ID)
			resolved = s.Catalogue.ResolveRequestableModelsWithProviders(ctx, &group.ID, "", providers)
		} else {
			resolved = s.Catalogue.ResolveRequestableModels(ctx, &group.ID, "")
		}
		if resolved.Err != nil {
			return nil, resolved.Err
		}
		choices = append(choices, newGroupChoice(group, language, protocolBaseURLs, resolved, rates))
	}
	return choices, nil
}

// AccountGroups reloads every personal group currently permitted to an
// authorized HelAxis account and resolves the native model protocols. The
// result uses the same eligibility and catalogue path shown during approval.
func (s *Service) AccountGroups(ctx context.Context, userID int64, language string, protocolBaseURLs ProtocolBaseURLs) ([]GroupChoice, error) {
	groups, err := s.groupChoices(ctx, userID, language, protocolBaseURLs, true)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		groups[i].Prefix = "g" + strconv.FormatInt(groups[i].ID, 10)
	}
	return groups, nil
}

// newGroupChoice converts one resolved catalogue into the browser-safe group
// summary shared by review and selected-group authorization.
func newGroupChoice(group routing.Group, language string, protocolBaseURLs ProtocolBaseURLs, resolved routing.RequestableModelsResult, rates map[int64]float64) GroupChoice {
	localized, _ := routing.GroupDisplay(&group, language)
	name := localized.DisplayName
	if name == "" {
		name = group.Name
	}
	choice := GroupChoice{
		ID: group.ID, Name: group.Name, DisplayName: name,
		RateMultiplier: group.RateMultiplier, RoutingOnly: group.RoutingOnly,
		Available: true, Models: make([]string, 0, len(resolved.Models)),
		ModelProtocols: make(map[string][]protocol.ProtocolID, len(resolved.Models)),
	}
	if rate, ok := rates[group.ID]; ok {
		choice.UserRateMultiplier = &rate
	}
	for _, model := range resolved.Models {
		modelProtocols := clientModelProtocols(model.Protocols, protocolBaseURLs)
		if len(modelProtocols) == 0 {
			continue
		}
		choice.Models = append(choice.Models, model.ID)
		choice.ModelProtocols[model.ID] = modelProtocols
	}
	if len(choice.Models) == 0 {
		choice.Available = false
		choice.UnavailableReason = "no-chat-models"
	}
	return choice
}

// clientModelProtocols returns protocols supported by both the native adapter
// and the configured deployment endpoints. Empty metadata remains unavailable.
func clientModelProtocols(protocols []protocol.ProtocolID, protocolBaseURLs ProtocolBaseURLs) []protocol.ProtocolID {
	available := make([]protocol.ProtocolID, 0, len(protocols))
	for _, modelProtocol := range protocols {
		if _, supported := clientChatProtocols[modelProtocol]; !supported {
			continue
		}
		if protocolBaseURLs[modelProtocol] == "" {
			continue
		}
		available = append(available, modelProtocol)
	}
	return available
}

// normalizeUserCode accepts eight Base32 characters with an optional display dash.
func normalizeUserCode(raw string) (string, error) {
	code := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(code) != 8 {
		return "", ErrDeviceCodeNotFound
	}
	if _, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(code); err != nil {
		return "", ErrDeviceCodeNotFound
	}
	return code[:4] + "-" + code[4:], nil
}

// deviceDigest derives the opaque Redis lookup while keeping the native secret absent.
func deviceDigest(deviceCode string) string {
	digest := sha256.Sum256([]byte(deviceCode))
	return hex.EncodeToString(digest[:])
}
