package payment

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// tax_invoices.go admits eligible completed orders and recovers their original
// invoice applications. Buyer ownership and payment snapshots are checked before
// storage reserves the application under the payment order lock. That reservation
// supplies a stable request identity before sending buyer details, allowing the
// same request to survive browser cancellation, process restart and an upstream
// response that was lost after the tax invoice was issued.
//
// Workers acquire a bounded database lease and publish only through that lease.
// Responses must match the saved order, title and exact CNY amount. A transport
// failure preserves uncertainty and schedules another bounded observation; no
// failure path creates a replacement application. The deployment switch stops
// submission and synchronization while leaving owned saved records readable.

// These bounds limit one recovery pass and prevent frequent queries from moving
// unresolved applications ahead of older work indefinitely.
const (
	taxInvoiceBatch              = 20
	taxInvoiceDelay              = 30 * time.Second
	taxInvoiceMinimumAmountCents = 1000

	// Link issuance and file retrieval share one deadline inside the browser
	// client's thirty-second timeout so it can still receive a structured error.
	taxInvoicePreviewTimeout = 25 * time.Second

	// Bound the shared seller check so a slow provider cannot delay access
	// to saved invoices for the entire order page request timeout.
	taxInvoiceListTimeout = 4 * time.Second
)

// Invoice identifiers and buyer values follow the existing merchant API contract;
// validating them locally prevents persistently unprocessable applications.
var (
	taxInvoiceIdentity       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)
	taxInvoiceTrade          = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	taxInvoiceCanonicalTrade = regexp.MustCompile(`^[a-f0-9]{32}$`)
	taxInvoicePlatformTrade  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	taxInvoiceTaxID          = regexp.MustCompile(`^[A-Z0-9]{15,20}$`)
)

// TaxInvoices owns admission and recovery for one configured invoicing merchant.
type TaxInvoices struct {
	config TaxInvoiceConfig // immutable deployment merchant binding
	store  TaxInvoiceStore  // durable order and application persistence
	// gateway may be nil only in disabled deployments. Entry points check
	// enablement before creation, synchronization or file retrieval can use it.
	gateway          TaxInvoiceGateway                 // authenticated invoice transport boundary
	identityResolver TaxInvoicePaymentIdentityResolver // pinned provider identity lookup
	clock            func() time.Time                  // current UTC observation clock
}

// NewTaxInvoices validates enabled deployment identity before accepting work.
// Disabled services need only storage, so historical applications remain readable
// without secrets or a reachable provider; an enabled service requires all bindings.
func NewTaxInvoices(config TaxInvoiceConfig, store TaxInvoiceStore, gateway TaxInvoiceGateway) (*TaxInvoices, error) {
	if store == nil {
		return nil, errors.New("tax invoice storage is required")
	}
	if config.Enabled {
		endpoint, err := url.Parse(config.Endpoint)
		if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || !strings.HasSuffix(endpoint.Path, "/") {
			return nil, errors.New("invalid tax invoice endpoint")
		}
		if gateway == nil || !taxInvoiceIdentity.MatchString(config.MerchantID) || !taxInvoiceIdentity.MatchString(config.EpayPID) || !taxInvoiceIdentity.MatchString(config.ProviderInstanceID) {
			return nil, errors.New("complete tax invoice merchant binding is required")
		}
		if config.StarPayInstanceID != "" && (!taxInvoiceIdentity.MatchString(config.StarPayInstanceID) || config.StarPayInstanceID == config.ProviderInstanceID) {
			return nil, errors.New("StarPAY invoicing requires a distinct balance payment instance")
		}
	}
	return &TaxInvoices{config: config, store: store, gateway: gateway, clock: time.Now}, nil
}

// SetIdentityResolver connects the pinned StarPAY provider during application
// assembly. Set it before serving requests so balance orders can be matched
// against the receiving merchant's ledger.
func (s *TaxInvoices) SetIdentityResolver(resolver TaxInvoicePaymentIdentityResolver) {
	s.identityResolver = resolver
}

// View returns an owned application's saved state or checks a new application.
// Reading an existing application stays local so polling can show progress
// even while the seller service is unavailable.
func (s *TaxInvoices) View(ctx context.Context, orderID, userID int64) (*TaxInvoiceView, error) {
	order, invoice, err := s.store.Read(ctx, orderID, userID)
	if err != nil {
		return nil, err
	}
	if invoice != nil {
		return &TaxInvoiceView{Enabled: s.config.Enabled && s.sameBinding(invoice), Invoice: invoice}, nil
	}
	_, reason := s.admission(ctx, order)
	return &TaxInvoiceView{Enabled: s.config.Enabled, Eligible: reason == "", Reason: reason}, nil
}

// Summaries reports saved states and application candidates for one owned page.
// The payment query already supplies the checkout and refund facts. A single
// second query loads approvals and invoice bindings by order ID, so missing
// or foreign rows cannot be treated as fresh applications.
//
// Only locally eligible candidates share the merchant readiness call. Opening
// the form and submitting it still match StarPAY payments against the provider
// ledger individually. Existing applications use their saved state even when
// the seller check fails or the deployment has switched merchants.
func (s *TaxInvoices) Summaries(ctx context.Context, userID int64, orders []*Order) (map[int64]*TaxInvoiceSummary, error) {
	ids := make([]int64, 0, len(orders))
	for _, order := range orders {
		if order != nil && order.UserID == userID {
			ids = append(ids, order.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	store, ok := s.store.(TaxInvoiceListStore)
	if !ok {
		return nil, apperror.ServiceUnavailable("TAX_INVOICE_UNAVAILABLE", "Invoice summaries are unavailable")
	}
	facts, err := store.ListFacts(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	summaries := make(map[int64]*TaxInvoiceSummary, len(facts))
	var candidates []*TaxInvoiceSummary
	for _, order := range orders {
		if order == nil || order.UserID != userID {
			continue
		}
		entry, found := facts[order.ID]
		if !found {
			continue
		}
		summary := &TaxInvoiceSummary{Enabled: s.config.Enabled, Status: entry.Invoice.Status}
		summaries[order.ID] = summary
		if summary.Status != "" {
			summary.Enabled = s.config.Enabled && s.sameBinding(&entry.Invoice)
			summary.CanDownload = summary.Enabled && summary.Status == "ISSUED" && entry.HasDocument
			continue
		}
		summary.Reason = s.refusal(&TaxInvoiceOrder{Order: order, Approved: entry.Approved})
		if summary.Reason != "" {
			continue
		}
		if order.PaymentType == TypeStarPay && s.identityResolver == nil {
			summary.Reason = "payment_mapping_missing"
			continue
		}
		candidates = append(candidates, summary)
	}
	if len(candidates) == 0 {
		return summaries, nil
	}
	// Release the seller deadline as soon as the one readiness request
	// settles, before the handler starts writing the order page.
	checkCtx, cancel := context.WithTimeout(ctx, taxInvoiceListTimeout)
	ready := s.sellerReady(checkCtx)
	cancel()
	for _, summary := range candidates {
		summary.Eligible = ready
		if !ready {
			summary.Reason = "invoice_channel_unavailable"
		}
	}
	return summaries, nil
}

// Apply reserves immutable buyer details and attempts the original invoice request.
// Existing applications accept only the same buyer fields, even after a provider
// failure. Storage rechecks payment eligibility while holding the order lock before
// the first reservation becomes visible to the provider or another requester.
//
// The persisted UNKNOWN record is the recovery boundary. Once it exists, a network
// error returns that unresolved record instead of manufacturing a new request or
// claiming definite failure. Database errors remain explicit so callers know the
// latest observation could not be saved and can reread the durable record.
func (s *TaxInvoices) Apply(ctx context.Context, orderID, userID int64, buyer TaxInvoiceBuyer) (*TaxInvoiceView, error) {
	if err := validateTaxInvoiceBuyer(buyer); err != nil {
		return nil, err
	}
	order, existing, err := s.store.Read(ctx, orderID, userID)
	if err != nil {
		return nil, err
	}
	if !s.config.Enabled {
		return nil, apperror.Conflict("TAX_INVOICE_DISABLED", "Invoice applications are not enabled")
	}
	if existing != nil {
		if existing.BuyerType != buyer.BuyerType || existing.Title != buyer.Title || existing.TaxID != buyer.TaxID || existing.Email != buyer.Email {
			return nil, apperror.Conflict("TAX_INVOICE_BUYER_CONFLICT", "Invoice buyer details cannot be changed after submission")
		}
		if err = s.syncOne(ctx, existing); err != nil {
			return nil, err
		}
		return s.View(ctx, orderID, userID)
	}
	identity, reason := s.admission(ctx, order)
	switch reason {
	case "invoice_channel_unavailable":
		return nil, apperror.Conflict("TAX_INVOICE_CHANNEL", "The invoice channel is temporarily unavailable")
	case "payment_mapping_missing":
		return nil, apperror.Conflict("TAX_INVOICE_PAYMENT_MAPPING", "The payment could not be matched to the invoice ledger")
	case "":
		// Only a matched payment and an authorized seller can reserve the buyer's first application.
	default:
		return nil, apperror.Conflict("TAX_INVOICE_INELIGIBLE", "This order is not approved for invoicing")
	}
	now := s.clock().UTC()
	invoice := &TaxInvoice{
		ID: uuid.NewString(), RequestID: uuid.NewString(), OrderID: orderID, UserID: userID,
		TradeNo: identity.TradeNo, PlatformTradeNo: identity.PlatformOrderID, AmountCents: identity.AmountCents,
		BuyerType: buyer.BuyerType, Title: buyer.Title, TaxID: buyer.TaxID, Email: buyer.Email,
		Endpoint: s.config.Endpoint, MerchantID: s.config.MerchantID, EpayPID: s.config.EpayPID,
		ProviderInstanceID: *order.Order.ProviderInstanceID, SelfServiceEnabled: s.config.SelfServiceEnabled,
		Status: "UNKNOWN", UpdatedAt: now, NextSyncAt: now,
	}
	// Reserve repeats admission against the locked order so an intervening refund
	// or eligibility revocation cannot race this initial durable application.
	saved, err := s.store.Reserve(ctx, invoice, func(current *TaxInvoiceOrder) error {
		cents, valid := taxInvoiceCents(current.Order.PayAmount)
		if s.refusal(current) != "" || !valid || cents != invoice.AmountCents ||
			current.Order.PaymentTradeNo != invoice.PlatformTradeNo || current.Order.OutTradeNo != identity.MerchantOrderID ||
			current.Order.PaymentType != order.Order.PaymentType || *current.Order.ProviderInstanceID != invoice.ProviderInstanceID {
			return apperror.Conflict("TAX_INVOICE_INELIGIBLE", "Order eligibility changed before invoicing")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err = s.syncOne(ctx, saved); err != nil {
		return nil, err
	}
	return s.View(ctx, orderID, userID)
}

// admission checks the same seller and payment facts when opening a buyer form
// and before submitting it. Only locally eligible orders reach the signed
// readiness endpoint. The merchant check sends no buyer or order information.
//
// A failed lookup returns a public refusal reason and leaves the order available
// for a later read. Reserve repeats local checks under the order lock, keeping
// both network queries outside the transaction that competes with refunds.
func (s *TaxInvoices) admission(ctx context.Context, order *TaxInvoiceOrder) (*TaxInvoicePaymentIdentity, string) {
	if reason := s.refusal(order); reason != "" {
		return nil, reason
	}
	if !s.sellerReady(ctx) {
		return nil, "invoice_channel_unavailable"
	}
	identity, err := s.resolvePaymentIdentity(ctx, order.Order)
	if err != nil {
		return nil, "payment_mapping_missing"
	}
	return identity, ""
}

// sellerReady checks the merchant once for either a page or an individual
// application. Missing support and upstream errors both suspend new requests
// while leaving saved applications available to their owners.
func (s *TaxInvoices) sellerReady(ctx context.Context) bool {
	seller, ok := s.gateway.(TaxInvoiceReadiness)
	if !ok {
		return false
	}
	ready, err := seller.CanRequest(ctx)
	return err == nil && ready
}

// resolvePaymentIdentity selects the PerPay ledger reference for a completed
// payment. EasyPay callbacks already carry that reference for both WeChat Pay
// and Alipay. A balance callback carries a separate StarPAY platform order ID.
//
// Query the pinned account and require the same local business number, platform
// ID, receiving merchant, paid state and amount before using the returned ledger
// number. A mismatch keeps the buyer's order available for reconciliation.
func (s *TaxInvoices) resolvePaymentIdentity(ctx context.Context, order *Order) (*TaxInvoicePaymentIdentity, error) {
	if order == nil {
		return nil, errors.New("payment order is missing")
	}
	amount, valid := taxInvoiceCents(order.PayAmount)
	if !valid {
		return nil, errors.New("invalid payment amount")
	}
	if order.PaymentType != TypeStarPay {
		return &TaxInvoicePaymentIdentity{
			PlatformOrderID: order.PaymentTradeNo, TradeNo: order.PaymentTradeNo,
			MerchantOrderID: order.OutTradeNo, AmountCents: amount, Status: ProviderStatusPaid,
		}, nil
	}
	if s.identityResolver == nil {
		return nil, errors.New("starpay invoice identity resolver is unavailable")
	}
	identity, err := s.identityResolver.ResolveTaxInvoicePaymentIdentity(ctx, order)
	if err != nil || identity == nil || identity.PlatformOrderID != order.PaymentTradeNo || identity.MerchantOrderID != order.OutTradeNo || identity.Status != ProviderStatusPaid {
		return nil, errors.New("starpay invoice identity does not match the payment order")
	}
	if identity.AmountCents != amount || !taxInvoiceCanonicalTrade.MatchString(identity.TradeNo) || identity.TradeNo == order.PaymentTradeNo {
		return nil, errors.New("starpay invoice identity amount or trade number is invalid")
	}
	pid, parseErr := strconv.ParseInt(s.config.EpayPID, 10, 64)
	if parseErr != nil || identity.ReceiverMerchantID != pid {
		return nil, errors.New("starpay invoice merchant identity differs")
	}
	return identity, nil
}

// Sync processes one bounded page of due applications using their original IDs.
// Callers schedule passes and cancel their context during shutdown. Individual
// persistence errors are collected while other due applications can still progress.
func (s *TaxInvoices) Sync(ctx context.Context) error {
	if !s.config.Enabled {
		return nil
	}
	rows, err := s.store.Due(ctx, s.config, s.clock().UTC(), taxInvoiceBatch)
	if err != nil {
		return err
	}
	var failures []error
	for _, invoice := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = s.syncOne(ctx, invoice); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Preview retrieves an issued invoice under the same ownership and binding
// checks as File. The caller receives the PDF only after the provider verifies
// the document, with a single deadline covering all upstream requests.
func (s *TaxInvoices) Preview(ctx context.Context, orderID, userID int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, taxInvoicePreviewTimeout)
	// Release the shared deadline promptly after either step fails or the
	// document is ready for delivery.
	defer cancel()
	link, invoiceNo, err := s.invoiceFile(ctx, orderID, userID)
	if err != nil {
		return nil, err
	}
	reader, ok := s.gateway.(TaxInvoicePDFReader)
	if !ok {
		return nil, apperror.ServiceUnavailable("TAX_INVOICE_UNAVAILABLE", "Invoice previews are unavailable")
	}
	pdf, err := reader.ReadInvoicePDF(ctx, link, invoiceNo)
	if err != nil {
		// Transport errors can contain the document token, so expose only a
		// fixed invoice error to the HTTP layer.
		return nil, apperror.ServiceUnavailable("TAX_INVOICE_UNAVAILABLE", "The invoice file is temporarily unavailable")
	}
	return pdf, nil
}

// File requests a short-lived document only for an owned issued application.
// The upstream revalidates issuance before returning its URL. A disabled or
// changed merchant binding prevents requests using the wrong provider account.
func (s *TaxInvoices) File(ctx context.Context, orderID, userID int64) (string, error) {
	link, _, err := s.invoiceFile(ctx, orderID, userID)
	return link, err
}

// invoiceFile pairs the fresh download link with the invoice number from the
// same owned record. Preview uses the stored number to verify an official
// export destination without accepting a number from the browser or redirect.
func (s *TaxInvoices) invoiceFile(ctx context.Context, orderID, userID int64) (string, string, error) {
	_, invoice, err := s.store.Read(ctx, orderID, userID)
	if err != nil {
		return "", "", err
	}
	if invoice == nil || invoice.Status != "ISSUED" || invoice.InvoiceNo == "" || invoice.RemoteID == "" {
		return "", "", apperror.Conflict("TAX_INVOICE_NOT_ISSUED", "The invoice is not available for download")
	}
	if !s.config.Enabled || !s.sameBinding(invoice) {
		return "", "", apperror.Conflict("TAX_INVOICE_DISABLED", "Invoice downloads are not enabled for this merchant")
	}
	link, err := s.gateway.Files(ctx, invoice.RemoteID)
	if err != nil {
		// Download failures use a fixed public error because upstream diagnostics
		// can contain short-lived document tokens or customer information.
		return "", "", apperror.ServiceUnavailable("TAX_INVOICE_UNAVAILABLE", "The invoice file is temporarily unavailable")
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" || len(link) > 4096 {
		return "", "", apperror.ServiceUnavailable("TAX_INVOICE_UNAVAILABLE", "The invoice file is temporarily unavailable")
	}
	return link, invoice.InvoiceNo, nil
}

// syncOne claims a due record before contacting the captured merchant binding.
// Creation recovery reuses the exact request when no remote ID was received;
// otherwise it performs only a query. Every response must match the immutable
// buyer, order, amount and application identities before local publication.
//
// A failed or cancelled call keeps the previous status and records a safe error.
// Saving uses a separate bounded context because cancellation may occur after
// upstream issuance. If that save fails, the lease expires and a later worker
// recovers the unchanged request instead of guessing that nothing was issued.
func (s *TaxInvoices) syncOne(ctx context.Context, invoice *TaxInvoice) error {
	if !s.config.Enabled || !s.sameBinding(invoice) || !taxInvoicePending(invoice.Status) {
		return nil
	}
	claimedInvoice, claimed, err := s.store.Claim(ctx, invoice.ID, s.clock().UTC())
	if err != nil || !claimed {
		return err
	}
	invoice = claimedInvoice
	var remote *TaxInvoiceRemote
	// An absent remote ID means the create response was never accepted locally.
	// Replaying its saved request lets upstream idempotency recover that same invoice.
	if invoice.RemoteID == "" {
		remote, err = s.gateway.Create(ctx, invoice)
	} else {
		remote, err = s.gateway.Query(ctx, invoice.RemoteID)
	}
	// Failed transport or mismatched response identity leaves the saved status
	// unchanged, preventing an uncertain request from becoming an apparent definite failure.
	invoice.ErrorCode = "invoice_response_unavailable"
	if err == nil && validTaxInvoiceRemote(invoice, remote) {
		invoice.RemoteID = remote.ID
		invoice.Status = remote.Status
		invoice.InvoiceNo = remote.InvoiceNo
		invoice.ErrorCode = remote.ErrorCode
	}
	invoice.UpdatedAt = s.clock().UTC()
	invoice.NextSyncAt = invoice.UpdatedAt.Add(taxInvoiceDelay)
	// Preserve the provider observation even when the browser disconnects after
	// issuance; the bounded save still yields promptly during application shutdown.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = s.store.Save(saveCtx, invoice); err != nil {
		return fmt.Errorf("save tax invoice observation: %w", err)
	}
	return nil
}

// sameBinding reports whether recovery still targets the captured seller account.
func (s *TaxInvoices) sameBinding(invoice *TaxInvoice) bool {
	instanceID := s.config.ProviderInstanceID
	if invoice.PlatformTradeNo != "" && invoice.PlatformTradeNo != invoice.TradeNo {
		instanceID = s.config.StarPayInstanceID
	}
	return instanceID != "" && invoice.Endpoint == s.config.Endpoint && invoice.MerchantID == s.config.MerchantID && invoice.EpayPID == s.config.EpayPID && invoice.ProviderInstanceID == instanceID
}

// refusal derives admission from the configured policy and verified payment facts.
// Missing snapshot values are rejected rather than assigned compatibility defaults.
// Self-service skips only separate per-order approval. It still requires one
// completed payment with matching merchant identity, refund state, and amount.
//
// Both payment rails must match the merchant and currency captured at checkout.
// EasyPay stores the invoice ledger number directly. StarPAY stores a platform
// order ID that the pinned balance provider resolves before reservation.
func (s *TaxInvoices) refusal(observation *TaxInvoiceOrder) string {
	if !s.config.Enabled {
		return "disabled"
	}
	if observation == nil || observation.Order == nil {
		return "order_unavailable"
	}
	o := observation.Order
	if o.Status != OrderStatusCompleted || o.PaidAt == nil {
		return "payment_unconfirmed"
	}
	if o.RefundAmount != 0 || o.RefundAt != nil || o.RefundRequestedAt != nil {
		return "refund_conflict"
	}
	if !observation.Approved && !s.config.SelfServiceEnabled {
		return "financial_approval_required"
	}
	snapshot := PsOrderProviderSnapshot(o)
	providerType := GetBasePaymentType(o.PaymentType)
	if snapshot == nil || (providerType != TypeAlipay && providerType != TypeWxpay && providerType != TypeStarPay) ||
		((providerType == TypeAlipay || providerType == TypeWxpay) && snapshot.ProviderKey != TypeEasyPay) ||
		(providerType == TypeStarPay && snapshot.ProviderKey != TypeStarPay) {
		return "payment_source_unsupported"
	}
	expectedInstanceID := s.config.ProviderInstanceID
	if providerType == TypeStarPay {
		expectedInstanceID = s.config.StarPayInstanceID
	}
	if expectedInstanceID == "" || o.ProviderKey == nil || o.ProviderInstanceID == nil || *o.ProviderInstanceID != expectedInstanceID {
		return "payment_merchant_mismatch"
	}
	if ((providerType == TypeAlipay || providerType == TypeWxpay) && *o.ProviderKey != TypeEasyPay) || (providerType == TypeStarPay && *o.ProviderKey != TypeStarPay) {
		return "payment_merchant_mismatch"
	}
	if snapshot.ProviderInstanceID != expectedInstanceID || snapshot.MerchantID != s.config.EpayPID {
		return "payment_merchant_mismatch"
	}
	if snapshot.Currency != "CNY" {
		return "currency_unsupported"
	}
	if providerType == TypeStarPay {
		if !taxInvoicePlatformTrade.MatchString(o.PaymentTradeNo) {
			return "payment_mapping_missing"
		}
	} else if !taxInvoiceCanonicalTrade.MatchString(o.PaymentTradeNo) {
		return "payment_mapping_missing"
	}
	amountCents, valid := taxInvoiceCents(o.PayAmount)
	if !valid {
		return "payment_amount_invalid"
	}
	if amountCents <= taxInvoiceMinimumAmountCents {
		return "payment_amount_below_invoice_minimum"
	}
	return ""
}

// taxInvoiceCents converts exact two-decimal gateway money into bounded CNY cents.
// Nonfinite, fractional-cent and out-of-range values fail instead of silently
// rounding the customer's credited balance into an invoice amount.
func taxInvoiceCents(amount float64) (int64, bool) {
	// Gateway currency uses one hundred minor units per yuan.
	cents := amount * 100
	rounded := math.Round(cents)
	// Float storage may retain binary representation noise, but never an extra
	// decimal cent; the tolerance only covers arithmetic on two-decimal money.
	// The upper bound also remains exact in the upstream JavaScript number format.
	if math.IsNaN(cents) || math.IsInf(cents, 0) || cents < 1 || cents > 9007199254740991 || math.Abs(cents-rounded) > 0.000001 {
		return 0, false
	}
	return int64(rounded), true
}

// validateTaxInvoiceBuyer rejects incomplete or noncanonical immutable customer details.
// It does not trim supplied values because silently changing them would weaken
// later comparison with the exact saved application and signed upstream request.
func validateTaxInvoiceBuyer(buyer TaxInvoiceBuyer) error {
	invalid := apperror.BadRequest("TAX_INVOICE_BUYER_INVALID", "Enter valid invoice buyer details")
	if !utf8.ValidString(buyer.Title) || strings.TrimSpace(buyer.Title) != buyer.Title || buyer.Title == "" || utf8.RuneCountInString(buyer.Title) > 160 || strings.IndexFunc(buyer.Title, unicode.IsControl) >= 0 {
		return invalid
	}
	if buyer.BuyerType == "ORGANIZATION" {
		if !taxInvoiceTaxID.MatchString(buyer.TaxID) {
			return invalid
		}
	} else if buyer.BuyerType != "INDIVIDUAL" || buyer.TaxID != "" {
		return invalid
	}
	// The upstream encrypts the email in a bounded field; count UTF-8 bytes
	// rather than runes so a locally accepted address fits that storage contract.
	address, err := mail.ParseAddress(buyer.Email)
	if err != nil || address.Address != buyer.Email || len(buyer.Email) > 214 || strings.TrimSpace(buyer.Email) != buyer.Email {
		return invalid
	}
	_, domain, _ := strings.Cut(buyer.Email, "@")
	if !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") {
		return invalid
	}
	return nil
}

// taxInvoicePending identifies observations requiring bounded recovery of the original request.
func taxInvoicePending(status string) bool {
	return status == "UNKNOWN" || status == "PROCESSING" || status == "REVERSING"
}

// validTaxInvoiceRemote checks correspondence before trusting an upstream observation.
// Issued invoices require a number, and unfinished invoices cannot contain one.
// A saved remote identity must never change during polling or recovery. Request
// ID, trade number, buyer title and exact CNY cents must also match the reserved
// application before any status can advance. Definite failure requires a known
// error code because accepting an unfamiliar failure would release refund
// protection while the original issuance could still be unresolved upstream.
func validTaxInvoiceRemote(saved *TaxInvoice, remote *TaxInvoiceRemote) bool {
	if remote == nil {
		return false
	}
	if _, err := uuid.Parse(remote.ID); err != nil {
		return false
	}
	if saved.RemoteID != "" && saved.RemoteID != remote.ID {
		return false
	}
	if saved.RequestID != remote.RequestID || saved.TradeNo != remote.TradeNo || saved.Title != remote.Title || saved.AmountCents != remote.AmountCents {
		return false
	}
	if remote.ErrorCode != "" && !taxInvoiceIdentity.MatchString(remote.ErrorCode) {
		return false
	}
	switch remote.Status {
	case "UNKNOWN", "PROCESSING":
		return remote.InvoiceNo == ""
	case "FAILED":
		// Only documented pre-submission or verified issuer failures release the
		// refund lock; an unfamiliar failure label remains an uncertain outcome.
		knownFailure := remote.ErrorCode == "invoice_not_submitted" || remote.ErrorCode == "wechat_param_error" || remote.ErrorCode == "wechat_no_auth" || remote.ErrorCode == "wechat_rule_limit" || remote.ErrorCode == "wechat_issue_failed"
		return remote.InvoiceNo == "" && knownFailure
	case "ISSUED":
		return taxInvoiceTrade.MatchString(remote.InvoiceNo)
	case "REVERSING", "REVERSED":
		return remote.InvoiceNo == "" || taxInvoiceTrade.MatchString(remote.InvoiceNo)
	default:
		return false
	}
}
