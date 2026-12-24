<template>
  <AppLayout hide-page-heading>
    <!-- Integrated architectural masthead: display title + live vault trajectory on left, underline tabs on right. -->
    <header
      v-content-reveal
      class="mb-4 flex flex-col gap-2 border-b border-black/[0.09] pb-2 dark:border-white/[0.09] md:mb-7 md:flex-row md:items-end md:justify-between md:gap-5 md:pb-5 md:pt-2"
    >
      <div class="min-w-0">
        <h1
          class="font-display text-3xl font-light tracking-[-0.04em] text-[color:var(--tr-color-text)] sm:text-4xl"
        >
          {{ t('nav.buySubscription') }}
        </h1>
        <div
          class="mt-2 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm text-gray-500 dark:text-dark-400"
        >
          <span class="hidden md:inline">{{ t('purchase.description') }}</span>
          <span
            v-if="authStore.user"
            class="inline-flex flex-wrap items-baseline gap-1.5 border-black/[0.12] dark:border-white/[0.14] md:border-l md:pl-4"
          >
            <span class="text-xs">{{ t('redeem.currentBalance') }}</span>
            <span
              class="font-serif text-base font-normal tabular-nums text-[color:var(--tr-color-text)]"
            >
              {{ formatBalanceAmount(currentUserBalance, { fractionDigits: 2 }) }}
            </span>
            <template
              v-if="
                paymentPhase === 'select' &&
                !isSubscriptionCheckout &&
                showRechargeRate &&
                creditedAmount > 0
              "
            >
              <span class="text-xs opacity-50" aria-hidden="true">→</span>
              <span
                class="font-serif text-base font-medium tabular-nums text-emerald-700 dark:text-emerald-400"
              >
                {{
                  formatBalanceAmount(currentUserBalance + displayedCreditedAmount, {
                    fractionDigits: 2,
                  })
                }}
              </span>
            </template>
          </span>
        </div>
      </div>

      <div
        v-if="
          !checkoutLoadFailed &&
          tabs.length > 1 &&
          !selectedPlan &&
          !(loading && directPlanCheckout)
        "
        role="tablist"
        class="flex shrink-0 items-stretch gap-2 md:gap-6"
        :aria-busy="loading"
      >
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          role="tab"
          :aria-selected="(loading ? requestedTab : activeTab) === tab.key"
          :disabled="loading || submitting || paymentPhase !== 'select'"
          class="relative inline-flex min-h-11 min-w-0 flex-1 flex-wrap items-center justify-center gap-x-2 gap-y-1 py-2 text-sm font-medium md:min-h-0 md:flex-auto md:flex-nowrap md:whitespace-nowrap md:pb-2.5 md:pt-0"
          :class="
            (loading ? requestedTab : activeTab) === tab.key
              ? 'text-[color:var(--tr-color-text)]'
              : 'text-gray-500 hover:text-[color:var(--tr-color-text)] dark:text-dark-400'
          "
          @click="activeTab = tab.key"
        >
          <span>{{ tab.label }}</span>
          <span
            v-if="tab.key === 'subscription' && checkout.plans.length > 0"
            class="badge-success inline-flex items-center gap-1 rounded-compact px-1.5 py-0.5 text-xs font-medium"
          >
            <Icon name="gift" size="xs" class="translate-y-px" :animate-on-hover="false" />
            <ShinyText
              :text="t('payment.subscriptionSavingsBadge')"
              color="currentColor"
              shine-color="#ffffff"
              :speed="2.0"
              :delay="2.8"
              :shine-width="48"
              :softness="0.75"
              direction="right"
              pause-on-hover
            />
          </span>
          <span
            v-if="(loading ? requestedTab : activeTab) === tab.key"
            class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-[var(--tr-color-brand)]"
            aria-hidden="true"
          />
        </button>
      </div>
    </header>
    <!-- The app-main flex column supplies alignment; automatic side margins would shrink checkout and misalign it with the page heading. -->
    <div
      class="purchase-viewport relative w-full"
      :class="{ 'pb-24 md:pb-0': isEPUSDTSelected && paymentPhase === 'select' }"
      :style="{ '--purchase-direction': activeTab === 'subscription' ? 1 : -1 }"
    >
      <MotionTransition name="purchase-slide" :css="!loading" mode="out-in">
        <div :key="activeTab" class="w-full space-y-4">
          <PurchaseSkeleton
            v-if="loading"
            :plans="requestedTab === 'subscription' && !directPlanCheckout"
            :plan-checkout="directPlanCheckout"
          />
          <LoadErrorState
            v-else-if="checkoutLoadFailed"
            class="card"
            :message="t('payment.checkoutUnavailable')"
            @retry="loadCheckout"
          />
          <template v-else>
            <section
              v-if="pendingOwner && (pendingRecharges.length || pendingFailed || pendingLoading)"
              v-content-reveal
              class="rounded-surface border border-black/10 bg-white/50 px-4 py-2 dark:border-white/10 dark:bg-white/[0.035]"
              :aria-busy="pendingLoading"
              aria-labelledby="pending-recharge-heading"
            >
              <div class="flex items-center justify-between gap-3">
                <h2
                  id="pending-recharge-heading"
                  class="flex items-center gap-2 text-sm font-semibold"
                >
                  <Icon name="clock" size="sm" class="text-primary-600 dark:text-primary-400" />
                  {{ t('payment.qr.pendingRecharges') }}
                </h2>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm gap-1.5 max-sm:min-h-11"
                  :disabled="pendingLoading || submitting"
                  @click="reloadPending"
                >
                  <Icon name="refresh" size="sm" />{{
                    pendingLoading ? t('common.loading') : t('common.refresh')
                  }}
                </button>
              </div>
              <p
                v-if="pendingFailed"
                role="alert"
                class="py-2 text-sm text-amber-700 dark:text-amber-300"
                >{{ t('payment.qr.pendingLoadFailed') }}</p
              >
              <div
                v-for="order in pendingRecharges"
                :key="order.id"
                class="mt-2 grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-t border-black/[0.08] pt-3 pb-1 dark:border-white/10 md:grid-cols-[minmax(0,1fr)_auto_auto] md:gap-x-6"
              >
                <div class="min-w-0">
                  <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                    <strong class="text-lg tabular-nums">{{
                      formatPaymentAmount(order.pay_amount, order.currency, localeCode)
                    }}</strong>
                    <span class="text-sm">{{
                      t('payment.methods.' + order.payment_type, order.payment_type)
                    }}</span>
                  </div>
                  <p class="mt-1 break-all font-mono text-xs text-gray-500 dark:text-dark-300">{{
                    order.out_trade_no || '#' + order.id
                  }}</p>
                </div>
                <p class="text-xs text-gray-500 dark:text-dark-300 max-md:col-start-1">
                  {{ t('payment.qr.expiresIn') }}
                  <time
                    :datetime="order.expires_at"
                    class="ml-1 font-semibold tabular-nums text-amber-700 dark:text-amber-300"
                    >{{ remainingTime(order) }}</time
                  >
                </p>
                <button
                  type="button"
                  class="btn btn-primary min-h-11 max-md:col-start-2 max-md:row-span-2 max-md:row-start-1"
                  :disabled="submitting"
                  :aria-label="t('payment.qr.continuePayment') + ' #' + order.id"
                  @click="resumeRecharge(order)"
                >
                  {{
                    resumingOrderId === order.id
                      ? t('common.processing')
                      : t('payment.qr.continuePayment')
                  }}
                </button>
              </div>
            </section>
            <template
              v-if="paymentPhase === 'select' && activeTab === 'subscription' && !selectedPlan"
            >
              <PluginPageContent
                v-if="hasPartnerSubscription"
                class="purchase-partner-subscription"
                plugin-id="helstare.partner"
                subpath="subscribe"
                audience="user"
              />
              <div
                v-if="!hasPartnerSubscription && checkout.plans.length === 0"
                class="card empty-state"
              >
                <div
                  class="mb-4 flex h-12 w-12 items-center justify-center rounded-full border border-black/[0.08] dark:border-white/[0.10]"
                >
                  <Icon name="gift" size="lg" class="text-gray-400 dark:text-dark-500" />
                </div>
                <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('payment.noPlans') }}</p>
              </div>
              <section
                v-else-if="checkout.plans.length > 0"
                class="subscription-pricing"
                :aria-label="t('payment.selectPlan')"
              >
                <!-- Responsive PricingPlans grid widens gaps when a discounted or active plan scales up. -->
                <PricingPlans class="subscription-plan-grid" :count="checkout.plans.length">
                  <SubscriptionPlanCard
                    v-for="plan in checkout.plans"
                    :key="plan.id"
                    :plan="plan"
                    :active-subscriptions="activeSubscriptions"
                    @select="selectPlan"
                  />
                </PricingPlans>
              </section>

              <!-- Active subscriptions sit below an architectural hairline separating them from the plan comparison gallery. -->
              <section
                v-if="activeSubscriptions.length > 0"
                data-testid="purchase-active-subscriptions"
                class="mt-10 space-y-4 border-t border-black/[0.08] pt-8 dark:border-white/[0.08]"
              >
                <div class="flex items-center justify-between gap-4">
                  <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{
                    t('payment.activeSubscription')
                  }}</h2>
                  <router-link to="/subscriptions" class="shrink-0 text-sm text-link">
                    {{ t('subscriptionProgress.viewAll') }}
                  </router-link>
                </div>
                <SubscriptionUsageList
                  :subscriptions="activeSubscriptions"
                  class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3"
                  item-class="card p-4"
                />
              </section>

              <PaymentHelpNote
                v-if="hasHelpContent"
                :image-url="checkout.help_image_url"
                :html="renderedHelpText"
                @preview="previewImage = $event"
              />
            </template>

            <!-- Recharge unavailable state. -->
            <div
              v-else-if="
                paymentPhase === 'select' && activeTab === 'recharge' && enabledMethods.length === 0
              "
              class="card empty-state"
            >
              <div
                class="mb-4 flex h-12 w-12 items-center justify-center rounded-full border border-black/[0.08] dark:border-white/[0.10]"
              >
                <Icon name="creditCard" size="lg" class="text-gray-400 dark:text-dark-500" />
              </div>
              <p class="text-sm text-gray-500 dark:text-dark-400">{{
                t('payment.notAvailable')
              }}</p>
            </div>

            <!--
              Horological Treasury Triptych: at xl viewports, Valuation Slide-Rule, Urushi Tourbillon
              Dial, and Engraved Obsidian Pass stand side-by-side in one single-screen installation.
            -->
            <div
              v-else
              class="grid grid-cols-1 gap-5 md:grid-cols-[minmax(0,1fr)_19rem] md:items-start md:gap-7 lg:grid-cols-[minmax(0,1fr)_20.5rem] lg:gap-8 xl:grid-cols-[minmax(0,1fr)_21.5rem] xl:gap-10"
            >
              <!-- A restored order has a recorded charge but no editable checkout draft. -->
              <section
                v-if="resumedOrder"
                class="hidden space-y-4 rounded-surface border border-black/10 p-6 dark:border-white/10 md:block"
              >
                <h2 class="text-lg font-medium">{{ t('payment.orderSummary') }}</h2>
                <dl class="space-y-3 text-sm">
                  <div class="flex justify-between gap-3">
                    <dt class="shrink-0 text-gray-500 dark:text-dark-300">{{
                      t('payment.orders.orderNo')
                    }}</dt>
                    <dd class="break-all text-right font-mono">{{
                      paymentState.outTradeNo || '#' + paymentState.orderId
                    }}</dd>
                  </div>
                  <div class="flex justify-between gap-3">
                    <dt class="text-gray-500 dark:text-dark-300">{{
                      t('payment.paymentMethod')
                    }}</dt>
                    <dd>{{
                      t('payment.methods.' + paymentState.paymentType, paymentState.paymentType)
                    }}</dd>
                  </div>
                </dl>
              </section>
              <div
                v-else
                :inert="paymentPhase !== 'select' || submitting || undefined"
                :class="{ 'opacity-60': paymentPhase !== 'select' }"
                class="min-w-0 xl:grid xl:grid-cols-[minmax(0,1.08fr)_minmax(17rem,0.92fr)] xl:items-start xl:gap-x-8"
              >
                <!-- Keep the price beside the plan details when space permits, and let quota pairs wrap together below. -->
                <section
                  v-if="isSubscriptionCheckout && selectedPlan"
                  class="border-t border-black/[0.10] pt-6 dark:border-white/[0.10]"
                >
                  <div
                    class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-6"
                  >
                    <div class="min-w-0">
                      <p
                        class="text-label font-medium tracking-[0.02em] text-gray-600 dark:text-dark-300"
                        >{{ t('payment.confirmSubscription') }}</p
                      >
                      <h2
                        class="mt-1 break-words text-2xl font-medium leading-tight tracking-[-0.02em] text-gray-950 dark:text-white"
                        >{{ selectedPlan.name }}</h2
                      >
                      <p
                        v-if="selectedPlan.description"
                        class="mt-1 break-words text-sm leading-relaxed text-gray-500 dark:text-dark-400"
                      >
                        {{ selectedPlan.description }}
                      </p>
                    </div>
                    <div
                      class="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1 sm:max-w-xs sm:shrink-0 sm:justify-end sm:text-right"
                    >
                      <span
                        class="min-w-0 break-words font-serif text-4xl font-light leading-tight tracking-[-0.03em] tabular-nums text-gray-950 dark:text-white"
                      >
                        {{ formatSelectedSubscriptionPaymentAmount(selectedPlan.price) }}
                      </span>
                      <span class="text-sm text-gray-500 dark:text-dark-400"
                        >/ {{ planValiditySuffix }}</span
                      >
                      <span
                        v-if="selectedPlan.original_price"
                        class="min-w-0 break-words text-sm text-gray-400 line-through dark:text-dark-400"
                      >
                        {{ formatSelectedSubscriptionPaymentAmount(selectedPlan.original_price) }}
                      </span>
                    </div>
                  </div>
                  <dl
                    class="mt-5 flex flex-wrap items-baseline gap-x-8 gap-y-2 border-t border-black/[0.08] pt-4 dark:border-white/[0.08]"
                  >
                    <div
                      v-if="hasPlanQuota(selectedPlan.daily_limit_usd)"
                      class="flex min-w-0 flex-wrap items-baseline gap-x-2"
                    >
                      <dt class="text-xs text-gray-500 dark:text-dark-400">{{
                        t('payment.planCard.dailyLimit')
                      }}</dt>
                      <dd
                        class="min-w-0 break-words text-sm font-semibold tabular-nums text-gray-900 dark:text-dark-100"
                        >{{ formatPlanQuota(selectedPlan.daily_limit_usd) }}</dd
                      >
                    </div>
                    <div
                      v-if="hasPlanQuota(selectedPlan.weekly_limit_usd)"
                      class="flex min-w-0 flex-wrap items-baseline gap-x-2"
                    >
                      <dt class="text-xs text-gray-500 dark:text-dark-400">{{
                        t('payment.planCard.weeklyLimit')
                      }}</dt>
                      <dd
                        class="min-w-0 break-words text-sm font-semibold tabular-nums text-gray-900 dark:text-dark-100"
                        >{{ formatPlanQuota(selectedPlan.weekly_limit_usd) }}</dd
                      >
                    </div>
                    <div
                      v-if="hasPlanQuota(selectedPlan.monthly_limit_usd)"
                      class="flex min-w-0 flex-wrap items-baseline gap-x-2"
                    >
                      <dt class="text-xs text-gray-500 dark:text-dark-400">{{
                        t('payment.planCard.monthlyLimit')
                      }}</dt>
                      <dd
                        class="min-w-0 break-words text-sm font-semibold tabular-nums text-gray-900 dark:text-dark-100"
                        >{{ formatPlanQuota(selectedPlan.monthly_limit_usd) }}</dd
                      >
                    </div>
                    <div
                      v-if="
                        !hasPlanQuota(selectedPlan.daily_limit_usd) &&
                        !hasPlanQuota(selectedPlan.weekly_limit_usd) &&
                        !hasPlanQuota(selectedPlan.monthly_limit_usd)
                      "
                      class="flex min-w-0 flex-wrap items-baseline gap-x-2"
                    >
                      <dt class="text-xs text-gray-500 dark:text-dark-400">{{
                        t('payment.planCard.quota')
                      }}</dt>
                      <dd class="text-sm font-semibold text-gray-900 dark:text-dark-100">{{
                        t('payment.planCard.unlimited')
                      }}</dd>
                    </div>
                  </dl>
                </section>

                <!-- Monumental serif amount workbench with live architectural credit echo stamp. -->
                <section v-else v-content-reveal class="min-w-0 pt-1">
                  <AmountInput
                    v-model="amount"
                    :amounts="[...RECHARGE_PRESET_AMOUNTS]"
                    :min="globalMinAmount"
                    :max="globalMaxAmount"
                    :currency="selectedCurrency"
                    :label="t('payment.amountLabel')"
                  >
                    <template #echo>
                      <div
                        v-if="showRechargeRate && creditedAmount > 0"
                        class="flex w-full flex-wrap items-baseline justify-between gap-x-2 border-emerald-700/25 text-left dark:border-emerald-400/25 md:block md:w-auto md:shrink-0 md:border-l md:border-t md:pl-3.5 md:pt-1.5"
                      >
                        <span
                          class="block text-xs tracking-[0.02em] text-gray-500 dark:text-dark-400"
                        >
                          {{ t('payment.creditedBalance') }}
                        </span>
                        <span
                          class="mt-0.5 block break-words font-serif text-lg font-light leading-none tracking-[-0.025em] tabular-nums text-emerald-700 dark:text-emerald-400 md:text-3xl"
                        >
                          +{{ formatBalanceAmount(displayedCreditedAmount, { fractionDigits: 2 }) }}
                        </span>
                      </div>
                    </template>
                  </AmountInput>
                  <p v-if="amountError" class="mt-2 text-xs text-amber-600 dark:text-amber-300">
                    {{ amountError }}
                  </p>
                </section>

                <section
                  v-if="enabledMethods.length >= 1"
                  v-content-reveal
                  class="mt-5 min-w-0 border-black/[0.09] dark:border-white/[0.09] md:mt-7 md:border-t md:pt-6 xl:mt-0 xl:border-l xl:border-t-0 xl:pl-8 xl:pt-1 xl:dark:border-white/[0.10]"
                >
                  <h2
                    class="mb-4 inline-flex items-center gap-2.5 text-label font-medium tracking-[0.03em] text-gray-700 dark:text-dark-200"
                  >
                    <span
                      aria-hidden="true"
                      class="h-[1.5px] w-3.5 bg-primary-600 dark:bg-primary-400"
                    />
                    <span>{{ t('payment.paymentMethod') }}</span>
                  </h2>
                  <PaymentMethodSelector
                    :methods="checkoutMethodOptions"
                    :selected="selectedMethod"
                    @select="selectedMethod = $event"
                  />
                  <p
                    v-if="isSubscriptionCheckout && subscriptionCurrencyUnavailable"
                    role="alert"
                    class="mt-3 text-sm text-amber-600 dark:text-amber-300"
                  >
                    {{ t('payment.errors.SUBSCRIPTION_CURRENCY_UNSUPPORTED') }}
                  </p>
                  <p
                    v-if="selectedMethod === 'starpay'"
                    class="mt-4 rounded-control border border-black/[0.07] bg-white/40 p-4 text-sm leading-6 text-gray-600 dark:border-white/[0.08] dark:bg-white/[0.03] dark:text-dark-300"
                  >
                    {{ t('payment.starpay.hint') }}
                  </p>
                  <div
                    v-if="isEPUSDTSelected"
                    class="mt-4 rounded-control border border-black/[0.07] bg-white/40 p-4 dark:border-white/[0.08] dark:bg-white/[0.03]"
                  >
                    <div class="flex items-center gap-2">
                      <Icon
                        name="recharge"
                        size="sm"
                        class="text-primary-600"
                        :animate-on-hover="false"
                      />
                      <h3 class="text-sm font-medium text-gray-900 dark:text-white">{{
                        t('payment.crypto.title')
                      }}</h3>
                    </div>
                    <p class="mt-2 text-xs leading-6 text-gray-500 dark:text-dark-300">{{
                      t('payment.crypto.hint')
                    }}</p>
                  </div>
                </section>

                <!-- Include the divider margin in the collapse so vertical rhythm closes cleanly with the form. -->
                <Collapse :open="isStripeSelected" unmount-on-hide class="min-w-0 xl:col-span-2">
                  <section class="mt-9 border-t border-black/[0.09] pt-7 dark:border-white/[0.09]">
                    <h2
                      class="mb-4 text-label font-medium tracking-[0.02em] text-gray-600 dark:text-dark-300"
                      >{{ t('payment.billing.title') }}</h2
                    >
                    <div class="grid gap-4 sm:grid-cols-2">
                      <label class="block">
                        <span class="input-label">{{ t('payment.billing.name') }}</span>
                        <input
                          v-model="billingInfo.name"
                          class="input mt-1 w-full"
                          autocomplete="name"
                        />
                      </label>
                      <label class="block">
                        <span class="input-label">{{ t('payment.billing.email') }}</span>
                        <input
                          v-model="billingInfo.email"
                          class="input mt-1 w-full"
                          autocomplete="email"
                          type="email"
                        />
                      </label>
                    </div>
                    <Disclosure
                      class="mt-4 border-t border-black/[0.08] pt-2 dark:border-white/[0.08]"
                      summary-class="flex min-h-9 w-full items-center gap-2 rounded-control text-left text-sm font-medium text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white"
                    >
                      <template #summary>{{ t('payment.billing.optionalAddress') }}</template>
                      <div class="grid gap-4 pt-2 sm:grid-cols-2">
                        <label class="block">
                          <span class="input-label">{{ t('payment.billing.country') }}</span>
                          <input
                            v-model="billingInfo.country"
                            class="input mt-1 w-full"
                            autocomplete="country"
                            maxlength="2"
                          />
                        </label>
                        <label class="block">
                          <span class="input-label">{{ t('payment.billing.postalCode') }}</span>
                          <input
                            v-model="billingInfo.postal_code"
                            class="input mt-1 w-full"
                            autocomplete="postal-code"
                          />
                        </label>
                        <label class="block sm:col-span-2">
                          <span class="input-label">{{ t('payment.billing.line1') }}</span>
                          <input
                            v-model="billingInfo.line1"
                            class="input mt-1 w-full"
                            autocomplete="address-line1"
                          />
                        </label>
                        <label class="block">
                          <span class="input-label">{{ t('payment.billing.city') }}</span>
                          <input
                            v-model="billingInfo.city"
                            class="input mt-1 w-full"
                            autocomplete="address-level2"
                          />
                        </label>
                        <label class="block">
                          <span class="input-label">{{ t('payment.billing.state') }}</span>
                          <input
                            v-model="billingInfo.state"
                            class="input mt-1 w-full"
                            autocomplete="address-level1"
                          />
                        </label>
                      </div>
                    </Disclosure>
                  </section>
                </Collapse>
              </div>

              <!-- The sticky offset keeps the two-tone obsidian checkout pass anchored beside the workbench. -->
              <aside
                ref="paymentArea"
                v-content-reveal="paymentPhase"
                tabindex="-1"
                :aria-label="t('payment.orderSummary')"
                class="min-w-0 scroll-mt-[calc(var(--header-h)+1rem)] space-y-4 focus:outline-none md:sticky md:top-[calc(var(--header-h)+1.5rem)]"
              >
                <section v-if="paymentPhase === 'authorize'" class="card space-y-4 p-5 text-center">
                  <h2 class="font-semibold">{{ t('payment.qr.wechatAuthorization') }}</h2>
                  <a :href="wechatAuthorizeUrl" class="btn btn-primary min-h-11 w-full">{{
                    t('payment.qr.openWechat')
                  }}</a>
                  <button class="btn btn-secondary min-h-11 w-full" @click="resetPayment">{{
                    t('common.cancel')
                  }}</button>
                </section>
                <PaymentStatusPanel
                  v-else-if="paymentPhase === 'paying'"
                  :key="paymentState.orderId"
                  :order-id="paymentState.orderId"
                  :pay-with-wechat="payWithWechat"
                  :continued-order="continuedOrder"
                  @back="backToPending"
                  :submitting="submitting"
                  :amount="paymentState.amount"
                  :pay-amount="paymentState.payAmount"
                  :qr-code="paymentState.qrCode"
                  :expires-at="paymentState.expiresAt"
                  :payment-type="paymentState.paymentType"
                  :out-trade-no="paymentState.outTradeNo"
                  :pay-url="paymentState.payUrl"
                  :order-type="paymentState.orderType"
                  :currency="paymentState.currency || selectedCurrency"
                  :mobile-alipay-deep-link="paymentState.alipayMobilePrecreateDeepLink"
                  @done="onPaymentDone"
                  @success="onPaymentSuccess"
                  @settled="onPaymentSettled"
                />
                <section v-else data-testid="checkout-summary" class="purchase-monolith">
                  <!-- Upper dark obsidian monolith body carrying etched contour filigree, pointer spotlight, and CTA. -->
                  <div
                    ref="monolithBodyRef"
                    class="purchase-monolith-body card-hover relative overflow-hidden p-4 sm:p-7"
                    :style="monolithSpotlightStyle"
                    @pointermove="onMonolithPointerMove"
                    @pointerleave="resetMonolithSpotlight"
                  >
                    <!-- Interactive museum spotlight responds to pointer travel across the matte obsidian lacquer. -->
                    <div
                      aria-hidden="true"
                      class="purchase-monolith-spotlight pointer-events-none absolute inset-0"
                    />
                    <!-- Etched topographic guilloche watermark echoes the ambient page contour lines. -->
                    <svg
                      viewBox="0 0 220 180"
                      class="pointer-events-none absolute -right-8 -top-6 h-44 w-52 text-current opacity-[0.075]"
                      aria-hidden="true"
                    >
                      <circle
                        cx="162"
                        cy="36"
                        r="34"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="0.9"
                      />
                      <circle
                        cx="162"
                        cy="36"
                        r="56"
                        fill="none"
                        stroke="currentColor"
                        stroke-dasharray="2 5"
                        stroke-width="0.85"
                      />
                      <circle
                        cx="162"
                        cy="36"
                        r="82"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="0.8"
                      />
                      <circle
                        cx="162"
                        cy="36"
                        r="110"
                        fill="none"
                        stroke="currentColor"
                        stroke-dasharray="1.5 6"
                        stroke-width="0.75"
                      />
                      <path
                        d="M 162 -14 L 162 150 M 44 36 L 220 36"
                        stroke="currentColor"
                        stroke-opacity="0.45"
                        stroke-width="0.65"
                      />
                    </svg>

                    <div
                      class="relative flex items-baseline justify-between gap-3 border-b border-white/[0.12] pb-3.5"
                    >
                      <h2 class="text-label font-medium tracking-[0.03em] opacity-80">
                        {{ t('payment.orderSummary') }}
                      </h2>
                      <span
                        v-if="selectedMethodDisplayLabel"
                        class="truncate font-serif text-xs tracking-[0.02em] opacity-70"
                      >
                        {{ selectedMethodDisplayLabel }}
                      </span>
                    </div>

                    <div class="relative mt-4 text-sm">
                      <dl class="flex justify-between gap-4">
                        <dt class="opacity-70">{{ checkoutBaseLabel }}</dt>
                        <dd class="tabular-nums">
                          <span v-if="isRechargeAmountAnimating" class="sr-only">{{
                            checkoutBaseText
                          }}</span>
                          <span :aria-hidden="isRechargeAmountAnimating || undefined">{{
                            isRechargeAmountAnimating
                              ? formatSelectedPaymentAmount(animatedRechargeAmount)
                              : checkoutBaseText
                          }}</span>
                        </dd>
                      </dl>
                      <!-- Each fee row collapses with its spacing, so the total follows the visible breakdown. -->
                      <Collapse
                        v-for="fee in checkoutFeeRows"
                        :key="fee.key"
                        :open="fee.amount > 0"
                        unmount-on-hide
                      >
                        <dl class="flex justify-between gap-4 pt-2">
                          <dt class="opacity-70">{{ fee.label }}</dt>
                          <dd class="tabular-nums">
                            <span v-if="fee.displayAmount !== fee.amount" class="sr-only">{{
                              formatSelectedPaymentAmount(fee.amount)
                            }}</span>
                            <span :aria-hidden="fee.displayAmount !== fee.amount || undefined">{{
                              formatSelectedPaymentAmount(fee.displayAmount)
                            }}</span>
                          </dd>
                        </dl>
                      </Collapse>
                      <dl class="mt-4 space-y-3">
                        <div
                          class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-t border-dashed border-white/[0.18] pt-4"
                        >
                          <dt class="font-medium opacity-90">{{ t('payment.actualPay') }}</dt>
                          <dd
                            class="min-w-0 break-words text-right font-serif text-4xl md:text-5xl font-light leading-none tracking-[-0.03em] tabular-nums"
                          >
                            <span v-if="isRechargeAmountAnimating" class="sr-only">{{
                              formatSelectedPaymentAmount(checkoutTotalAmount)
                            }}</span>
                            <span :aria-hidden="isRechargeAmountAnimating || undefined">{{
                              isSubscriptionCheckout && subscriptionCurrencyUnavailable
                                ? '—'
                                : formatSelectedPaymentAmount(
                                    displayedCheckoutFeeBreakdown.payAmount,
                                  )
                            }}</span>
                          </dd>
                        </div>
                        <div v-if="showRechargeRate" class="flex justify-between gap-4">
                          <dt class="opacity-70">{{ t('payment.creditedBalance') }}</dt>
                          <dd class="font-medium tabular-nums">
                            <span v-if="isRechargeAmountAnimating" class="sr-only">{{
                              formatBalanceAmount(creditedAmount, { fractionDigits: 2 })
                            }}</span>
                            <span :aria-hidden="isRechargeAmountAnimating || undefined">{{
                              formatBalanceAmount(displayedCreditedAmount, { fractionDigits: 2 })
                            }}</span>
                          </dd>
                        </div>
                        <div
                          v-if="!isSubscriptionCheckout && authStore.user"
                          class="hidden space-y-2 border-t border-white/[0.10] pt-3 text-xs md:block"
                        >
                          <div class="flex items-baseline justify-between gap-4">
                            <dt class="opacity-65">{{ t('redeem.currentBalance') }}</dt>
                            <dd class="tabular-nums">
                              <span class="opacity-75">{{
                                formatBalanceAmount(currentUserBalance, { fractionDigits: 2 })
                              }}</span>
                              <template v-if="creditedAmount > 0">
                                <span class="mx-1 opacity-55" aria-hidden="true">→</span>
                                <span class="font-medium text-emerald-300">{{
                                  formatBalanceAmount(
                                    currentUserBalance + displayedCreditedAmount,
                                    {
                                      fractionDigits: 2,
                                    },
                                  )
                                }}</span>
                              </template>
                            </dd>
                          </div>
                          <!-- Two-segment luminous vault bar visualizes existing balance versus incoming credit. -->
                          <div
                            v-if="creditedAmount > 0"
                            aria-hidden="true"
                            class="flex h-1 w-full overflow-hidden rounded-full bg-white/[0.10]"
                          >
                            <span
                              class="h-full bg-white/45 transition-[width] duration-normal"
                              :style="{ width: `${vaultBaseSharePercent}%` }"
                            />
                            <span class="h-full flex-1 bg-emerald-400/85" />
                          </div>
                        </div>
                      </dl>
                    </div>

                    <button
                      type="button"
                      class="btn btn-primary purchase-monolith-cta group relative mt-4 min-h-12 w-full flex-wrap rounded-full whitespace-normal md:mt-6"
                      :class="{ 'max-md:hidden': isEPUSDTSelected }"
                      :disabled="!checkoutCanSubmit || submitting"
                      @click="handleCheckoutSubmit"
                    >
                      <template v-if="submitting">
                        <Icon
                          name="loader"
                          size="sm"
                          :animate-on-hover="false"
                          class="animate-spin"
                        />
                        {{ t('common.processing') }}
                      </template>
                      <template v-else>
                        <Icon
                          v-if="selectedMethod === 'epusdt' || selectedMethod === 'nowpayments'"
                          name="recharge"
                          size="sm"
                          class="shrink-0 opacity-90"
                          :animate-on-hover="false"
                        />
                        <img
                          v-else-if="selectedMethod"
                          :src="paymentMethodIconUrl(selectedMethod)"
                          alt=""
                          aria-hidden="true"
                          class="h-4 w-4 shrink-0 rounded-compact bg-white/95 object-contain p-0.5"
                        />
                        <span>{{ checkoutAction }}</span>
                        <span class="tabular-nums">{{
                          formatSelectedPaymentAmount(checkoutTotalAmount)
                        }}</span>
                        <Icon
                          name="arrowRight"
                          size="xs"
                          class="shrink-0 opacity-75 transition-transform duration-fast group-hover:translate-x-0.5"
                          :animate-on-hover="false"
                        />
                      </template>
                    </button>
                  </div>

                  <!-- Perforated ticket seam and sunlit washi tear-off stub for rate rules and secondary actions. -->
                  <div
                    v-if="showRechargeRate || isEPUSDTSelected || isSubscriptionCheckout"
                    class="purchase-monolith-seam"
                    aria-hidden="true"
                  >
                    <span
                      class="block w-full border-t border-dashed border-black/[0.20] dark:border-white/[0.20]"
                    />
                  </div>

                  <p
                    v-if="showRechargeRate"
                    :class="[
                      'purchase-monolith-stub px-6 py-4 text-xs text-gray-600 dark:text-dark-300 sm:px-7',
                      {
                        'purchase-monolith-stub-last': !isEPUSDTSelected && !isSubscriptionCheckout,
                      },
                    ]"
                    data-test="recharge-rate-preview"
                  >
                    <template v-if="hasPersonalRechargeRate">
                      <span class="sr-only">{{
                        t('payment.personalRechargeRateAccessible', {
                          currency: selectedCurrency,
                          amount: balanceRechargeMultiplier.toFixed(2),
                          defaultAmount: defaultBalanceRechargeMultiplier.toFixed(2),
                          unitName: balanceUnitName,
                        })
                      }}</span>
                      <I18nT
                        keypath="payment.rechargeRatePreview"
                        tag="span"
                        scope="global"
                        aria-hidden="true"
                      >
                        <template #currency>{{ selectedCurrency }}</template>
                        <template #amount>
                          <s
                            v-if="balanceRechargeMultiplier !== defaultBalanceRechargeMultiplier"
                            class="mr-1 tabular-nums"
                            data-test="default-recharge-rate"
                            >{{ defaultBalanceRechargeMultiplier.toFixed(2) }}</s
                          >
                          <span
                            class="font-semibold tabular-nums text-gray-900 dark:text-dark-100"
                            data-test="personal-recharge-rate"
                            >{{ balanceRechargeMultiplier.toFixed(2) }}</span
                          >
                        </template>
                        <template #unitName>{{ balanceUnitName }}</template>
                      </I18nT>
                    </template>
                    <template v-else>{{
                      t('payment.rechargeRatePreview', {
                        currency: selectedCurrency,
                        amount: balanceRechargeMultiplier.toFixed(2),
                        unitName: balanceUnitName,
                      })
                    }}</template>
                  </p>
                  <p
                    v-if="isEPUSDTSelected"
                    :class="[
                      'purchase-monolith-stub px-6 pb-4 text-center text-xs leading-6 text-gray-500 dark:text-dark-300 sm:px-7',
                      showRechargeRate ? 'pt-0' : 'pt-4',
                      { 'purchase-monolith-stub-last': !isSubscriptionCheckout },
                    ]"
                    >{{ t('payment.crypto.cashierNote') }}</p
                  >
                  <div
                    v-if="isSubscriptionCheckout"
                    :class="[
                      'purchase-monolith-stub purchase-monolith-stub-last px-6 pb-4 sm:px-7',
                      showRechargeRate || isEPUSDTSelected ? 'pt-0' : 'pt-4',
                    ]"
                  >
                    <button
                      type="button"
                      class="btn btn-secondary w-full rounded-full"
                      :disabled="submitting"
                      @click="selectedPlan = null"
                    >
                      {{ t('common.cancel') }}
                    </button>
                  </div>
                </section>

                <PaymentHelpNote
                  v-if="!isSubscriptionCheckout && hasHelpContent"
                  :image-url="checkout.help_image_url"
                  :html="renderedHelpText"
                  @preview="previewImage = $event"
                />
              </aside>
            </div>
          </template>
        </div>
      </MotionTransition>
    </div>
    <!-- Mobile cryptocurrency checkout keeps its charge and action visible while the buyer reviews the amount and payment instructions. -->
    <div
      v-if="
        isEPUSDTSelected && paymentPhase === 'select' && (activeTab === 'recharge' || selectedPlan)
      "
      class="fixed inset-x-0 bottom-0 z-header flex items-center justify-between gap-4 border-t border-black/[0.09] bg-[color:color-mix(in_srgb,var(--tr-color-surface)_94%,transparent)] px-4 py-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] backdrop-blur-xl dark:border-white/[0.10] md:hidden"
    >
      <div>
        <p class="text-xs text-gray-500 dark:text-dark-300">{{ t('payment.actualPay') }}</p>
        <p class="font-serif text-xl font-light tabular-nums text-[color:var(--tr-color-text)]">{{
          formatSelectedPaymentAmount(checkoutTotalAmount)
        }}</p>
      </div>
      <button
        class="btn btn-primary min-h-11 shrink-0"
        :disabled="!checkoutCanSubmit || submitting"
        @click="handleCheckoutSubmit"
      >
        {{ submitting ? t('common.processing') : checkoutAction }}
      </button>
    </div>
    <!-- Renewal plan selection dialog. -->
    <BaseDialog
      :show="showRenewalModal"
      :title="t('payment.selectPlan')"
      width="normal"
      close-on-click-outside
      @close="closeRenewalModal"
    >
      <div class="space-y-4">
        <SubscriptionPlanCard
          v-for="plan in renewalPlans"
          :key="plan.id"
          :plan="plan"
          :active-subscriptions="activeSubscriptions"
          @select="selectPlanFromModal"
        />
      </div>
    </BaseDialog>
    <ConfirmDialog
      :show="duplicatePlanDialogPlan !== null"
      :title="t('payment.duplicatePlan.title')"
      :message="duplicatePlanDialogMessage"
      :confirm-text="t('payment.duplicatePlan.continue')"
      :cancel-text="t('common.cancel')"
      @confirm="confirmDuplicatePlanPurchase"
      @cancel="closeDuplicatePlanDialog"
    />
    <!-- Payment help image preview. -->
    <Teleport to="body">
      <MotionTransition name="modal">
        <div
          v-if="previewImage"
          class="fixed inset-0 z-modal-nested flex items-center justify-center bg-[var(--overlay-bg-strong)] backdrop-blur-sm"
          @click="previewImage = ''"
        >
          <img
            :src="previewImage"
            alt=""
            class="max-h-[85vh] max-w-[90vw] rounded-surface object-contain shadow-2xl"
          />
        </div>
      </MotionTransition>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { MEDIA_MAX_MD } from '@/constants/layout'
import { useLocaleRefresh } from '@/composables/useLocaleRefresh'
import MotionTransition from '@/components/common/MotionTransition.vue'
import { defineLazyComponent } from '@/components/common/asyncComponent'
import Collapse from '@/components/common/Collapse.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import { ref, reactive, computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { I18nT, useI18n } from 'vue-i18n'
import { calculateRechargeCredit, isValidRechargeCredit } from '@/utils/payment/rechargeCredit'
import { useRoute } from 'vue-router'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { useAuthStore } from '@/stores/auth'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useAppStore } from '@/stores'
import { usePluginsStore } from '@/stores/plugins'
import { paymentAPI } from '@/api/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type {
  BillingInfo,
  PaymentOrder,
  SubscriptionPlan,
  CheckoutInfoResponse,
} from '@/api/payment.types'
import LoadErrorState from '@/components/common/LoadErrorState.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { vContentReveal } from '@/directives/contentReveal'
import AmountInput from '@/components/payment/AmountInput.vue'
import PaymentMethodSelector from '@/components/payment/PaymentMethodSelector.vue'
import { METHOD_ORDER, paymentMethodIconUrl } from '@/utils/payment/paymentMethods'
import { getVisibleMethods, normalizeVisibleMethod } from '@/utils/payment/paymentFlow'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import PricingPlans from '@/components/payment/PricingPlans.vue'
import PaymentHelpNote from '@/components/payment/PaymentHelpNote.vue'
import SubscriptionUsageList from '@/components/common/SubscriptionUsageList.vue'
import PaymentStatusPanel from '@/components/payment/PaymentStatusPanel.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ShinyText from '@/components/common/ShinyText.vue'
import Icon from '@/components/icons/Icon.vue'
import PurchaseSkeleton from './payment/PurchaseSkeleton.vue'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { useCountUp } from '@/composables/useCountUp'
import {
  formatPaymentAmount,
  normalizePaymentCurrency,
  paymentCurrencyFractionDigits,
  subscriptionGatewayAmount,
} from '@/utils/payment/currency'
import { planValiditySuffix as validitySuffixOf } from '@/utils/payment/validity'
import type { PaymentMethodOption } from '@/components/payment/PaymentMethodSelector.vue'
import { usePaymentCheckout } from './payment/usePaymentCheckout'
import { usePendingRecharges } from './payment/usePendingRecharges'
import { usePaymentSelection } from './payment/usePaymentSelection'

/**
 * PaymentView.vue renders recharge and subscription checkout from the current payment
 * configuration. It owns editable amount and billing fields, computes currency-specific
 * fee previews and method availability, and delegates subscription acknowledgement and
 * order launch to page-private controllers.
 *
 * The purchase page loads checkout configuration before restoring an order or consuming
 * WeChat return parameters. Recovery takes precedence over the ordinary selection display,
 * while subscription route queries can select a plan or open renewal choices after
 * authorization handling. Subscription fee previews preserve explicit plan currencies and
 * use configured USD-to-CNY conversion when needed. Form validation and display remain
 * on this page so launch operations
 * receive the same billing values the user reviewed. The subscription tab also
 * mounts the partner's accepted user subscription page through the shared plugin
 * host, alongside configured native subscription plans.
 */

// PluginPageContent loads the shared authorized host only when the subscription
// panel is rendered, with the standard loading feedback and asset failure recovery.
const PluginPageContent = defineLazyComponent(() => import('../plugin/PluginPageContent.vue'))

// Page dependencies supply account state, localization, route intent, and checkout feedback
// for this component instance.
const i18n = useI18n()
const { t } = i18n
const route = useRoute()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const appStore = useAppStore()
const pluginsStore = usePluginsStore()
const { balanceUnitName, formatBalanceAmount } = useBalanceDisplay()

// hasPartnerSubscription exposes only the accepted personal subscription page
// supplied by plugin discovery for the current authenticated account.
const hasPartnerSubscription = computed(() =>
  pluginsStore.plugins.some(
    (plugin) =>
      plugin.id === 'helstare.partner' &&
      plugin.pages.some((page) => page.audience === 'user' && page.path === 'subscribe'),
  ),
)

marked.setOptions({
  breaks: true,
  gfm: true,
})

const user = computed(() => authStore.user)
const activeSubscriptions = computed(() => subscriptionStore.activeSubscriptions)

// Editable purchase fields stay on the page. An empty selectedMethod represents an
// unselected checkout, and the controller owns submission errors and launch operations.
const loading = ref(true)
const checkoutLoadFailed = ref(false)

// The URL determines the initial tab and whether plan confirmation can own the page header.
const requestedTab = computed(() =>
  route.query.tab === 'subscription' ? 'subscription' : 'recharge',
)
const directPlanCheckout = computed(
  () => requestedTab.value === 'subscription' && Boolean(route.query.plan || route.query.group),
)
const activeTab = ref<'recharge' | 'subscription'>('recharge')
// RECHARGE_PRESET_AMOUNTS offers denominated quick-select presets that wrap compactly
// beneath the hero amount input and seed the initial default amount when eligible.
const RECHARGE_PRESET_AMOUNTS = [10, 20, 50, 100, 200, 500, 1000, 2000, 5000] as const

const amount = ref<number | null>(null)
const currentUserBalance = computed(() => Number(authStore.user?.balance ?? 0))
const selectedMethod = ref('')
const selectedPlan = ref<SubscriptionPlan | null>(null)
const previewImage = ref('')

// Monolith spotlight state tracks cursor coordinates via requestAnimationFrame for matte lacquer sheen.
const monolithBodyRef = ref<HTMLElement | null>(null)
const monolithSpotlight = ref({ x: 82, y: 18, active: false })
let pendingSpotlightFrame = 0
let pendingSpotlightPoint = { x: 0, y: 0 }

const monolithSpotlightStyle = computed(() => ({
  '--spot-x': `${monolithSpotlight.value.x.toFixed(1)}%`,
  '--spot-y': `${monolithSpotlight.value.y.toFixed(1)}%`,
  '--spot-opacity': monolithSpotlight.value.active ? '1' : '0',
}))

/**
 * onMonolithPointerMove updates the matte obsidian pass spotlight coordinates through
 * requestAnimationFrame when motion is enabled.
 */
function onMonolithPointerMove(event: PointerEvent): void {
  if (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  ) {
    return
  }
  pendingSpotlightPoint = { x: event.clientX, y: event.clientY }
  if (pendingSpotlightFrame !== 0) return
  pendingSpotlightFrame = window.requestAnimationFrame(() => {
    pendingSpotlightFrame = 0
    const body = monolithBodyRef.value
    if (!body) return
    const rect = body.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const x = Math.max(0, Math.min(100, ((pendingSpotlightPoint.x - rect.left) / rect.width) * 100))
    const y = Math.max(0, Math.min(100, ((pendingSpotlightPoint.y - rect.top) / rect.height) * 100))
    monolithSpotlight.value = { x, y, active: true }
  })
}

/**
 * resetMonolithSpotlight fades the pointer spotlight softly back to rest on pointer exit.
 */
function resetMonolithSpotlight(): void {
  if (pendingSpotlightFrame !== 0) {
    window.cancelAnimationFrame(pendingSpotlightFrame)
    pendingSpotlightFrame = 0
  }
  monolithSpotlight.value = { ...monolithSpotlight.value, active: false }
}
// The last generated name lets account refresh update untouched billing data while retaining a
// name the user entered separately.
const lastAutoBillingName = ref('')
const billingInfo = reactive({
  name: '',
  email: '',
  country: '',
  line1: '',
  city: '',
  state: '',
  postal_code: '',
})

// Checkout configuration initializes method eligibility and plans before recovery or route-
// based selection can consume those values.
const checkout = ref<CheckoutInfoResponse>({
  methods: {},
  global_min: 0,
  global_max: 0,
  plans: [],
  balance_disabled: false,
  balance_recharge_multiplier: 1,
  default_balance_recharge_multiplier: 1,
  user_balance_recharge_multiplier: null,
  subscription_usd_to_cny_rate: 0,
  recharge_fee_rate: 0,
  method_fees: {},
  help_text: '',
  help_image_url: '',
  stripe_publishable_key: '',
})

const {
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
  continuedOrder,
  resumingOrderId,
  backToPending,
  restorePayment,
  resumeWechatPaymentFromQuery,
} = usePaymentCheckout({
  checkout,
  selectedMethod,
  selectedPlan,
  amount,
  buildStripeBillingInfo,
})

const paymentArea = ref<HTMLElement | null>(null)
const resumedOrder = computed(
  () =>
    continuedOrder.value ||
    (paymentPhase.value === 'paying' && !selectedPlan.value && amount.value === null),
)
const pendingOwner = computed(() =>
  !loading.value &&
  !checkoutLoadFailed.value &&
  activeTab.value === 'recharge' &&
  paymentPhase.value === 'select'
    ? authStore.user?.id
    : undefined,
)
const {
  pending: pendingRecharges,
  loading: pendingLoading,
  failed: pendingFailed,
  remainingTime,
  reload: reloadPending,
} = usePendingRecharges(pendingOwner)

// A stale row needs a refreshed list, never a new checkout request.
async function resumeRecharge(order: PaymentOrder) {
  if (!(await continuePayment(order))) await reloadPending()
}

// A restored order also needs a focus target after the checkout skeleton disappears.
watch(
  [paymentPhase, loading],
  ([phase, pending]) => {
    if (phase === 'select' || pending || !paymentArea.value) return
    const panel = paymentArea.value
    panel.focus({ preventScroll: true })
    if (window.matchMedia(MEDIA_MAX_MD).matches) panel.scrollIntoView?.({ block: 'start' })
  },
  { flush: 'post' },
)

const {
  duplicatePlanDialogPlan,
  duplicatePlanAcknowledgedId,
  duplicatePlanDialogMessage,
  showRenewalModal,
  renewGroupId,
  renewalPlans,
  isPlanAvailableForGroup,
  hasActivePlan,
  openDuplicatePlanDialog,
  closeDuplicatePlanDialog,
  confirmDuplicatePlanPurchase,
  selectPlan,
  selectPlanFromModal,
  closeRenewalModal,
} = usePaymentSelection({ checkout, selectedPlan, errorMessage })

// Reactive checkout presentation combines the selected plan, amount, currency, and configured
// fees for the page's existing controls and summary.
const tabs = computed(() => {
  const result: {
    key: 'recharge' | 'subscription' // localized tab or status key

    label: string // localized checkout tab label
  }[] = []
  if (!checkout.value.balance_disabled)
    result.push({ key: 'recharge', label: t('payment.tabTopUp') })
  result.push({ key: 'subscription', label: t('payment.tabSubscribe') })
  return result
})

const visibleMethods = computed(() => getVisibleMethods(checkout.value.methods))
const enabledMethods = computed(() => Object.keys(visibleMethods.value))
const validAmount = computed(() => amount.value ?? 0)
const balanceRechargeMultiplier = computed(() => {
  const multiplier = checkout.value.balance_recharge_multiplier
  return Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1
})
// Personal-rate presence remains distinct from equality with global terms, so explicit
// one-to-one overrides still display the account's recharge terms and credited amount.
const hasPersonalRechargeRate = computed(
  () => checkout.value.user_balance_recharge_multiplier != null,
)
// Older checkout replies contain only the effective rate, which also supplies their
// ordinary default display without claiming that a personal override exists.
const defaultBalanceRechargeMultiplier = computed(
  () => checkout.value.default_balance_recharge_multiplier ?? balanceRechargeMultiplier.value,
)
const showRechargeRate = computed(
  () =>
    !isSubscriptionCheckout.value &&
    (hasPersonalRechargeRate.value || balanceRechargeMultiplier.value !== 1),
)
// The subscription rate is CNY per USD. Zero disables conversion and charges the stored plan
// price, matching the backend opt-in condition.
const subscriptionUsdToCnyRate = computed(() => {
  const rate = checkout.value.subscription_usd_to_cny_rate
  return Number.isFinite(rate) && rate > 0 ? rate : 0
})
const creditedAmount = computed(() =>
  calculateRechargeCredit(validAmount.value, balanceRechargeMultiplier.value),
)
const hasHelpContent = computed(() =>
  Boolean(checkout.value.help_text || checkout.value.help_image_url),
)
const renderedHelpText = computed(() => {
  const content = checkout.value.help_text.trim()
  if (!content) return ''
  const html = marked.parse(content) as string
  return DOMPurify.sanitize(html)
})

/**
 * formatPlanQuota formats subscription quotas in the account unit with appropriate decimal
 * precision.
 */
function formatPlanQuota(value: number | null | undefined): string {
  const amount = Number(value)
  return formatBalanceAmount(value, { fractionDigits: Number.isInteger(amount) ? 0 : 2 })
}

/**
 * amountFitsMethod checks a positive amount against the visible method's limits.
 * Nonpositive amounts are accepted for selection purposes, missing methods reject positive
 * amounts, and zero limits leave their corresponding side unbounded.
 */
function amountFitsMethod(amt: number, methodType: string): boolean {
  if (amt <= 0) return true
  const ml = visibleMethods.value[methodType]
  if (!ml) return false
  if (ml.single_min > 0 && amt < ml.single_min) return false
  if (ml.single_max > 0 && amt > ml.single_max) return false
  return true
}

// Visible methods decide the amount range shown to users.
const globalMinAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some((limit) => limit.single_min <= 0)) return 0
  return Math.min(...limits.map((limit) => limit.single_min))
})
const globalMaxAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some((limit) => limit.single_max <= 0)) return 0
  return Math.max(...limits.map((limit) => limit.single_max))
})

// Selected method's limits (for validation and error messages)
const selectedLimit = computed(() => visibleMethods.value[selectedMethod.value])
// Cryptocurrency checkout uses a hosted cashier and its own explanatory purchase state.
const isEPUSDTSelected = computed(() => selectedMethod.value === 'epusdt')
const isStripeSelected = computed(
  () => (normalizeVisibleMethod(selectedMethod.value) || selectedMethod.value) === 'stripe',
)
const registeredEmail = computed(() => (user.value?.email || '').trim())
const defaultBillingName = computed(
  () => (user.value?.username || '').trim() || registeredEmail.value,
)

/**
 * fillBillingNameFromUser applies the current username or registered email to untouched
 * billing names. An empty name or the previously auto-filled value can change with user
 * data; a separately entered name remains unchanged.
 */
function fillBillingNameFromUser() {
  const nextName = defaultBillingName.value
  if (!nextName) return
  if (billingInfo.name.trim() !== '' && billingInfo.name !== lastAutoBillingName.value) return
  billingInfo.name = nextName
  lastAutoBillingName.value = nextName
}

/**
 * fillBillingEmailFromUser fills an empty billing email with the registered address. Any
 * nonempty form value remains unchanged, allowing the user to choose a different billing
 * address before submission.
 */
function fillBillingEmailFromUser() {
  if (billingInfo.email.trim() !== '') return
  billingInfo.email = registeredEmail.value
}

/**
 * buildStripeBillingInfo normalizes billing fields for a Stripe checkout request. It fills
 * untouched account defaults, trims values, uppercases the country, and omits the address
 * when all address fields are empty. Other payment methods return undefined.
 */
function buildStripeBillingInfo(): BillingInfo | undefined {
  if (!isStripeSelected.value) return undefined
  fillBillingNameFromUser()
  fillBillingEmailFromUser()
  const address = {
    country: billingInfo.country.trim().toUpperCase(),
    line1: billingInfo.line1.trim(),
    city: billingInfo.city.trim(),
    state: billingInfo.state.trim(),
    postal_code: billingInfo.postal_code.trim(),
  }
  const hasAddress = Object.values(address).some(Boolean)
  return {
    name: billingInfo.name.trim(),
    email: billingInfo.email.trim(),
    address: hasAddress ? address : undefined,
  }
}

/**
 * validateStripeBillingInfo checks required name and email fields for Stripe only. Missing
 * values or an invalid email update the page error and toast before order creation; other
 * selected methods bypass these checks.
 */
function validateStripeBillingInfo(): boolean {
  if (!isStripeSelected.value) return true
  const name = billingInfo.name.trim()
  const email = billingInfo.email.trim()
  if (!name || !email) {
    errorMessage.value = t('payment.errors.billingRequired')
    errorHintMessage.value = ''
    appStore.showError(errorMessage.value)
    return false
  }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    errorMessage.value = t('payment.errors.billingEmailInvalid')
    errorHintMessage.value = ''
    appStore.showError(errorMessage.value)
    return false
  }
  return true
}

const selectedCurrency = computed(() => normalizePaymentCurrency(selectedLimit.value?.currency))
const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String(
      (
        raw as {
          value?: string // reactive locale string value
        }
      ).value || '',
    )
  }
  return undefined
})

/**
 * subscriptionPaymentAmountForCurrency resolves the selected plan's gateway principal.
 * Unsupported currency pairs return null, allowing method eligibility and submission
 * checks to reject an unpriced charge before any order is created.
 */
function subscriptionPaymentAmountForCurrency(value: number, currency: string): number | null {
  return subscriptionGatewayAmount(
    value,
    selectedPlan.value?.currency,
    currency,
    subscriptionUsdToCnyRate.value,
  )
}
/**
 * formatSelectedPaymentAmount formats a charge in the selected method's currency and
 * locale.
 */
function formatSelectedPaymentAmount(value: number): string {
  return formatPaymentAmount(value, selectedCurrency.value, localeCode.value)
}

/**
 * formatSelectedSubscriptionPaymentAmount converts the plan price before formatting its
 * selected currency amount.
 */
function formatSelectedSubscriptionPaymentAmount(value: number): string {
  const amount = subscriptionPaymentAmountForCurrency(value, selectedCurrency.value)
  return amount === null ? '—' : formatSelectedPaymentAmount(amount)
}
const methodOptions = computed<PaymentMethodOption[]>(() =>
  enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    return {
      type,
      fee_fixed: ml?.fee_fixed ?? 0,
      display_name: ml?.display_name,
      fee_rate: ml?.fee_rate ?? 0,
      available:
        ml?.available !== false &&
        (validAmount.value <= 0 ||
          amountFitsMethod(calculateFeeBreakdown(validAmount.value, type).payAmount, type)),
    }
  }),
)

/**
 * FeeBreakdown exposes rounded charge components for the checkout summary.
 */
interface FeeBreakdown {
  fixedFee: number // fixed fee in payment currency
  feeRate: number // percentage fee rate
  rateFee: number // percentage fee in payment currency
  totalFee: number // combined rounded payment fees
  payAmount: number // final gateway charge amount
}

/**
 * currencyScale returns the decimal scaling factor for the payment currency.
 */
function currencyScale(currency: string): number {
  // Scale by the payment currency precision so rounding also handles zero-decimal JPY and
  // three-decimal KWD amounts.
  return 10 ** paymentCurrencyFractionDigits(currency)
}

/**
 * roundMoneyForCurrency rounds an amount to the currency's supported decimal precision.
 */
function roundMoneyForCurrency(value: number, currency: string): number {
  const scale = currencyScale(currency)
  // The small epsilon keeps decimal values near a representable unit boundary from rounding
  // down due to binary representation.
  return Math.round((value + Number.EPSILON) * scale) / scale
}

/**
 * ceilMoneyForCurrency rounds a fee upward to the smallest currency unit. Its small
 * tolerance removes floating-point residue at an existing unit boundary before applying
 * the upward rounding rule.
 */
function ceilMoneyForCurrency(value: number, currency: string): number {
  const scale = currencyScale(currency)
  // Round proportional fees upward to the smallest currency unit so the preview uses the
  // precision of the charged amount.
  return Math.ceil(value * scale - 1e-9) / scale
}

/**
 * calculateFeeBreakdown combines a base amount with the selected method's fixed and
 * percentage fees. It normalizes the currency, converts fee values to numbers, and clamps
 * negative or NaN results to zero; positive Infinity remains unchanged. The base and fixed
 * fee are rounded before computing the percentage charge. Positive percentage fees round
 * upward to the smallest currency unit. The total fee and final
 * payable amount are rounded again so checkout labels and method eligibility use the same
 * displayed charge precision.
 */
function calculateFeeBreakdown(baseAmount: number, methodType: string): FeeBreakdown {
  const methodLimit = visibleMethods.value[methodType]
  const currency = normalizePaymentCurrency(methodLimit?.currency)
  const fixedFee = Math.max(0, Number(methodLimit?.fee_fixed) || 0)
  const feeRate = Math.max(0, Number(methodLimit?.fee_rate) || 0)
  const normalizedAmount = roundMoneyForCurrency(baseAmount, currency)
  const normalizedFixedFee = roundMoneyForCurrency(fixedFee, currency)
  const rateFee =
    normalizedAmount > 0 && feeRate > 0
      ? ceilMoneyForCurrency((normalizedAmount * feeRate) / 100, currency)
      : 0
  const totalFee = roundMoneyForCurrency(normalizedFixedFee + rateFee, currency)
  return {
    fixedFee: normalizedFixedFee,
    feeRate,
    rateFee,
    totalFee,
    payAmount: roundMoneyForCurrency(normalizedAmount + totalFee, currency),
  }
}

const rechargeFeeBreakdown = computed(() =>
  calculateFeeBreakdown(validAmount.value, selectedMethod.value),
)
const totalAmount = computed(() => rechargeFeeBreakdown.value.payAmount)

const amountError = computed(() => {
  if (validAmount.value <= 0) return ''
  if (!isValidRechargeCredit(creditedAmount.value)) {
    return t('payment.errors.INVALID_CREDITED_AMOUNT')
  }
  // Channel limits apply to the fee-bearing charge, matching server-side merchant
  // selection rather than the smaller principal used for balance credit.
  if (!methodOptions.value.some((method) => method.available)) {
    return t('payment.amountNoMethod')
  }
  // Selected method can't handle this amount (but others can)
  const ml = selectedLimit.value
  if (ml) {
    if (ml.single_min > 0 && totalAmount.value < ml.single_min)
      return t('payment.amountTooLow', { min: formatSelectedPaymentAmount(ml.single_min) })
    if (ml.single_max > 0 && totalAmount.value > ml.single_max)
      return t('payment.amountTooHigh', { max: formatSelectedPaymentAmount(ml.single_max) })
  }
  return ''
})

const canSubmit = computed(
  () =>
    validAmount.value > 0 &&
    isValidRechargeCredit(creditedAmount.value) &&
    amountFitsMethod(totalAmount.value, selectedMethod.value) &&
    selectedLimit.value?.available !== false &&
    (!isStripeSelected.value ||
      (billingInfo.name.trim() !== '' && billingInfo.email.trim() !== '')),
)

// Subscription method availability uses the converted gateway charge including fees, since
// limits apply to the amount paid to that gateway.
const subMethodOptions = computed<PaymentMethodOption[]>(() => {
  const planPrice = selectedPlan.value?.price ?? 0
  return enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    const currency = normalizePaymentCurrency(ml?.currency)
    const baseAmount = subscriptionPaymentAmountForCurrency(planPrice, currency)
    return {
      type,
      fee_fixed: ml?.fee_fixed ?? 0,
      display_name: ml?.display_name,
      fee_rate: ml?.fee_rate ?? 0,
      available:
        ml?.available !== false &&
        baseAmount !== null &&
        amountFitsMethod(calculateFeeBreakdown(baseAmount, type).payAmount, type),
    }
  })
})

const subscriptionFeeBreakdown = computed(() => {
  const baseAmount = subscriptionPaymentAmountForCurrency(
    selectedPlan.value?.price ?? 0,
    selectedCurrency.value,
  )
  return calculateFeeBreakdown(baseAmount ?? 0, selectedMethod.value)
})
const subTotalAmount = computed(() => subscriptionFeeBreakdown.value.payAmount)
// Currency rejection remains visible even when every method is unavailable, so
// buyers can distinguish a missing exchange rate from an amount-limit error.
const subscriptionCurrencyUnavailable = computed(
  () =>
    subscriptionPaymentAmountForCurrency(selectedPlan.value?.price ?? 0, selectedCurrency.value) ===
    null,
)

const canSubmitSubscription = computed(
  () =>
    selectedPlan.value !== null &&
    !subscriptionCurrencyUnavailable.value &&
    amountFitsMethod(subTotalAmount.value, selectedMethod.value) &&
    selectedLimit.value?.available !== false &&
    (!isStripeSelected.value ||
      (billingInfo.name.trim() !== '' && billingInfo.email.trim() !== '')),
)

// Checkout display selects the recharge or subscription totals using the current tab and
// selected plan, keeping the summary consistent.
const isSubscriptionCheckout = computed(
  () => activeTab.value === 'subscription' && selectedPlan.value !== null,
)
const checkoutMethodOptions = computed(() =>
  isSubscriptionCheckout.value ? subMethodOptions.value : methodOptions.value,
)
const checkoutFeeBreakdown = computed(() =>
  isSubscriptionCheckout.value ? subscriptionFeeBreakdown.value : rechargeFeeBreakdown.value,
)

// The summary uses a shorter count-up than the landing page so preset changes settle
// quickly. The payment button and submission retain the exact current checkout values.
const RECHARGE_COUNT_UP_MS = 500

// Interpolate the principal once so every visible fee and credit follows the same
// progression. Changes in tab, method, or currency reset the count to avoid showing
// the old amount under a new set of payment terms.
const animatedRechargeAmount = useCountUp(
  validAmount,
  RECHARGE_COUNT_UP_MS,
  () => `${activeTab.value}:${selectedMethod.value}:${selectedCurrency.value}`,
)
const isRechargeAmountAnimating = computed(
  () => activeTab.value === 'recharge' && animatedRechargeAmount.value !== validAmount.value,
)
const displayedCheckoutFeeBreakdown = computed(() =>
  isRechargeAmountAnimating.value
    ? calculateFeeBreakdown(animatedRechargeAmount.value, selectedMethod.value)
    : checkoutFeeBreakdown.value,
)
const displayedCreditedAmount = computed(() =>
  isRechargeAmountAnimating.value
    ? calculateRechargeCredit(animatedRechargeAmount.value, balanceRechargeMultiplier.value)
    : creditedAmount.value,
)

// Actual fees control row visibility and screen-reader text. Stable keys let each
// row retain its outgoing content when the corresponding actual fee reaches zero.
const checkoutFeeRows = computed(() => {
  const { fixedFee, rateFee, feeRate, totalFee } = checkoutFeeBreakdown.value
  const displayedFees = displayedCheckoutFeeBreakdown.value
  return [
    { key: 'fixed', label: t('payment.fixedFee'), amount: fixedFee, displayAmount: fixedFee },
    {
      key: 'rate',
      label: `${t('payment.rateFee')} (${feeRate}%)`,
      amount: rateFee,
      displayAmount: displayedFees.rateFee,
    },
    {
      key: 'total',
      label: t('payment.feeTotal'),
      amount: totalFee,
      displayAmount: displayedFees.totalFee,
    },
  ]
})
const checkoutTotalAmount = computed(() =>
  isSubscriptionCheckout.value ? subTotalAmount.value : totalAmount.value,
)
// A repeated amount, currency and gateway use the existing unpaid order.
const matchingRecharge = computed(() =>
  pendingRecharges.value.find(
    (order) =>
      (normalizeVisibleMethod(order.payment_type) || order.payment_type) === selectedMethod.value &&
      order.pay_amount === checkoutTotalAmount.value &&
      normalizePaymentCurrency(order.currency) === selectedCurrency.value &&
      order.amount === creditedAmount.value,
  ),
)
const checkoutAction = computed(() =>
  matchingRecharge.value ? t('payment.qr.continuePayment') : t('payment.createOrder'),
)
const checkoutCanSubmit = computed(
  () =>
    !pendingLoading.value &&
    selectedMethod.value !== '' &&
    (isSubscriptionCheckout.value ? canSubmitSubscription.value : canSubmit.value),
)
const checkoutBaseLabel = computed(() =>
  isSubscriptionCheckout.value ? t('payment.orders.amount') : t('payment.paymentAmount'),
)
const checkoutBaseText = computed(() => {
  if (isSubscriptionCheckout.value && selectedPlan.value) {
    return formatSelectedSubscriptionPaymentAmount(selectedPlan.value.price)
  }
  return formatSelectedPaymentAmount(validAmount.value)
})

/**
 * handleCheckoutSubmit dispatches the shared checkout action to recharge or subscription
 * submission.
 */
function handleCheckoutSubmit() {
  if (submitting.value || pendingLoading.value || paymentPhase.value !== 'select') return
  if (matchingRecharge.value) {
    void resumeRecharge(matchingRecharge.value)
    return
  }
  if (isSubscriptionCheckout.value) {
    void confirmSubscribe()
    return
  }
  void handleSubmitRecharge()
}

// Switch to an available method using the same final charge as the submit button.
// Watching checkout options also covers plan, currency, fee, and tab changes.
watch(
  () => [checkoutMethodOptions.value, selectedMethod.value] as const,
  ([options, method]) => {
    if (!method || options.some((option) => option.type === method && option.available)) return
    const available = options.find((option) => option.available)
    if (available) selectedMethod.value = available.type
  },
)

watch(defaultBillingName, fillBillingNameFromUser, { immediate: true })
watch(registeredEmail, fillBillingEmailFromUser, { immediate: true })

/**
 * defaultRechargeAmount selects a calm recommended preset (preferring 100) within
 * the configured global range so the checkout receipt opens populated instead of zero.
 */
function defaultRechargeAmount(): number | null {
  const min = globalMinAmount.value
  const max = globalMaxAmount.value
  const inRange = (val: number) => (min <= 0 || val >= min) && (max <= 0 || val <= max)
  if (inRange(100)) return 100
  const preset = RECHARGE_PRESET_AMOUNTS.find(inRange)
  if (preset !== undefined) return preset
  return min > 0 ? min : null
}

const planValiditySuffix = computed(() => {
  if (!selectedPlan.value) return ''
  return validitySuffixOf(selectedPlan.value, t)
})

/**
 * hasPlanQuota reports whether the selected plan has a positive quota limit.
 */
function hasPlanQuota(value: number | null | undefined): boolean {
  return value != null && value > 0
}

/**
 * handleSubmitRecharge starts recharge after amount eligibility and billing validation
 * pass. An existing submission leaves state unchanged; the checkout controller receives
 * the current positive amount and balance order type.
 */
async function handleSubmitRecharge() {
  if (!canSubmit.value || submitting.value) return
  if (!validateStripeBillingInfo()) return
  await createOrder(validAmount.value, 'balance')
}

/**
 * confirmSubscribe validates billing and rechecks duplicate-plan acknowledgement before
 * creating an order. A plan can become active after selection, so an unacknowledged
 * duplicate opens the confirmation dialog again. Its callback records the acknowledged
 * plan ID before requesting the subscription order. If no duplicate prompt is needed,
 * creation proceeds with the selected plan's price and ID; an absent selection or active
 * submission leaves checkout unchanged.
 */
async function confirmSubscribe() {
  if (!selectedPlan.value || !canSubmitSubscription.value || submitting.value) return
  if (!validateStripeBillingInfo()) return
  const plan = selectedPlan.value
  // A plan can become active after selection, so check again before creating the order unless
  // this plan was already acknowledged.
  if (duplicatePlanAcknowledgedId.value !== plan.id && (await hasActivePlan(plan.id))) {
    openDuplicatePlanDialog(plan, () => {
      duplicatePlanAcknowledgedId.value = plan.id
      void confirmSubscribe()
    })
    return
  }
  await createOrder(plan.price, 'subscription', plan.id)
}

// loadCheckout reads checkout configuration, then restores any existing payment
// and applies the requested plan selection. A configuration failure keeps the
// page on its retry state; later recovery errors use the existing payment feedback.
async function loadCheckout() {
  loading.value = true
  checkoutLoadFailed.value = false
  let configurationLoaded = false
  try {
    const res = await paymentAPI.getCheckoutInfo()
    checkout.value = res.data
    configurationLoaded = true
    if (enabledMethods.value.length) {
      const order: readonly string[] = METHOD_ORDER
      const sorted = [...enabledMethods.value].sort((a, b) => {
        const ai = order.indexOf(a)
        const bi = order.indexOf(b)
        return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi)
      })
      selectedMethod.value = sorted[0]
    }
    await restorePayment()
    await resumeWechatPaymentFromQuery()
    if (
      amount.value === null &&
      !checkout.value.balance_disabled &&
      paymentPhase.value === 'select'
    ) {
      amount.value = defaultRechargeAmount()
    }
    if (checkout.value.balance_disabled) {
      activeTab.value = 'subscription'
    }
    if (paymentPhase.value === 'select' && route.query.tab === 'subscription') {
      activeTab.value = 'subscription'
      const planId = Number(route.query.plan)
      if (planId > 0) {
        const plan = checkout.value.plans.find((item) => item.id === planId)
        if (plan) {
          await selectPlan(plan)
        }
      } else if (route.query.group) {
        const groupId = Number(route.query.group)
        const groupPlans = checkout.value.plans.filter((plan) =>
          isPlanAvailableForGroup(plan, groupId),
        )
        if (groupPlans.length === 1) {
          await selectPlan(groupPlans[0])
        } else if (groupPlans.length > 1) {
          renewGroupId.value = groupId
          showRenewalModal.value = true
        }
      }
    }
  } catch (err: unknown) {
    if (configurationLoaded) {
      appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
    } else {
      checkoutLoadFailed.value = true
    }
  } finally {
    loading.value = false
  }
  // A background subscription refresh can fail independently of checkout loading; the existing
  // store list remains available to the plan cards.
  subscriptionStore.fetchActiveSubscriptions().catch(() => {})
}
// selectedMethodDisplayLabel mirrors the docked dial channel name inside the obsidian pass header.
const selectedMethodDisplayLabel = computed(() => {
  if (!selectedMethod.value) return ''
  const custom = checkout.value.methods[selectedMethod.value]?.display_name?.trim()
  if (custom) return custom
  return t(`payment.methods.${selectedMethod.value}`, selectedMethod.value)
})

// vaultBaseSharePercent proportions existing wallet balance against incoming recharge credit.
const vaultBaseSharePercent = computed(() => {
  const base = Math.max(0, currentUserBalance.value)
  const total = base + Math.max(0, displayedCreditedAmount.value)
  if (total <= 0) return 0
  return Math.min(92, Math.max(8, Math.round((base / total) * 100)))
})

onMounted(() => void loadCheckout())
onBeforeUnmount(() => {
  if (pendingSpotlightFrame !== 0) {
    window.cancelAnimationFrame(pendingSpotlightFrame)
    pendingSpotlightFrame = 0
  }
})
useLocaleRefresh(async () => {
  if (checkoutLoadFailed.value) {
    await loadCheckout()
    return
  }
  const { data } = await paymentAPI.getCheckoutInfo()
  checkout.value = data
  if (selectedPlan.value)
    selectedPlan.value = data.plans.find((plan) => plan.id === selectedPlan.value?.id) || null
})
</script>

<style scoped>
@media (max-width: 767px) {
  .purchase-viewport .input {
    min-height: 2.75rem;
    font-size: 1rem;
  }
}

/* Clip during horizontal page transitions; restore overflow afterward so the sticky summary and overlays can extend normally. */
.purchase-viewport:has(.purchase-slide-enter-active, .purchase-slide-leave-active) {
  overflow: clip;
}

.purchase-slide-enter-active,
.purchase-slide-leave-active {
  transition:
    opacity var(--motion-fast) var(--motion-ease),
    transform var(--motion-fast) var(--motion-ease);
}

.purchase-slide-enter-from {
  opacity: 0;
  transform: translateX(calc(var(--purchase-direction) * 14px));
}

.purchase-slide-leave-to {
  opacity: 0;
  transform: translateX(calc(var(--purchase-direction) * -14px));
}

/*
 * Two-tone obsidian monolith pass: dark palette ink above with a luminous terracotta top
 * filament, perforated ticket seam, and warm translucent frosted washi tear-off stub below.
 */
.purchase-monolith {
  border-radius: var(--radius-surface);
  box-shadow: 0 26px 56px -28px rgb(20 20 19 / 0.34);
}

.purchase-monolith-body {
  --spot-x: 82%;
  --spot-y: 18%;
  --spot-opacity: 0;
  border-radius: var(--radius-surface) var(--radius-surface) 0 0;
  background: linear-gradient(
    160deg,
    color-mix(in srgb, var(--tr-color-brand) 95%, white 5%) 0%,
    var(--tr-color-brand) 100%
  );
  color: var(--tr-color-brand-contrast);
  box-shadow: inset 0 1px 0 rgb(var(--color-primary-400) / 0.65);
}

.purchase-monolith-spotlight {
  opacity: var(--spot-opacity);
  transition: opacity var(--motion-normal) var(--motion-ease);
  background: radial-gradient(
    340px circle at var(--spot-x) var(--spot-y),
    rgb(var(--color-primary-400) / 0.2) 0%,
    rgb(255 255 255 / 0.05) 38%,
    transparent 72%
  );
}

.purchase-monolith-body.card-hover:hover {
  transform: none;
  border-top-color: transparent;
  background: linear-gradient(
    160deg,
    color-mix(in srgb, var(--tr-color-brand) 92%, white 8%) 0%,
    var(--tr-color-brand) 100%
  );
  box-shadow: inset 0 1px 0 rgb(var(--color-primary-400) / 0.78);
}

.purchase-monolith-body:only-child {
  border-radius: var(--radius-surface);
}

.dark .purchase-monolith-body,
.dark .purchase-monolith-body.card-hover:hover {
  transform: none;
  border: 1px solid rgb(255 255 255 / 0.14);
  border-bottom: 0;
  background: linear-gradient(
    160deg,
    color-mix(in srgb, var(--tr-color-surface) 95%, white 5%) 0%,
    color-mix(in srgb, var(--page-bg) 96%, black 4%) 100%
  ) !important;
  color: var(--tr-color-text);
  box-shadow: inset 0 1px 0 rgb(var(--color-primary-400) / 0.58) !important;
}

.dark .purchase-monolith-body:only-child {
  border-bottom: 1px solid rgb(255 255 255 / 0.12);
}

.purchase-monolith-cta {
  background: var(--tr-color-brand-contrast);
  color: var(--tr-color-brand);
  box-shadow: 0 8px 20px -10px rgb(0 0 0 / 0.45);
}

.purchase-monolith-cta:hover:not(:disabled) {
  background: color-mix(in srgb, var(--tr-color-brand-contrast) 88%, var(--tr-color-accent));
  color: var(--tr-color-brand);
}

.dark .purchase-monolith-cta {
  background: var(--tr-color-brand);
  color: var(--tr-color-brand-contrast);
}

.dark .purchase-monolith-cta:hover:not(:disabled) {
  background: var(--tr-color-brand-hover);
  color: var(--tr-color-brand-contrast);
}

.purchase-monolith-seam {
  position: relative;
  display: flex;
  align-items: center;
  height: 1px;
  padding-inline: 0.75rem;
  border-inline: 1px solid var(--tr-color-border);
  background: color-mix(in srgb, var(--tr-color-surface) 90%, transparent);
}

.purchase-monolith-seam::before,
.purchase-monolith-seam::after {
  content: '';
  position: absolute;
  top: 50%;
  width: 0.75rem;
  height: 0.75rem;
  border-radius: 9999px;
  transform: translateY(-50%);
  background: var(--page-bg);
  box-shadow: inset 0 0 0 1px rgb(20 20 19 / 0.09);
}

.purchase-monolith-seam::before {
  left: -0.375rem;
}

.purchase-monolith-seam::after {
  right: -0.375rem;
}

.dark .purchase-monolith-seam::before,
.dark .purchase-monolith-seam::after {
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 0.12);
}

.purchase-monolith-stub {
  border-inline: 1px solid var(--tr-color-border);
  background: color-mix(in srgb, var(--tr-color-surface) 90%, transparent);
  backdrop-filter: blur(18px) saturate(145%);
  -webkit-backdrop-filter: blur(18px) saturate(145%);
}

.purchase-monolith-stub-last {
  border-bottom: 1px solid var(--tr-color-border);
  border-radius: 0 0 var(--radius-surface) var(--radius-surface);
}

@media (prefers-reduced-motion: reduce) {
  .purchase-monolith-spotlight {
    display: none;
  }

  .purchase-slide-enter-active,
  .purchase-slide-leave-active {
    transition: none;
  }
}
</style>
