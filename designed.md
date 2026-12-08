# TokenRouter design

> **For AI agents and developers.** This file is the source of truth for all UI work in this project. Read it fully before creating or changing any screen, component, style or copy. Do not invent tokens, colors, fonts or patterns outside it. Machine-readable values are in `tokens.json`. If a change needs something new, update this file and `tokens.json` first, then build. Do not use emojis or em dashes anywhere in the UI or copy.

Version: 1.0
Last updated: 2026-12-04
Mode: unified (editorial gallery calibration) because TokenRouter pairs high-density API telemetry and billing consoles with calm public product storytelling.

## 1. Brief

Product: TokenRouter is an AI model API gateway for text, image, and video models with unified routing, usage analytics, API key management, and billing.
Core job: Connect applications to multiple AI model providers through one API key while inspecting real-time usage, latency, and cost.
Users: Developers, AI product teams, and gateway administrators on desktop browsers and mobile viewports.
Platforms: Web (Vue 3, Tailwind CSS, desktop and mobile responsive).
Feel: Calm, architectural, precise / not: generic SaaS, neon dark-tech, boxed card grids.
Signature detail: Classical serif sculptural numerals paired with Chang Ban Dian Song display headings, feathered top-hairline washi surfaces, and a 60px hover-to-expand ghost navigation rail.

## 2. Brand

### Color

Seed: Warm terracotta (`#c96442`, hue ~15 deg) anchored against sunlit parchment (`#f5f4ed`) and near-black ink (`#141413`). Alternate user-switchable palettes (Pearl `#27272a` and Linear Indigo `#5e6ad2`) override the primary RGB channels and surface tokens while preserving role contrast.

| Scale | 50 | 100 | 200 | 300 | 400 | 500 | 600 | 700 | 800 | 900 | 950 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| primary | `#fdf5f1` | `#f9e7de` | `#f2cebc` | `#e6ab90` | `#d97757` | `#c96442` | `#b05434` | `#934429` | `#763722` | `#5f2d1d` | `#34180e` |
| neutral | `#faf9f5` | `#f5f4ed` | `#e8e6dc` | `#d5d0c7` | `#b0aea5` | `#767169` | `#5e5d59` | `#413e39` | `#30302e` | `#1c1c1a` | `#141413` |
| success | | | | | `#34d399` | `#10b981` | | `#047857` | | | |
| warning | | | | | `#fbbf24` | | | `#b45309` | | | |
| error | | | | | `#f87171` | | `#b53333` | | | | |
| info | | | | | `#828fff` | | `#4e59c2` | | | | |

Roles

| Role | Light | Dark | Use |
|---|---|---|---|
| bg | `#f5f4ed` | `#141413` | Page canvas (`--page-bg`) |
| surface | `#faf9f5` | `#1c1c1a` | Elevated panels, dialogs, dropdowns (`--tr-color-surface`) |
| surface-sunken | `#f0eee6` | `#222220` | Sticky table headers (`--table-header-bg`) |
| border | `#e8e6dc` | `#30302e` | Hairline dividers and input borders (`--tr-color-border`) |
| text | `#141413` | `#faf9f5` | Primary ink (`--tr-color-text`) |
| text-secondary | `#413e39` | `#f5f4ed` | Secondary button and menu item labels (`--tr-color-text-secondary`) |
| text-muted | `#5e5d59` | `#b0aea5` | Secondary captions and labels (`--tr-color-text-muted`) |
| brand | `#141413` | `#faf9f5` | Primary action fill and high-contrast brand ink (`--tr-color-brand`) |
| brand-hover | `#262624` | `#e8e6dc` | Primary action hover fill (`--tr-color-brand-hover`) |
| on-brand | `#faf9f5` | `#141413` | Label on primary action (`--tr-color-brand-contrast`) |
| primary | `#b05434` | `#d97757` | Interactive accent text and links passing WCAG AA 4.5:1 |
| primary-accent | `#c96442` | `#d97757` | Graphical indicators, active hanko marks, chart primary curves (3:1 UI contrast) |
| focus-ring | `#b05434` | `#d97757` | Keyboard `:focus-visible` outlines |
| success / warning / error / info | `#047857` / `#b45309` / `#b53333` / `#4e59c2` | `#10b981` / `#fbbf24` / `#f87171` / `#828fff` | Semantic status paired with text or icons |

Rules: Use `primary-600` (`#b05434`) for light-mode accent text because `primary-500` (`#c96442`) measures 3.54:1 on `#f5f4ed` and belongs only on graphical indicators, borders, and focus marks. Never rely on color alone for status. Keep brand accent under 5 percent of any screen. Shared chrome (buttons, menus, dialogs, toasts, settings tabs) reads the role variables above, and Pearl and Indigo override brand, surface, and text roles, so never hard-code terracotta neutrals in shared components.

### Typography

| Role | Family | Source | Fallback | Why |
|---|---|---|---|---|
| Display | Chang Ban Dian Song | Bundled WOFF2 (`frontend/src/assets/fonts/`) | System UI sans | Distinctive geometric pixel-song identity on the one page or hero title per screen (`h1`, `.page-title`, `.type-display`) |
| Serif | `ui-serif`, Georgia, Cambria | System serif stack (`--font-serif`) | Times New Roman, serif | Editorial classical contrast for hero KPI figures, counts, and inline pricing |
| Body | `-apple-system`, BlinkMacSystemFont, Segoe UI, Roboto | System sans (`--font-app`) | sans-serif | Crisp legibility across dense tables, forms, and multilingual Chinese/English UI |
| Mono | `ui-monospace`, SFMono-Regular, Menlo, Consolas | System monospace (`--font-mono`) | monospace | Tabular alignment for model IDs, API keys, timestamps, and metrics |

| Token | Size | Line height | Weight | Tracking | Use |
|---|---|---|---|---|---|
| display | `clamp(2.15rem, 3.8vw, 3.25rem)` (hero up to `5.65rem`) | 1.06 (hero 0.98) | 300 | -0.042em | Hero and page masthead titles |
| figure | `clamp(2rem, 7.2vw, 6.4rem)` | 0.88 to 1.0 | 300 | -0.045em | Sculptural KPI totals and counters (`font-serif`) |
| headline | `clamp(1.5rem, 2.2vw, 1.875rem)` | 1.18 | 600 | -0.024em | Section headings (`.type-section-title`, body sans) |
| title | 16px to 18px | 1.35 | 500 to 600 | -0.02em | Brand wordmark, card and feature titles (`.type-item-title`), modal titles |
| body | 14px | 1.6 | 400 | 0 | Paragraphs, descriptions, table cells |
| label | 13px | 1.4 | 500 | 0.01em | Sentence-case table headers, sidebar section headers, metric labels |
| caption | 12px | 1.4 | 400 | 0 | Dense secondary metadata and timestamps (12px floor enforced by `check:ui`) |

Voice rules:

1. One pixel display heading per screen. Base styles apply the display face only to `h1`, `.page-title`, and `.type-display`; `h2` to `h6`, dialog titles, and empty-state titles use the body sans stack.
2. Serif belongs to money and KPI figures. Method names, labels, and headings stay sans.
3. Each heading level must be visibly distinct: page title, then `.type-section-title`, then `.type-item-title`. Do not style a section heading at item size.

### Iconography

Set: Custom unified inline SVG registry (`frontend/src/components/icons/registry.ts`) plus provider/model brand marks. Style: crisp outline (`1.5` to `1.75` stroke). Sizes: 16px (`sm`), 20px (`md`), 24px (`lg`).

### Imagery and illustration

Orbital monolith stage artwork (`frontend/src/assets/hero-dither-art.jpg`) bleeds to `y = 0` on `/home` (edge-feathered right plate with top readability veil) and `/login` (left 7-column full-bleed stage). Ambient WebGL topography (`Topography.vue`), `GradientASCII.vue`, `DitherVeil.vue`, `FallingText.vue`, and `MicroSlats.vue` load lazily, carry `aria-hidden="true"`, and respect `prefers-reduced-motion`. In console pages the topography backdrop is masked to the lower viewport (`.console-backdrop` in `AppLayout.vue`) so contour lines never run behind titles or large figures.

### Voice and tone

Traits: Clear, direct, calm.
Copy rules: Sentence case for headings, labels, and table columns; action verbs on buttons; concrete error fixes; no emojis and no em dashes.

## 3. Tokens

Spacing: 4px base grid (`4, 8, 12, 16, 20, 24, 32, 40, 48, 64`). Console horizontal gutters scale fluidly via `clamp(1.25rem, 2.8vw, 3.25rem)`.
Radii: Micro-chamfer architectural scale enforced by `radiusTheme.spec.js` and `check:ui`: `compact` 2px, `control` 3px, `surface` 4px, `dialog` 6px, `full` 9999px (pills and avatars).
Borders: 1px translucent hairlines (`rgb(20 20 19 / 0.08 to 0.14)` in light mode, `rgb(255 255 255 / 0.08 to 0.14)` in dark mode). No four-sided heavy drop-shadow boxes on content cards.
Elevation: Level 0 open canvas (`--page-bg`), Level 1 feathered top-hairline `.card` / `.washi-folio` / `.table-ledger`, Level 2 frosted overlays (`.dropdown`, `.action-menu`), Level 3 `.modal-content` dialogs.
Materials: Backdrop blur reserved for navigation chrome (`.site-header`, `.sidebar::before`), sticky curatorial rails (`.washi-folio`), and floating overlays (`.dropdown`, `.modal-content`). Content cards feather smoothly to transparent at their bottom edge.
Motion: `--motion-fast` 150ms, `--motion-normal` 200ms, `--motion-layout` 220ms; easing `--motion-ease: cubic-bezier(0.23, 1, 0.32, 1)`, spring `--motion-spring: cubic-bezier(0.22, 1, 0.36, 1)`, exit `cubic-bezier(0.4, 0, 1, 1)`. Scroll choreography pairs `useScrollAtmosphere` (one shared rAF-throttled scroll source feeding the header elevation, scroll ink thread, and bounded hero parallax) with `vScrollReveal` (one-shot IntersectionObserver spatial lift on `/home`, `/admin/dashboard`, and `/docs`). `.card-hover` sheets carry a pointer-following light pool driven by one delegated listener (`utils/pointerSheen.ts`), mouse only. Reduced motion sets durations to 1ms, zeroes parallax, settles scroll reveals immediately, disables the pointer light, and stops ambient loops.
Motion language: Fast, restrained spatial entrance with subtle follow-through and zero bounce.
Breakpoints: Mobile `< 640px`, Tablet `640px to 1023px`, Desktop `>= 1024px` (`lg`), Wide `>= 1280px` (`xl`).

## 4. Layout and navigation

- Public pages (`/home`, `/models`, `/docs`, `/key-usage`, `/legal/*`): Fixed top `AppHeader`. `/home` and `/login` use `.site-header-hero` (transparent, borderless at `y = 0`, frosted on scroll).
- Console pages (`/dashboard`, `/keys`, `/usage`, `/profile`, `/admin/*`): Full-height `60px` desktop collapsed ghost rail (`AppSidebar`) expanding smoothly to `240px` as an overlay on hover without shifting `<main>`, paired with a mist-dissolved contextual console header (`site-header-console`).
- Exhibition masthead: Shared `AppLayout` `<header class="page-heading">` anchors every console page with a bottom hairline; `/dashboard` uses an inline single-baseline masthead above a unified `8:4` exhibition wall and sticky washi curatorial pillar.

## 5. Components

| Component | Variants | Sizes | States | Notes |
|---|---|---|---|---|
| Button (`.btn`) | primary, secondary, ghost, danger, success, warning | sm (32px), default (36px), lg (48px), icon | default, hover, focus-visible, active, disabled | Primary fills with the `brand` role (Near Black `#141413` in light, Ivory `#faf9f5` in dark, zinc or cool ink under Pearl and Indigo) |
| Input (`.input`) | text, search, trigger, error | 36px baseline | default, hover, focus, error, disabled | Translucent warm fill with 2px focus ring |
| Card (`.card`, `.glass-card`, `.washi-folio`) | feathered top-hairline, sticky folio | fluid | default, hover (`.card-hover`) | Dissolves downward to transparent; zero four-sided box seams |
| Table (`.table-ledger`, `DataTable`, `.table-container`) | desktop sticky ledger, mobile stacked cards | fluid | loading, empty, sortable, sticky columns | 13px sentence-case headers; transparent sticky columns until horizontal scroll |
| Badge (`.badge`) | primary, success, warning, danger, gray, purple | compact pill | static | Hairline border (`border-current/15`) + 10% tint |
| EmptyState | default, slotted icon/action | centered | empty | Hairline circle icon + display title + primary CTA |

## 6. Key screens

| Screen | Purpose | Main components | Empty / loading / error |
|---|---|---|---|
| `/home` | Public flagship landing | Transparent `AppHeader`, layered hero with `hero-dither-art.jpg` + `GradientASCII`, below-fold serif stats ledger, `DitherVeil`, featured models, `FallingText`, `MicroSlats`, footer | Skeletons for featured models; provider icons fallback on stats error |
| `/login` | Authentication | `AuthLayout` borderless header + full-bleed architectural stage + frameless form column | Inline validation and agreement gate |
| `/dashboard` | User telemetry overview | Inline exhibition masthead, `UserDashboardUsageChart` (serif numeral + real-data kinetic ribbon + Chart.js + sticky washi pillar), `UserDashboardHeatmap`, `UserDashboardAnnouncements`, `UserDashboardQuickActions` | Chart/row skeletons, empty states, independent section error handling |
| `/models` | Model catalog and pricing | `ModelMarketplaceView`, serif count, hairline billing note, sticky filter rail, feathered `ModelOfferCard` + serif `ModelPriceSummary` | `ModelMarketplaceSkeleton`, empty filter reset, monitoring retry |
| `/purchase` | Recharge and plan checkout | 3-stage horological triptych on `xl` (2-col on `md`/`lg`), integrated masthead with live balance trajectory, dual-rail scrubbable vernier `AmountInput` with container-adaptive calibration matrix, sculpted urushi-obsidian spoked tourbillon `PaymentMethodSelector` dial with Roman curatorial folio, etched `.purchase-monolith` with vault bar and perforated tear-off stub, and `SubscriptionPlanCard` pricing grid | `PurchaseSkeleton`, unavailable state, `LoadErrorState` |
| `/subscriptions` | Active plan dossier | Full-width 3-zone dossier strips (identity folio, parallel serif quota ruler bank or monumental infinity mark, vertical action rail) | Horizontal dossier skeleton, `EmptyState` |
| `/redeem` | Benefit code redemption | Centered ceremonial redemption desk with serif balance/concurrency readouts above an asymmetric activity ledger and sticky companion folio | `ContentSkeleton`, circular hairline empty state |
| `/affiliate` | Partner referrals and earnings | Top dual-column invitation broadsheet hero + sticky invite pass, open 3-column serif funnel strip with inline transfer, frameless invitees ledger | Broadsheet skeleton, dashed empty invitees box |
| `/orders` | Order history and invoices | Swiss statement masthead tally + monospace order references + serif payment amounts in `OrderTable` and hairline detail/refund dialogs | `TableSkeletonBody`, `OrderTable` empty state |
| `/keys` | API key management | `KeysView` serif total/active masthead tally, hairline toolbar, `TablePageLayout` + `DataTable` | Loading skeletons, empty CTA, create/edit modals |
| `/usage` & `/admin/usage` | Usage analytics and logs | `UsageStatsCards` (aligned 4-column serif KPIs), charts, `DataTable` | Summary unavailable notice, skeletons, empty table |

## 7. Platform notes

Web application built with Vue 3, Vite, TypeScript, and Tailwind CSS (`frontend/`). Contract tests enforce font stacks (`fontTheme.spec.js`), radii (`radiusTheme.spec.js`), UI tokens (`check:ui`), comments (`check:comments`), imports (`check:imports`), and scoped dark-mode rules (`uiControlsContract.spec.ts`).

## 8. Accessibility

Target: WCAG 2.2 AA. Contrast verified with `designed` `contrast.mjs` on 2026-12-04: all 30 foreground/background role pairs pass in both light (4.55:1 to 17.50:1) and dark (5.47:1 to 17.50:1) themes. Skip-to-content link, `:focus-visible` 2px rings, semantic landmarks, `aria-hidden` on decorative visuals, and full `prefers-reduced-motion` and `prefers-reduced-transparency` fallbacks are active.

## 9. Internationalisation

Languages: Simplified Chinese (`zh`) and English (`en`). RTL: no. Flexible control widths avoid fixed button clipping across translated labels; `Intl` formatting handles numbers, currency, and dates.

## 10. Do not

- No emojis and no em dashes in UI, copy, or design documentation.
- No four-sided boxed card cages or heavy drop shadows on content cards.
- No rotated vertical edge text, decorative non-interactive eyebrow pills, fake live-status dots over artwork, or `01` leading-zero list prefixes.
- No light-mode body text rendered in `primary-500` (`#c96442`); use `primary-600` (`#b05434`) or ink neutrals instead.
- No arbitrary pixel radii outside `2 / 3 / 4 / 6 / 9999px` and no font sizes below `12px`.

## 11. Changelog

| Date | Change | Why |
|---|---|---|
| 2026-12-04 | Created from audit | Codified live tokens, verified 30/30 WCAG AA contrast pairs, and recorded off-token drift fixes from `designed` audit |
| 2026-12-04 | Motion and global sync | Added `--motion-spring`, `useScrollAtmosphere`, `vScrollReveal`, scroll ink thread, and unified remaining admin, subscription, and dialog surfaces |
| 2026-12-04 | Palette-aware chrome and pointer light | Added `text-secondary` and `brand-hover` roles with Pearl and Indigo overrides, moved buttons, menus, modals, toasts, and settings tabs onto role variables, aligned chart lead color to `#c96442` and chart ink to `#413e39`, shared one scroll source, and added the `.card-hover` pointer light |
| 2026-12-04 | Batch 1 commerce gallery rooms | Gave `/purchase`, `/subscriptions`, `/redeem`, `/affiliate`, and `/orders` distinct exhibition compositions under unified palettes, typography, and Topography backdrop |
| 2026-12-04 | Purchase atelier monolith upgrade | Upgraded `/purchase` to an integrated underline-tab masthead, monumental editable serif figure + logarithmic drafting ruler, gallery payment plaques, and a sticky two-tone obsidian `.purchase-monolith` with perforated tear-off rate stub |
| 2026-12-04 | Rotary payment method dial | Replaced the flat payment grid with a 72-tick circular escapement dial supporting shortest-path orbital rotation, pointer drag, mouse-wheel detents, keyboard navigation, and a synchronized station index |
| 2026-12-04 | Horological Treasury bold upgrade | Upgraded `/purchase` into a 3-stage `xl` horological triptych with a dual-rail 41-tick vernier slide-rule and container-adaptive calibration matrix, an urushi-obsidian spoked tourbillon chronograph dial with Roman curatorial folio, and an etched `.purchase-monolith` pass with luminous vault bar and rAF spotlight |
| 2026-12-04 | Stage artwork replacement | Replaced `frontend/src/assets/hero-dither-art.jpg` across `/home` and `AuthLayout` pages with the user-supplied orbital monolith stage artwork |
| 2026-12-08 | Heading voices and payment dedupe | Limited the pixel face to page titles, added section and item heading roles, replaced the payment roster beside the dial with one detail plate (roster kept only above twelve methods), and masked the console topography to the lower viewport |
| 2026-12-08 | Full-site aesthetic pass | Added `text-label` Tailwind scale, `.type-datum-label`, and `.hanko-seal`; unified admin and team charts onto `useChartTheme`; refined `HomeView` 7:5 Roman-indexed features, `AuthLayout` backdrop mask and mobile horizon band, `NotFoundView` broken-orbit 404, `EmptyState` orbital hairline, `PaymentQRCodeView` viewfinder receipt, `PaymentResultView` hanko seal, and `UsageRankingView` feathered surfaces |
| 2026-12-08 | Tactile interactive primitives | Ported `HoldButton`, `FuseButton`, `SlideCommit`, `ScrubField`, `WakeSlider`, `StatusMark`, `CallChip`, `ThoughtLine`, and `SloshGauge` to native Vue 3 in `components/common/` and wired all nine into production views (`TaskHistoryView`, `TeamView`, `ConfirmDialog`, `PaymentQRCodeView`, `ChatView`, `ChatMcpPanel`, `RedeemView`, `SubscriptionsView`, and `CreativeCanvas`) |
| 2026-12-08 | Tactile scenarios expanded | `ConfirmDialog` now uses `HoldButton` for every `danger` confirmation unless `holdToConfirm` is set explicitly; `StatusMark` glyphs added to order status, group monitoring, dashboard live stats, key status, admin proxy, subscription, redeem-code and promo-code status badges, and request detail state; `ScrubField` added to the purchase amount header and `ThoughtLine` to the chat first-token wait |
| 2026-12-08 | `ShinyText` integrated | Ported React Bits `ShinyText` as native Vue 3 `ShinyText.vue` with CSS variable and `currentColor` resolution, linear-light gradient blending, and reduced-motion fallback; wired into the `HomeView` hero title (single view-triggered terracotta sweep) and closing dark signal band, plus the `PaymentView` subscription savings badge and `SubscriptionPlanCard` discount pill |
| 2026-12-08 | Core pages high-visibility visual upgrade | Upgraded `.card`, `.glass-card`, and `.card-hover` in `style.css` to frosted paper surfaces with perimeter hairlines, top rim highlights, and terracotta hover elevation; added `.editorial-hero-band` obsidian anchor plates across `HomeView` metrics ribbon, `KeysView` key-vault count strip, `UsageStatsCards` hero token tile, and `ModelMarketplaceView` counter plaque; added looping terracotta `ShinyText` masthead sweeps on `HomeView`, `DashboardView`, `ModelMarketplaceView`, and `PaymentView`, framed `UserDashboardUsageChart` in an elevated terracotta-rimmed card, and highlighted discounted/active `SubscriptionPlanCard` items |
| 2026-12-08 | `SplitFlapText` and key endpoint copy integrated | Ported React Bits `SplitFlapText` as native Vue 3 `SplitFlapText.vue` with 3D hinged tiles, glare, depth, and reduced-motion fallback; wired into the `HomeView` hero status board, `ModelMarketplaceView` catalog counter plaque, and `KeysView` obsidian key-vault counts. Added per-key endpoint copy (single-click or multi-endpoint menu) and origin fallback in `KeysView`, plus an endpoint selector and copy bar in `UseKeyModal` |
| 2026-12-08 | `ScrollVelocity`, `PageLogos`, and `PricingPlans` integrated | Ported React Bits `ScrollVelocity` (native rAF + scroll-velocity spring + pointer drag/fling + skew/scale) and Nuxt UI `PageLogos` & `PricingPlans` patterns into native Vue 3 components; wired `PageLogos` provider marquee and `ScrollVelocity` kinetic typography divider into `HomeView`, and `PricingPlans` responsive grid with featured card scaling into `PaymentView` and `SubscriptionPlanCard` |
| 2026-12-08 | Full User Console visual elevation | Upgraded `AppLayout` shared `.page-title` with terracotta `ShinyText` sweep across every console view; added obsidian `.editorial-hero-band` anchor strips and `SplitFlapText` counters to `SubscriptionsView`, `RedeemView`, `UserOrdersView`, `ProfileView`, and `AffiliateView`; added `ShinyText` to `UsageRankingView` and a `PageLogos` provider marquee beneath `PricingPlans` in `PaymentView` |
| 2026-12-08 | Console de-templating and performance pass | Replaced gradient/shadow card chrome and `backdrop-filter` blur with flat 1px-bordered surfaces and `contain: layout paint style`; removed hover-lift bounce, removed `ShinyText` from console page `<h1>` headings, removed repeated dark header boxes from `KeysView`, `SubscriptionsView`, `RedeemView`, `UserOrdersView`, `ProfileView`, and `AffiliateView`, removed plan-card scaling and the console `PageLogos` marquee from `PaymentView`, and lowered `Topography` to 15fps / 10k cells with offscreen pause in `ScrollVelocity` |
