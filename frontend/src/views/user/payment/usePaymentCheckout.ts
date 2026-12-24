import { computed, ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { usePaymentStore } from '@/stores/payment'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import type {
  BillingInfo,
  CheckoutInfoResponse,
  CreateOrderResult,
  OrderType,
  PaymentOrder,
  SubscriptionPlan,
} from '@/api/payment.types'
import { extractApiErrorMessage, extractI18nErrorMessage } from '@/utils/apiError'
import { isMobileDevice } from '@/utils/device'
import {
  PAYMENT_RECOVERY_STORAGE_KEY,
  buildCreateOrderPayload,
  clearPaymentRecoverySnapshot,
  decidePaymentLaunch,
  getVisibleMethods,
  normalizeVisibleMethod,
  readPaymentRecoverySnapshot,
  type PaymentRecoverySnapshot,
  writePaymentRecoverySnapshot,
} from '@/utils/payment/paymentFlow'
import { buildPaymentErrorToastMessage, describePaymentScenarioError } from './paymentUx'
import {
  hasWechatResumeQuery,
  parseWechatResumeRoute,
  stripWechatResumeQuery,
} from './paymentWechatResume'

/**
 * usePaymentCheckout.ts owns order creation, browser payment launch, and local
 * recovery for the purchase page. Checkout replies select hosted redirects,
 * embedded SDK pages, QR waiting, or WeChat authorization while the page keeps
 * the editable amount, plan, and billing details.
 *
 * An accepted order stays in the purchase summary. Buyers explicitly open a
 * wallet or cashier when the gateway requires it. WeChat authorization
 * carries selection in its return URL, and its resume query is removed before
 * another create request. Mobile gateway failures can create a desktop QR order;
 * only a QR reply becomes the displayed recovery state for that attempt.
 * Unconfirmed hosted creation keeps the committed order in the waiting panel
 * with no cashier link until its signed callback resolves payment.
 */

/** CheckoutInputs supplies reactive selection and billing data owned by the page. */
interface CheckoutInputs {
  checkout: Ref<CheckoutInfoResponse> // loaded checkout configuration
  selectedMethod: Ref<string> // selected visible method
  selectedPlan: Ref<SubscriptionPlan | null> // selected subscription plan
  amount: Ref<number | null> // entered recharge amount
  /**
   * buildStripeBillingInfo reads the page draft at request creation time and
   * returns undefined when the selected method does not use Stripe billing.
   */
  buildStripeBillingInfo: () => BillingInfo | undefined // normalized billing details
}

/**
 * usePaymentCheckout creates the purchase page's submission and recovery state.
 * Call restorePayment after loading available methods, then await the WeChat
 * resume operation before applying ordinary plan query selection. Browser SDK
 * destinations own their own polling and cleanup after navigation.
 *
 * The returned refs drive the existing waiting panel. Completion clears stored
 * recovery before account refresh while the receipt remains in place. Callers
 * retain ownership of selection and
 * supply billing values at the moment each request is constructed.
 */
export function usePaymentCheckout(inputs: CheckoutInputs) {
  // Inputs retain page-owned purchase and billing selection; stores, router, and local refs
  // below own the corresponding submission and recovery work.
  const { checkout, selectedMethod, selectedPlan, amount, buildStripeBillingInfo } = inputs
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const authStore = useAuthStore()
  const paymentStore = usePaymentStore()
  const subscriptionStore = useSubscriptionStore()
  const appStore = useAppStore()
  const validAmount = computed(() => amount.value ?? 0)
  const visibleMethods = computed(() => getVisibleMethods(checkout.value.methods))
  const submitting = ref(false)
  const errorMessage = ref('')
  const errorHintMessage = ref('')
  const resumingOrderId = ref<number | null>(null)
  const continuedOrder = ref(false)
  const paymentPhase = ref<'select' | 'authorize' | 'paying'>('select')
  const wechatAuthorizeUrl = ref('')
  // Keep the signed WeChat invocation in memory only for this order.
  const payWithWechat = ref<(() => Promise<void>) | null>(null)

  /**
   * CreateOrderOptions carries authorization return data and retry state for order creation.
   */
  interface CreateOrderOptions {
    openid?: string // WeChat authorized user identifier
    wechatResumeToken?: string // backend resume intent token
    paymentType?: string // requested visible method override
    isResume?: boolean // authorization resume caller marker
    mobileQrFallbackAttempted?: boolean // desktop retry already attempted
  }

  /**
   * WeixinJSBridgeLike describes the payment invocation exposed by the WeChat browser.
   */
  interface WeixinJSBridgeLike {
    /** invoke starts a named WeChat action and reports its callback result. */
    invoke(
      action: string,
      payload: Record<string, unknown>,
      callback: (result: Record<string, unknown>) => void,
    ): void
  }

  /**
   * emptyPaymentState creates an unselected checkout snapshot for the waiting panel. Zero
   * identifiers and empty destination fields represent the selection phase; persistence
   * skips this state because it has no order identifier.
   */
  function emptyPaymentState(): PaymentRecoverySnapshot {
    return {
      orderId: 0,
      amount: 0,
      qrCode: '',
      expiresAt: '',
      paymentType: '',
      payUrl: '',
      outTradeNo: '',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 0,
      orderType: '',
      paymentMode: '',
      resumeToken: '',
      alipayMobilePrecreateDeepLink: false,
      createdAt: 0,
    }
  }

  /**
   * getWeixinJSBridge reads the optional WeChat bridge installed on window.
   */
  function getWeixinJSBridge(): WeixinJSBridgeLike | undefined {
    return (
      window as Window & {
        WeixinJSBridge?: WeixinJSBridgeLike // optional browser WeChat bridge
      }
    ).WeixinJSBridge
  }

  /**
   * waitForWeixinJSBridge waits for a bridge readiness event or the timeout in milliseconds.
   * An already installed bridge resolves immediately. The two supported readiness event
   * names and the timer share a completion guard, so whichever finishes first removes both
   * listeners and cancels the timer. Timeout reads the bridge again before returning null
   * because installation may have happened without an observed readiness event. Callers
   * treat null as an unavailable JSAPI environment.
   */
  function waitForWeixinJSBridge(timeoutMs = 4000): Promise<WeixinJSBridgeLike | null> {
    const existing = getWeixinJSBridge()
    if (existing) return Promise.resolve(existing)

    return new Promise((resolve) => {
      // Readiness events and the deadline can arrive together; the first completion releases
      // both listeners and the timer.
      let settled = false
      /**
       * finish accepts the first bridge readiness or timeout result and resolves the
       * waiting promise. The settled flag changes before listener removal and timer
       * cancellation, so another queued readiness callback sees completion immediately.
       * Both event names and the deadline share this operation because each can
       * observe the same installed bridge. Callers pass null when the event or
       * timeout fires before a bridge is available.
       */
      const finish = (bridge: WeixinJSBridgeLike | null) => {
        if (settled) return
        settled = true
        document.removeEventListener('WeixinJSBridgeReady', handleReady)
        document.removeEventListener('onWeixinJSBridgeReady', handleReady)
        window.clearTimeout(timer)
        resolve(bridge)
      }
      /** handleReady samples the bridge installed by the browser readiness event. */
      const handleReady = () => finish(getWeixinJSBridge() ?? null)
      const timer = window.setTimeout(() => finish(getWeixinJSBridge() ?? null), timeoutMs)
      document.addEventListener('WeixinJSBridgeReady', handleReady, false)
      document.addEventListener('onWeixinJSBridgeReady', handleReady, false)
    })
  }

  /**
   * invokeWechatJsapiPayment waits for WeChat readiness and invokes its payment action.
   * Missing readiness throws WECHAT_JSAPI_UNAVAILABLE; bridge callback values resolve as a
   * record, with a missing value represented by an empty record.
   */
  async function invokeWechatJsapiPayment(
    payload: Record<string, unknown>,
  ): Promise<Record<string, unknown>> {
    const bridge = await waitForWeixinJSBridge()
    if (!bridge) {
      throw new Error('WECHAT_JSAPI_UNAVAILABLE')
    }
    return new Promise((resolve) => {
      bridge.invoke('getBrandWCPayRequest', payload, (result) => resolve(result || {}))
    })
  }

  // The waiting snapshot belongs to this checkout instance and is replaced as one value when a launch is accepted or reset.
  const paymentState = ref<PaymentRecoverySnapshot>(emptyPaymentState())

  /**
   * persistRecoverySnapshot writes an identified order to browser local storage. Server-side
   * execution and the empty selection state are skipped; storage failures propagate to the
   * checkout operation that owns recovery.
   */
  function persistRecoverySnapshot(snapshot: PaymentRecoverySnapshot) {
    if (typeof window === 'undefined' || !snapshot.orderId) return
    writePaymentRecoverySnapshot(window.localStorage, snapshot, PAYMENT_RECOVERY_STORAGE_KEY)
  }

  // Release browser recovery once the order settles or is dismissed.
  function removeRecoverySnapshot(orderId?: number) {
    if (typeof window === 'undefined') return
    if (orderId) {
      const saved = readPaymentRecoverySnapshot(
        window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY),
      )
      if (saved && saved.orderId !== orderId) return
    }
    clearPaymentRecoverySnapshot(window.localStorage, PAYMENT_RECOVERY_STORAGE_KEY)
  }

  /**
   * resetPayment returns checkout to selection and discards its stored recovery entry. The
   * matching order identity protects an unrelated checkout in another browser tab.
   */
  function resetPayment() {
    if (paymentState.value.orderId) removeRecoverySnapshot(paymentState.value.orderId)
    continuedOrder.value = false
    wechatAuthorizeUrl.value = ''
    payWithWechat.value = null
    paymentPhase.value = 'select'
    paymentState.value = emptyPaymentState()
  }

  /**
   * buildWechatOAuthAuthorizeUrl adds the selected purchase to the OAuth return destination.
   * The outer authorization URL keeps its existing parameters, while its redirect parameter
   * carries the visible method, order type, optional plan, and positive amount. Relative
   * URLs resolve against the current origin, and the nested destination is serialized as a
   * path and query. Invalid URLs return their trimmed input so the existing browser
   * navigation path can handle the value.
   */
  function buildWechatOAuthAuthorizeUrl(
    authorizeUrl: string,
    context: {
      paymentType: string // visible payment method code

      orderType: OrderType // balance or subscription purchase

      planId?: number // selected subscription plan identifier

      orderAmount: number // requested purchase amount
    },
  ): string {
    const normalizedUrl = authorizeUrl.trim()
    if (!normalizedUrl || typeof window === 'undefined') {
      return normalizedUrl
    }

    try {
      const targetUrl = new URL(normalizedUrl, window.location.origin)
      const redirectPath = targetUrl.searchParams.get('redirect') || '/purchase'
      const redirectUrl = new URL(redirectPath, window.location.origin)
      const paymentType =
        normalizeVisibleMethod(context.paymentType) || context.paymentType.trim() || 'wxpay'

      redirectUrl.searchParams.set('payment_type', paymentType)
      redirectUrl.searchParams.set('order_type', context.orderType)

      if (context.planId) {
        redirectUrl.searchParams.set('plan_id', String(context.planId))
      } else {
        redirectUrl.searchParams.delete('plan_id')
      }

      if (context.orderAmount > 0) {
        redirectUrl.searchParams.set('amount', String(context.orderAmount))
      } else {
        redirectUrl.searchParams.delete('amount')
      }

      targetUrl.searchParams.set('redirect', `${redirectUrl.pathname}${redirectUrl.search}`)
      return targetUrl.toString()
    } catch {
      // Invalid URL parsing leaves the supplied authorization destination intact so navigation
      // can still follow the gateway response.
      return normalizedUrl
    }
  }

  /**
   * onPaymentDone clears checkout selection after the waiting panel is dismissed.
   * Subscription orders also refresh active subscriptions in the background; a failed
   * refresh leaves the store's current list available.
   */
  function onPaymentDone() {
    const wasSubscription = paymentState.value.orderType === 'subscription'
    resetPayment()
    selectedPlan.value = null
    if (wasSubscription) {
      // Refresh failure leaves the current subscription store visible while dismissal or
      // result navigation continues independently.
      subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
    }
  }

  // The panel keeps the receipt visible while account balances refresh in place.
  function onPaymentSuccess() {
    void authStore.refreshUser().catch((err: unknown) => {
      appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
    })
    if (paymentState.value.orderType === 'subscription') {
      void subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
    }
  }

  // Dismissal returns to the editor, settlement alone releases the recovery entry.
  function onPaymentSettled() {
    payWithWechat.value = null
    removeRecoverySnapshot(paymentState.value.orderId)
  }

  /**
   * createOrder creates an order and executes the launch action chosen from its reply.
   * Callers validate editable billing data before calling. Resume options can supply an
   * authorization token or OpenID and override the selected method. If the selection is
   * cleared while a subscription check is pending, the missing method stops order creation.
   * The waiting state is published and persisted before opening a payment destination.
   *
   * The panel verifies JSAPI replies on this order. A cancelled handoff can be
   * retried without creating a second order. Creation failures retain the existing
   * mobile QR fallback.
   */
  async function createOrder(
    orderAmount: number,
    orderType: OrderType,
    planId?: number,
    options: CreateOrderOptions = {},
  ) {
    const requestType =
      normalizeVisibleMethod(options.paymentType || selectedMethod.value) ||
      options.paymentType ||
      selectedMethod.value
    if (!requestType) return
    submitting.value = true
    errorMessage.value = ''
    errorHintMessage.value = ''
    try {
      const payload = buildCreateOrderPayload({
        amount: orderAmount,
        paymentType: requestType,
        orderType,
        planId,
        origin: typeof window !== 'undefined' ? window.location.origin : '',
        isMobile: isMobileDevice(),
        isWechatBrowser:
          typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
        billingInfo: buildStripeBillingInfo(),
        forceQRCode: !!(
          checkout.value.alipay_force_qrcode && normalizeVisibleMethod(requestType) === 'alipay'
        ),
        mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
      })
      if (options.openid) {
        payload.openid = options.openid
      }
      if (options.wechatResumeToken) {
        payload.wechat_resume_token = options.wechatResumeToken
      }

      const result = (await paymentStore.createOrder(payload)) as CreateOrderResult & {
        resume_token?: string // public order recovery token
      }
      const visibleMethod = normalizeVisibleMethod(requestType) || requestType
      // The Stripe button leaves wallet selection to Payment Element; a wallet button supplies
      // its wallet identifier to the embedded page.
      const stripeMethod =
        visibleMethod === 'stripe' ? '' : visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
      // A client secret needs an embedded payment route, while hosted Checkout replies retain
      // their supplied URL in the launch decision.
      const stripeRouteUrl =
        result.client_secret && visibleMethod !== 'airwallex'
          ? router.resolve({
              path: '/payment/stripe',
              query: {
                order_id: String(result.order_id),
                client_secret: result.client_secret,
                method: stripeMethod || undefined,
                resume_token: result.resume_token || undefined,
              },
            }).href
          : ''
      const airwallexRouteUrl =
        result.client_secret && result.intent_id
          ? router.resolve({
              path: '/payment/airwallex',
              query: {
                order_id: String(result.order_id),
                out_trade_no: result.out_trade_no || undefined,
                resume_token: result.resume_token || undefined,
              },
            }).href
          : ''
      const decision = decidePaymentLaunch(result, {
        visibleMethod,
        orderType,
        isMobile: isMobileDevice(),
        isWechatBrowser:
          typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
        forceQRCode: !!(checkout.value.alipay_force_qrcode && visibleMethod === 'alipay'),
        mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
        stripePopupUrl: stripeRouteUrl,
        stripeRouteUrl,
        airwallexRouteUrl,
      })

      if (decision.kind === 'wechat_oauth' && decision.oauth?.authorize_url) {
        wechatAuthorizeUrl.value = buildWechatOAuthAuthorizeUrl(decision.oauth.authorize_url, {
          paymentType: visibleMethod,
          orderType,
          planId,
          orderAmount,
        })
        paymentPhase.value = 'authorize'
        return
      }

      if (decision.kind === 'unhandled') {
        applyScenarioError({ reason: 'UNHANDLED_PAYMENT_SCENARIO' }, visibleMethod)
        return
      }

      // Publish and persist the accepted order before navigation so returning to checkout can
      // recover the same waiting state.
      paymentState.value = decision.paymentState
      paymentPhase.value = 'paying'
      persistRecoverySnapshot(decision.recovery)

      // Cashier URLs and SDK routes are offered by the panel after a deliberate click.
      if (decision.kind === 'wechat_jsapi' && decision.jsapi) {
        const bridgePayload = decision.jsapi as Record<string, unknown>
        const orderId = decision.paymentState.orderId
        payWithWechat.value = async () => {
          if (submitting.value || paymentState.value.orderId !== orderId) return
          submitting.value = true
          try {
            const reply = await invokeWechatJsapiPayment(bridgePayload)
            if (paymentState.value.orderId !== orderId) return
            const message = String(reply.err_msg || '').toLowerCase()
            if (message.includes('cancel')) {
              appStore.showInfo(t('payment.qr.cancelled'))
            } else if (message && !message.includes('ok')) {
              applyScenarioError({ reason: 'WECHAT_JSAPI_FAILED', message }, visibleMethod)
            } else {
              // Only the order poll can confirm that money was received.
              payWithWechat.value = null
            }
          } catch (err: unknown) {
            if (!applyScenarioError(err, visibleMethod)) {
              appStore.showError(t('payment.errors.wechatJsapiUnavailable'))
            }
          } finally {
            submitting.value = false
          }
        }
      }
    } catch (err: unknown) {
      const apiErr = err as Record<string, unknown>
      if (apiErr.reason === 'TOO_MANY_PENDING') {
        const metadata = apiErr.metadata as Record<string, unknown> | undefined
        errorMessage.value = t('payment.errors.tooManyPending', { max: metadata?.max || '' })
        errorHintMessage.value = ''
      } else if (apiErr.reason === 'PAYMENT_CREATE_UNCONFIRMED') {
        const metadata = apiErr.metadata as Record<string, unknown> | undefined
        const orderId = Number(metadata?.order_id)
        // Recovery belongs to the submitted method even if the buyer changes selection
        // while the create request is waiting for the gateway's response.
        const method = requestType
        errorMessage.value = t(
          method === 'starpay'
            ? 'payment.starpay.creationUnconfirmed'
            : 'payment.crypto.creationUnconfirmed',
        )
        errorHintMessage.value = ''
        if (Number.isSafeInteger(orderId) && orderId > 0) {
          // An uncertain gateway reply still names a committed local order. Enter its
          // waiting panel instead of submitting another checkout for the same purchase.
          paymentState.value = {
            ...emptyPaymentState(),
            orderId,
            amount: Number(metadata?.amount) || orderAmount,
            payAmount: Number(metadata?.pay_amount) || orderAmount,
            currency: String(metadata?.currency || ''),
            outTradeNo: String(metadata?.out_trade_no || ''),
            expiresAt: String(metadata?.expires_at || ''),
            paymentType: method,
            orderType,
            paymentMode: 'popup',
            createdAt: Date.now(),
          }
          persistRecoverySnapshot(paymentState.value)
          paymentPhase.value = 'paying'
          return
        }
      } else if (apiErr.reason === 'CANCEL_RATE_LIMITED') {
        errorMessage.value = t('payment.errors.cancelRateLimited')
        errorHintMessage.value = ''
      } else if (
        await attemptMobileQrFallback(err, {
          orderAmount,
          orderType,
          planId,
          paymentType: requestType,
          attempted: options.mobileQrFallbackAttempted === true,
        })
      ) {
        return
      } else {
        const handled = applyScenarioError(
          err,
          normalizeVisibleMethod(options.paymentType || selectedMethod.value) ||
            selectedMethod.value,
        )
        if (!handled) {
          errorMessage.value = extractI18nErrorMessage(
            err,
            t,
            'payment.errors',
            extractApiErrorMessage(err, t('payment.result.failed')),
          )
          errorHintMessage.value = ''
        }
        if (handled) {
          return
        }
      }
      appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
    } finally {
      submitting.value = false
    }
  }

  /**
   * MobileQrFallbackContext retains the purchase identity during a mobile QR retry.
   */
  interface MobileQrFallbackContext {
    orderAmount: number // requested purchase amount
    orderType: OrderType // balance or subscription purchase
    planId?: number // selected subscription plan identifier
    paymentType: string // requested visible method override
    attempted: boolean // desktop retry already attempted
  }

  /**
   * shouldFallbackToDesktopQr reports whether a mobile failure permits a desktop QR retry.
   * An already attempted retry is rejected, and only listed WeChat or Alipay failures
   * qualify; unrelated providers keep their normal error handling.
   */
  function shouldFallbackToDesktopQr(
    err: unknown,
    paymentMethod: string,
    attempted: boolean,
  ): boolean {
    if (attempted || !isMobileDevice()) {
      return false
    }

    const normalizedMethod = normalizeVisibleMethod(paymentMethod) || paymentMethod
    const reason =
      typeof err === 'object' && err && 'reason' in err && typeof err.reason === 'string'
        ? err.reason
        : ''
    const message =
      err instanceof Error
        ? err.message
        : typeof err === 'object' && err && 'message' in err && typeof err.message === 'string'
          ? err.message
          : ''
    const normalizedMessage = message.toLowerCase()

    if (normalizedMethod === 'wxpay') {
      return (
        reason === 'WECHAT_H5_NOT_AUTHORIZED' ||
        reason === 'WECHAT_PAYMENT_MP_NOT_CONFIGURED' ||
        reason === 'WECHAT_JSAPI_FAILED' ||
        reason === 'PAYMENT_GATEWAY_ERROR' ||
        reason === 'UNHANDLED_PAYMENT_SCENARIO' ||
        normalizedMessage.includes('weixinjsbridge is unavailable') ||
        normalizedMessage.includes('wechat_jsapi_unavailable')
      )
    }

    if (normalizedMethod === 'alipay') {
      return reason === 'PAYMENT_GATEWAY_ERROR' || reason === 'UNHANDLED_PAYMENT_SCENARIO'
    }

    return false
  }

  /**
   * attemptMobileQrFallback requests a desktop-style order after an eligible mobile failure.
   * It receives the original amount, order type, and plan so the replacement checkout refers
   * to the same intended purchase. Only a QR waiting decision with a nonempty QR payload is
   * accepted.
   *
   * The retry clears current error text, replaces the waiting state, and persists recovery
   * before warning the user. Unsupported replies and retry errors return false, leaving the
   * caller to report the initiating failure through its normal scenario or API message
   * handling.
   */
  async function attemptMobileQrFallback(
    err: unknown,
    context: MobileQrFallbackContext,
  ): Promise<boolean> {
    if (!shouldFallbackToDesktopQr(err, context.paymentType, context.attempted)) {
      return false
    }

    try {
      const visibleMethod = normalizeVisibleMethod(context.paymentType) || context.paymentType
      const payload = buildCreateOrderPayload({
        amount: context.orderAmount,
        paymentType: visibleMethod,
        orderType: context.orderType,
        planId: context.planId,
        origin: typeof window !== 'undefined' ? window.location.origin : '',
        isMobile: false,
        isWechatBrowser: false,
        billingInfo: buildStripeBillingInfo(),
      })
      const result = (await paymentStore.createOrder(payload)) as CreateOrderResult & {
        resume_token?: string // public order recovery token
      }
      const stripeMethod = visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
      // Desktop retries still supply embedded Stripe routing data; hosted URLs are resolved by
      // decidePaymentLaunch before the QR-only acceptance check.
      const stripeRouteUrl = result.client_secret
        ? router.resolve({
            path: '/payment/stripe',
            query: {
              order_id: String(result.order_id),
              client_secret: result.client_secret,
              method: stripeMethod,
              resume_token: result.resume_token || undefined,
            },
          }).href
        : ''
      const decision = decidePaymentLaunch(result, {
        visibleMethod,
        orderType: context.orderType,
        isMobile: false,
        isWechatBrowser: false,
        stripePopupUrl: stripeRouteUrl,
        stripeRouteUrl,
      })

      if (decision.kind !== 'qr_waiting' || !decision.paymentState.qrCode) {
        return false
      }

      errorMessage.value = ''
      errorHintMessage.value = ''
      // Publish and persist the accepted order before navigation so returning to checkout can
      // recover the same waiting state.
      paymentState.value = decision.paymentState
      paymentPhase.value = 'paying'
      persistRecoverySnapshot(decision.recovery)
      appStore.showWarning(t('payment.errors.mobilePaymentFallbackToQr'))
      return true
    } catch {
      // A failed QR retry reports false so its caller retains the initiating mobile error and
      // the existing error-message precedence.
      return false
    }
  }

  /**
   * applyScenarioError publishes a recognized provider and browser-specific failure message.
   * Unrecognized failures clear these fields and return false so the caller can use its
   * generic API error path.
   */
  function applyScenarioError(err: unknown, paymentMethod: string): boolean {
    const descriptor = describePaymentScenarioError(err, {
      paymentMethod,
      isMobile: isMobileDevice(),
      isWechatBrowser:
        typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
    })
    if (!descriptor) {
      errorMessage.value = ''
      errorHintMessage.value = ''
      return false
    }
    errorMessage.value = t(descriptor.messageKey)
    errorHintMessage.value = descriptor.hintKey ? t(descriptor.hintKey) : ''
    appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
    return true
  }

  /**
   * resumeWechatPaymentFromQuery restores a purchase selection from WeChat return
   * parameters. It updates visible method and any available amount or plan, then removes
   * authorization parameters through router.replace before creating another order. Token-
   * based resume passes zero amount because the backend resolves the saved intent; OpenID-
   * based resume requires a positive amount. Removing the query first prevents the same
   * authorization values from being consumed again by a subsequent page initialization.
   */
  async function resumeWechatPaymentFromQuery() {
    const resume = parseWechatResumeRoute(route.query, checkout.value.plans, validAmount.value)
    if (!resume) {
      return
    }

    selectedMethod.value = resume.paymentType
    if (resume.orderType === 'balance' && resume.orderAmount > 0) {
      amount.value = resume.orderAmount
    }
    if (resume.orderType === 'subscription' && resume.planId) {
      selectedPlan.value = checkout.value.plans.find((plan) => plan.id === resume.planId) ?? null
    }

    // Consume authorization parameters before another create call, so a later route
    // initialization cannot replay these credentials from its query.
    await router.replace({ path: route.path, query: stripWechatResumeQuery(route.query) })

    if (resume.wechatResumeToken) {
      await createOrder(0, resume.orderType, resume.planId, {
        wechatResumeToken: resume.wechatResumeToken,
        paymentType: resume.paymentType,
        isResume: true,
      })
      return
    }

    if (resume.orderAmount > 0 && resume.openid) {
      await createOrder(resume.orderAmount, resume.orderType, resume.planId, {
        openid: resume.openid,
        paymentType: resume.paymentType,
        isResume: true,
      })
    }
  }

  // A login, method change or different trade can invalidate browser recovery.
  // Only a fresh read of the signed-in buyer's original order enables payment.
  async function continuePayment(listed: PaymentOrder): Promise<boolean> {
    if (submitting.value || paymentPhase.value !== 'select') return false
    submitting.value = true
    resumingOrderId.value = listed.id
    try {
      const { data: order } = await paymentAPI.getOrder(listed.id)
      if (
        order.id !== listed.id ||
        order.user_id !== authStore.user?.id ||
        order.out_trade_no !== listed.out_trade_no ||
        order.order_type !== 'balance' ||
        order.status !== 'PENDING' ||
        !(Date.parse(order.expires_at) > Date.now())
      ) {
        appStore.showInfo(t('payment.qr.orderChanged'))
        return false
      }
      const method = normalizeVisibleMethod(order.payment_type) || order.payment_type
      const saved = readPaymentRecoverySnapshot(
        window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY),
      )
      const previous =
        saved &&
        saved.orderId === order.id &&
        saved.orderType === 'balance' &&
        saved.outTradeNo &&
        saved.outTradeNo === order.out_trade_no &&
        (normalizeVisibleMethod(saved.paymentType) || saved.paymentType) === method
          ? saved
          : emptyPaymentState()
      // Keep SDK details only for a matching local checkout. Wallet links and
      // QR content otherwise come directly from the authenticated order detail.
      const snapshot: PaymentRecoverySnapshot = {
        ...previous,
        orderId: order.id,
        orderType: order.order_type,
        outTradeNo: order.out_trade_no,
        amount: order.amount,
        payAmount: order.pay_amount,
        currency: order.currency || previous.currency,
        paymentType: method,
        expiresAt: order.expires_at,
        qrCode: order.qr_code || previous.qrCode,
        payUrl: order.pay_url || previous.payUrl,
        createdAt: Date.parse(order.created_at),
      }
      if (snapshot.payUrl || snapshot.qrCode) persistRecoverySnapshot(snapshot)
      continuedOrder.value = true
      paymentState.value = snapshot
      paymentPhase.value = 'paying'
      return true
    } catch (err: unknown) {
      appStore.showError(
        extractI18nErrorMessage(err, t, 'payment.errors', t('payment.qr.pendingLoadFailed')),
      )
      return false
    } finally {
      resumingOrderId.value = null
      submitting.value = false
    }
  }

  // Leave the order payable and keep its original recovery details when switching orders.
  function backToPending() {
    continuedOrder.value = false
    paymentState.value = emptyPaymentState()
    paymentPhase.value = 'select'
  }

  // Normal pending recharges appear in the buyer list. Preserve explicit gateway
  // returns and already-settling orders so their existing status panel can finish.
  async function restorePayment() {
    if (typeof window === 'undefined') return
    if (hasWechatResumeQuery(route.query)) {
      removeRecoverySnapshot()
      return
    }
    const resumeToken =
      typeof route.query.resume_token === 'string' ? route.query.resume_token : undefined
    const restored = readPaymentRecoverySnapshot(
      window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY),
      { resumeToken },
    )
    if (!restored) {
      removeRecoverySnapshot()
      return
    }
    let order: PaymentOrder
    try {
      order = (await paymentAPI.getOrder(restored.orderId)).data
    } catch (err: unknown) {
      appStore.showError(
        extractI18nErrorMessage(err, t, 'payment.errors', t('payment.qr.pendingLoadFailed')),
      )
      return
    }
    if (
      order.user_id !== authStore.user?.id ||
      order.id !== restored.orderId ||
      (restored.outTradeNo && order.out_trade_no !== restored.outTradeNo)
    )
      return
    if (order.status === 'PENDING') {
      if (!(Date.parse(order.expires_at) > Date.now())) return
      restored.expiresAt = order.expires_at
      if (!resumeToken && order.order_type === 'balance' && !checkout.value.balance_disabled) return
    } else if (
      ['PROCESSING', 'PAID', 'RECHARGING', 'COMPLETED', 'FAILED', 'EXPIRED', 'CANCELLED'].includes(
        order.status,
      )
    ) {
      restored.qrCode = ''
      restored.payUrl = ''
    } else {
      removeRecoverySnapshot(restored.orderId)
      return
    }
    paymentState.value = restored
    paymentPhase.value = 'paying'
    const restoredMethod =
      normalizeVisibleMethod(restored.paymentType) ||
      (visibleMethods.value[restored.paymentType] ? restored.paymentType : '')
    if (restoredMethod) selectedMethod.value = restoredMethod
  }
  return {
    submitting,
    errorMessage,
    errorHintMessage,
    paymentPhase,
    paymentState,
    wechatAuthorizeUrl,
    payWithWechat,
    resetPayment,
    onPaymentDone,
    onPaymentSuccess,
    onPaymentSettled,
    createOrder,
    continuePayment,
    resumingOrderId,
    continuedOrder,
    backToPending,
    restorePayment,
    resumeWechatPaymentFromQuery,
  }
}
