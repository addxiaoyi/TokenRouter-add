<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useBalanceDisplay } from '@/composables/useBalanceDisplay'
import { useClipboard } from '@/composables/useClipboard'
import ContentSkeleton from '@/components/common/ContentSkeleton.vue'
import Icon from '@/components/icons/Icon.vue'
import { useHost } from '@/pluginHost/context'
import { useMessages } from '@/pluginHost/runtime'
import type { Messages } from '@tokenflux/tokenrouter-plugin-sdk'

// BotBindingsPage.vue renders QQ and Telegram binding controls through the mounted
// plugin's scoped host API. Both channels share binding, check-in, and command
// sections while retaining their respective masked identity fields and endpoints.
// The command directory groups the installed bot's existing syntax by daily use,
// model lookup, group lookup, and account management, with a copy action for each.
// Binding codes are sent to the bot; the page refreshes status after the user
// completes that conversation, and check-in remains a bot command. One focusable
// action control remains mounted as its label changes between unlink and code
// generation, so dialog cancellation can restore its original target. A successful
// unlink moves focus to the persistent status announcement if focus remains with its
// confirmation and the current channel panel still displays that announcement.
//
// PluginAccountView preserves hidden tabs and replaces panels when the account
// changes. Each component owns a cancellation signal so responses from a retired
// mount cannot publish account status or action feedback. Requests and confirmed
// unlink operations use the same scoped host supplied by PluginMount.

// QQBindingState describes the QQ plugin's account and check-in response.
interface QQBindingState {
  bot_configured: boolean // Whether the administrator configured the QQ bot.
  bound: boolean // Whether this account has a QQ identity.
  qq_masked: string // Masked QQ account identifier.
  checkin_reward: number | string // Today's reward in the configured balance unit.
  checked_in: boolean // Whether the account checked in today through QQ.
}

// TelegramBindingState describes the Telegram plugin's account and check-in response.
interface TelegramBindingState {
  bot_configured: boolean // Whether the administrator configured the Telegram bot.
  bound: boolean // Whether this account has a Telegram identity.
  tg_masked: string // Masked Telegram account identifier.
  checkin_reward: number | string // Today's reward in the configured balance unit.
  checked_in: boolean // Whether the account checked in today through Telegram.
}

// BindingState retains each bot's masked identity alongside shared status fields.
type BindingState = QQBindingState | TelegramBindingState

// BotCommand pairs literal bot syntax with its localized usage description.
interface BotCommand {
  command: string // Command syntax shown before substituting the binding code.
  descriptionKey: string // Localized description key for the command.
  group: 'daily' | 'models' | 'groups' | 'account' // Page section that presents the command.
  // requiresBindingCode uses a generated code and appears only for a configured, unbound account.
  requiresBindingCode: boolean
}

// messages describes binding actions and bot commands in the mounted host's current language.
const messages: Messages = {
  en: {
    channelQQ: 'QQ',
    channelTelegram: 'Telegram',
    descriptionQQ:
      'Connect your QQ account to use the station bot for check-ins, balance, model prices, and group rates.',
    descriptionTelegram:
      'Connect your Telegram account to use the station bot for check-ins, balance, model prices, and group rates.',
    binding: 'Account binding',
    connected: 'Connected',
    notConnected: 'Not connected',
    botOffline: 'Bot setup is incomplete. An administrator needs to configure the bot first.',
    boundAccount: 'Bound account',
    generateCode: 'Generate binding code',
    sendingCode: 'Generating code',
    codeInstruction: 'Send this command to the bot within 10 minutes.',
    codeExpiry: 'This code works once and expires after 10 minutes.',
    refresh: 'Refresh status',
    refreshHint: 'After sending the command, refresh to see your binding status.',
    regenerateCode: 'Generate a new code',
    stepsTitle: 'How to connect',
    stepGenerate: 'Generate a single-use binding code below.',
    stepSend: 'Send the complete binding command to the bot.',
    stepRefresh: 'Refresh this page’s status to confirm the connection.',
    copyCommand: 'Copy command',
    commandCopied: 'Binding command copied.',
    copyFailed: 'Could not copy the command. Select and copy it manually.',
    unbind: 'Unbind account',
    unbindTitle: 'Unbind account?',
    unbindConfirm: 'This removes the link between this station account and your {channel} account.',
    unbound: 'Account unbound.',
    checkIn: 'Daily check-in',
    reward: 'Daily reward',
    checkedIn: 'Checked in today',
    needsCheckIn: 'Check-in needed',
    bindFirst: 'Connect an account first',
    bindFirstHint: 'Connect your account, then send this command to the bot to check in.',
    statusUnavailable: 'Check-in details will appear when the binding status is available.',
    checkInHint: 'Send this command to the bot to check in.',
    commands: 'Unlock more ways',
    commandsHint:
      'Use these commands in a group by mentioning the bot, or send them in a private chat.',
    dailyCommands: 'Daily benefits',
    modelCommands: 'Explore models',
    groupCommands: 'Browse groups',
    accountCommands: 'Account management',
    copyShort: 'Copy',
    copyCommandFor: 'Copy {command}',
    copyCommandAction: 'Copy command',
    generateCodeFirst: 'Generate a binding code above first.',
    bindingCodePlaceholder: 'binding code',
    botCommandCopied: 'Command copied.',
    botCommandCopyFailed: 'Could not copy the command. Select and copy it manually.',
    bindDescription: 'Connect your bot account to this station account.',
    checkInDescription: 'Claim your daily balance reward.',
    balanceDescription: 'Check your balance and partner plans.',
    priceDescription: 'Look up a model reference price.',
    groupsDescription: 'View available groups and their rates.',
    modelsDescription: 'See the models available to your account.',
    unbindDescription: 'Remove the current bot account link.',
    loadFailed: 'Could not load the binding status.',
    actionFailed: 'The action failed. Please try again.',
    retry: 'Retry',
  },
  zh: {
    channelQQ: 'QQ',
    channelTelegram: 'Telegram',
    descriptionQQ: '绑定 QQ 后，可通过机器人签到、查余额、查询模型价格和分组倍率。',
    descriptionTelegram: '绑定 Telegram 后，可通过机器人签到、查余额、查询模型价格和分组倍率。',
    binding: '账号绑定',
    connected: '已绑定',
    notConnected: '尚未绑定',
    botOffline: '机器人尚未完成配置，请联系管理员设置。',
    boundAccount: '已绑定账号',
    generateCode: '生成绑定码',
    sendingCode: '正在生成绑定码',
    codeInstruction: '请在 10 分钟内向机器人发送以下命令。',
    codeExpiry: '绑定码只能使用一次，10 分钟后失效。',
    refresh: '刷新状态',
    refreshHint: '向机器人发送命令后，刷新状态确认绑定结果。',
    regenerateCode: '重新生成绑定码',
    stepsTitle: '绑定步骤',
    stepGenerate: '点击下方按钮，生成一次性绑定码。',
    stepSend: '向机器人发送完整的绑定命令。',
    stepRefresh: '回到此处刷新状态，确认绑定成功。',
    copyCommand: '复制绑定命令',
    commandCopied: '绑定命令已复制。',
    copyFailed: '复制失败，请选中命令手动复制。',
    unbind: '解除绑定',
    unbindTitle: '确认解除绑定？',
    unbindConfirm: '解除后将断开本站账号与 {channel} 账号的关联。',
    unbound: '账号已解绑。',
    checkIn: '每日签到',
    reward: '签到奖励',
    checkedIn: '今日已签到',
    needsCheckIn: '今日待签到',
    bindFirst: '绑定后可签到',
    bindFirstHint: '先完成账号绑定，再向机器人发送此命令签到。',
    statusUnavailable: '读取绑定状态后，这里会显示签到奖励与今日进度。',
    checkInHint: '向机器人发送此命令即可完成签到。',
    commands: '解锁更多玩法',
    commandsHint: '在群聊中 @机器人，或在私聊中发送以下命令。',
    dailyCommands: '每日权益',
    modelCommands: '探索模型',
    groupCommands: '查看分组',
    accountCommands: '账号管理',
    copyShort: '复制',
    copyCommandFor: '复制命令 {command}',
    copyCommandAction: '复制命令',
    generateCodeFirst: '请先在上方生成绑定码。',
    bindingCodePlaceholder: '绑定码',
    botCommandCopied: '命令已复制。',
    botCommandCopyFailed: '复制失败，请选中命令手动复制。',
    bindDescription: '将机器人账号绑定到本站账号。',
    checkInDescription: '领取每日余额奖励。',
    balanceDescription: '查询余额与合作套餐。',
    priceDescription: '查询模型参考价格。',
    groupsDescription: '查看可用分组和倍率。',
    modelsDescription: '查看账号可用模型。',
    unbindDescription: '解除当前机器人账号绑定。',
    loadFailed: '无法读取绑定状态。',
    actionFailed: '操作失败，请重试。',
    retry: '重试',
  },
}

// commands retains the installed bot's supported message syntax for both channels.
const commands: readonly BotCommand[] = [
  {
    command: '签到',
    descriptionKey: 'checkInDescription',
    group: 'daily',
    requiresBindingCode: false,
  },
  {
    command: '余额',
    descriptionKey: 'balanceDescription',
    group: 'daily',
    requiresBindingCode: false,
  },
  {
    command: '价格 模型名',
    descriptionKey: 'priceDescription',
    group: 'models',
    requiresBindingCode: false,
  },
  {
    command: '模型',
    descriptionKey: 'modelsDescription',
    group: 'models',
    requiresBindingCode: false,
  },
  {
    command: '分组',
    descriptionKey: 'groupsDescription',
    group: 'groups',
    requiresBindingCode: false,
  },
  {
    command: '绑定',
    descriptionKey: 'bindDescription',
    group: 'account',
    requiresBindingCode: true,
  },
  {
    command: '解绑',
    descriptionKey: 'unbindDescription',
    group: 'account',
    requiresBindingCode: false,
  },
]

// REWARD_FRACTION_DIGITS preserves the installed bot's two-decimal precision when
// formatting the configured balance unit beside the daily check-in reward.
const REWARD_FRACTION_DIGITS = 2

// The mounted host selects the bot channel and supplies account-scoped requests
// and localized feedback for this component's visible actions.
const host = useHost()
const t = useMessages(messages)
const { formatBalanceAmount } = useBalanceDisplay()
const { copied, copyToClipboard } = useClipboard()
// copyDirectoryCommand keeps directory copies separate from the binding code's confirmation state.
const { copyToClipboard: copyDirectoryCommand } = useClipboard()

// Request state belongs to this account mount; the signal also rejects publication
// after its panel is replaced by navigation or an account change. The active action
// distinguishes code generation from unlinking when their controls show feedback.
const status = ref<BindingState | null>(null)
// bindingStatus stays mounted across connection changes and receives focus after unlink.
const bindingStatus = ref<HTMLElement | null>(null)
const bindingCode = ref('')
const loading = ref(true)
const activeAction = ref<'bindcode' | 'unbind' | null>(null)
const acting = computed(() => activeAction.value !== null)
const errorMessage = ref('')
const request = new AbortController()

// Channel labels, masked identity, and reward formatting derive from the current
// plugin response and the mounted host's reactive locale.
const isTelegram = computed(() => host.pluginId === 'helstare.tgbot')
const channel = computed(() => t(isTelegram.value ? 'channelTelegram' : 'channelQQ'))
const channelDescription = computed(() =>
  t(isTelegram.value ? 'descriptionTelegram' : 'descriptionQQ'),
)
const maskedIdentifier = computed(() => {
  const current = status.value
  if (!current) return ''
  return 'qq_masked' in current ? current.qq_masked : current.tg_masked
})
const bindingCommand = computed(() => `绑定 ${bindingCode.value}`)
const rewardAmount = computed(() =>
  formatBalanceAmount(Number(status.value?.checkin_reward ?? 0), {
    fractionDigits: REWARD_FRACTION_DIGITS,
  }),
)
// commandGroups presents the existing syntax by purpose. The binding command
// appears when code generation is available, with the same text used for copying.
const commandGroups = computed(() => {
  const visibleCommands = commands
    .filter(
      (item) => !item.requiresBindingCode || (status.value?.bot_configured && !status.value.bound),
    )
    .map((item) => ({
      ...item,
      command: item.requiresBindingCode
        ? bindingCode.value
          ? bindingCommand.value
          : `${item.command} <${t('bindingCodePlaceholder')}>`
        : item.command,
    }))
  return [
    {
      key: 'daily',
      titleKey: 'dailyCommands',
      items: visibleCommands.filter((item) => item.group === 'daily'),
    },
    {
      key: 'models',
      titleKey: 'modelCommands',
      items: visibleCommands.filter((item) => item.group === 'models'),
    },
    {
      key: 'groups',
      titleKey: 'groupCommands',
      items: visibleCommands.filter((item) => item.group === 'groups'),
    },
    {
      key: 'account',
      titleKey: 'accountCommands',
      items: visibleCommands.filter((item) => item.group === 'account'),
    },
  ]
})
// commandFeedback displays clipboard exceptions beside the directory while ordinary results use shared toasts.
const commandFeedback = ref('')

/** loadStatus retrieves this channel's current binding and check-in summary.
 * The request stays within the accepted plugin API prefix and carries this page's
 * AbortSignal. Failures retain an existing status for retry; unmount cancellation
 * prevents a late response from publishing state into a replaced account panel.
 */
async function loadStatus(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const current = await host.request<BindingState>('GET', '/status', {
      signal: request.signal,
    })
    // The host may finish a request as this account mount is leaving. Publish its
    // response only while this component still owns the request signal.
    if (request.signal.aborted) return
    status.value = current
    if (current.bound) bindingCode.value = ''
  } catch {
    if (!request.signal.aborted) errorMessage.value = t('loadFailed')
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

/** createBindingCode requests a single-use code only for an available, unbound bot.
 * The host scopes the request to the installed plugin and current account; failures
 * stay visible beside the binding action without discarding the current status.
 */
async function createBindingCode(): Promise<void> {
  if (acting.value || loading.value || status.value?.bound || !status.value?.bot_configured) return
  activeAction.value = 'bindcode'
  errorMessage.value = ''
  try {
    const result = await host.request<{ code: string }>('POST', '/bindcode', {
      signal: request.signal,
    })
    if (!request.signal.aborted) bindingCode.value = result.code
  } catch {
    if (!request.signal.aborted) errorMessage.value = t('actionFailed')
  } finally {
    if (!request.signal.aborted) activeAction.value = null
  }
}

// handleBindingAction selects the unlink or code-generation action displayed here.
function handleBindingAction(): void {
  if (status.value?.bound) {
    void unbindAccount()
    return
  }
  void createBindingCode()
}

/** unbindAccount confirms and removes the current bot account link before refreshing it.
 * The successful POST updates the visible state before the follow-up read, so a failed
 * read preserves the confirmed unlink. Cancellation leaves the connection unchanged and
 * lets the dialog restore focus to the still-mounted binding action. After a successful
 * unlink, focus moves to the visible status announcement only while it remains in the
 * closing confirmation or the document body.
 */
async function unbindAccount(): Promise<void> {
  const current = status.value
  if (acting.value || loading.value || !current?.bound) return
  let unlinkSucceeded = false
  let confirmationDialog: HTMLElement | null = null
  activeAction.value = 'unbind'
  errorMessage.value = ''
  try {
    const confirmed = await host.confirm({
      title: t('unbindTitle'),
      message: t('unbindConfirm', { channel: channel.value }),
      danger: true,
    })
    if (!confirmed || request.signal.aborted) return
    confirmationDialog =
      document.activeElement instanceof HTMLElement
        ? document.activeElement.closest<HTMLElement>('[role="dialog"]')
        : null
    await host.request('POST', '/unbind', { signal: request.signal })
    if (request.signal.aborted) return
    unlinkSucceeded = true
    // The unlink response confirms this state independently of the next read, which
    // can fail while the server has already removed the account connection.
    status.value = { ...current, bound: false }
    bindingCode.value = ''
    host.toast.success(t('unbound'))
    await loadStatus()
  } catch {
    if (!request.signal.aborted) errorMessage.value = t('actionFailed')
  } finally {
    if (!request.signal.aborted) activeAction.value = null
    if (unlinkSucceeded && !request.signal.aborted) {
      // Let the confirmed state render before moving focus away from the dialog.
      await nextTick()
      const activeElement = document.activeElement
      const focusBelongsToUnbind =
        activeElement === document.body ||
        (activeElement instanceof HTMLElement && confirmationDialog?.contains(activeElement))
      const statusIsVisible = Boolean(
        bindingStatus.value?.getClientRects().length && !bindingStatus.value.closest('[inert]'),
      )
      if (focusBelongsToUnbind && statusIsVisible) {
        bindingStatus.value?.focus({ preventScroll: true })
      }
    }
  }
}

/** copyBindingCommand copies the full bot command with localized success feedback.
 * It uses the currently displayed code, so the copied text follows regeneration.
 * Browser command exceptions produce a local error while keeping the panel usable.
 */
async function copyBindingCommand(): Promise<void> {
  try {
    await copyToClipboard(bindingCommand.value, t('commandCopied'))
  } catch {
    // The legacy clipboard command can throw after the browser API rejects access.
    // Keep that failure beside the command instead of reaching the plugin boundary.
    if (!request.signal.aborted) errorMessage.value = t('copyFailed')
  }
}

// copyBotCommand copies the displayed command and reports clipboard exceptions beside the directory.
// Ordinary results use the shared toast, while the current binding code is required
// before its command can be copied from this directory.
async function copyBotCommand(item: BotCommand): Promise<void> {
  commandFeedback.value = ''
  try {
    await copyDirectoryCommand(item.command, t('botCommandCopied'))
  } catch {
    // The fallback copy command can throw; keep its error with the visible directory
    // and leave a retired account mount's feedback untouched after cancellation.
    if (!request.signal.aborted) commandFeedback.value = t('botCommandCopyFailed')
  }
}

onMounted(() => void loadStatus())
// Abort when this account panel is replaced; switching tabs only hides the mount
// and intentionally retains its current binding code and status.
onBeforeUnmount(() => request.abort())
</script>

<template>
  <section class="bot-bindings-page" :aria-busy="loading">
    <div class="bot-bindings-toolbar">
      <p class="bot-bindings-intro">{{ channelDescription }}</p>
      <button
        class="btn btn-secondary"
        type="button"
        :disabled="loading || acting"
        :aria-busy="loading"
        @click="loadStatus"
      >
        <Icon name="refresh" size="sm" />
        {{ t('refresh') }}
      </button>
    </div>

    <div class="bot-bindings-grid">
      <section class="card bot-bindings-card">
        <header class="bot-bindings-card-heading">
          <span class="bot-bindings-icon" aria-hidden="true">
            <Icon name="link" size="md" />
          </span>
          <div class="bot-bindings-card-title">
            <h2>{{ t('binding') }}</h2>
            <p>{{ channel }}</p>
          </div>
          <span
            v-if="status"
            ref="bindingStatus"
            tabindex="-1"
            class="bot-bindings-status"
            role="status"
            :class="
              status.bound ? 'bot-bindings-status--connected' : 'bot-bindings-status--pending'
            "
          >
            <Icon :name="status.bound ? 'checkCircle' : 'infoCircle'" size="xs" />
            {{ status.bound ? t('connected') : t('notConnected') }}
          </span>
        </header>

        <ContentSkeleton v-if="loading && !status" variant="detail" :rows="3" />
        <template v-else-if="status">
          <p v-if="!status.bot_configured" class="bot-bindings-notice" role="status">
            <Icon name="infoCircle" size="sm" />
            {{ t('botOffline') }}
          </p>
          <template v-if="status.bound">
            <div class="bot-bindings-identity">
              <span>{{ t('boundAccount') }}</span>
              <strong>{{ maskedIdentifier }}</strong>
            </div>
          </template>
          <template v-else>
            <div class="bot-bindings-steps">
              <h3>{{ t('stepsTitle') }}</h3>
              <ol>
                <li>{{ t('stepGenerate') }}</li>
                <li>{{ t('stepSend') }}</li>
                <li>{{ t('stepRefresh') }}</li>
              </ol>
            </div>
            <div v-if="bindingCode" class="bot-bindings-code-panel">
              <div class="bot-bindings-code-value">
                <span>{{ bindingCode }}</span>
                <button
                  class="btn btn-secondary bot-bindings-copy"
                  type="button"
                  :aria-label="copied ? t('commandCopied') : t('copyCommand')"
                  :title="copied ? t('commandCopied') : t('copyCommand')"
                  @click="copyBindingCommand"
                >
                  <Icon :name="copied ? 'check' : 'copy'" size="sm" />
                </button>
              </div>
              <p>{{ t('codeInstruction') }}</p>
              <code>{{ bindingCommand }}</code>
              <span class="bot-bindings-code-expiry">{{ t('codeExpiry') }}</span>
              <span class="bot-bindings-code-expiry">{{ t('refreshHint') }}</span>
            </div>
          </template>
          <button
            :class="[
              'btn',
              status.bound
                ? 'btn-secondary bot-bindings-unbind'
                : 'btn-primary bot-bindings-generate',
            ]"
            type="button"
            :disabled="loading || !status.bot_configured"
            :aria-disabled="acting ? 'true' : undefined"
            :aria-busy="activeAction !== null"
            @click="handleBindingAction"
          >
            <Icon name="link" size="sm" />
            {{
              status.bound
                ? t('unbind')
                : activeAction === 'bindcode'
                  ? t('sendingCode')
                  : t(bindingCode ? 'regenerateCode' : 'generateCode')
            }}
          </button>
        </template>
        <div v-else-if="!loading" class="bot-bindings-failure" role="alert">
          <p>{{ errorMessage }}</p>
          <button class="btn btn-secondary" type="button" @click="loadStatus">
            <Icon name="refresh" size="sm" />
            {{ t('retry') }}
          </button>
        </div>
        <p v-if="status && errorMessage" class="bot-bindings-error" role="alert">
          {{ errorMessage }}
        </p>
      </section>

      <section class="card bot-bindings-card bot-bindings-checkin">
        <header class="bot-bindings-card-heading">
          <span class="bot-bindings-icon" aria-hidden="true">
            <Icon name="calendar" size="md" />
          </span>
          <div class="bot-bindings-card-title">
            <h2>{{ t('checkIn') }}</h2>
            <p>{{ channel }}</p>
          </div>
          <span
            v-if="status"
            class="bot-bindings-status"
            :class="
              status.checked_in ? 'bot-bindings-status--connected' : 'bot-bindings-status--pending'
            "
          >
            <Icon :name="status.checked_in ? 'checkCircle' : 'infoCircle'" size="xs" />
            {{
              status.checked_in ? t('checkedIn') : t(status.bound ? 'needsCheckIn' : 'bindFirst')
            }}
          </span>
        </header>

        <ContentSkeleton v-if="loading && !status" variant="detail" :rows="3" />
        <template v-else-if="status">
          <div class="bot-bindings-reward">
            <span>{{ t('reward') }}</span>
            <strong>{{ rewardAmount }}</strong>
          </div>
          <p class="bot-bindings-guidance">{{
            t(status.bound ? 'checkInHint' : 'bindFirstHint')
          }}</p>
          <code class="bot-bindings-checkin-command">签到</code>
        </template>
        <p v-else class="bot-bindings-guidance">{{ t('statusUnavailable') }}</p>
      </section>
    </div>

    <section class="card bot-bindings-card bot-bindings-commands">
      <header class="bot-bindings-section-heading">
        <div>
          <h2>{{ t('commands') }}</h2>
          <p>{{ t('commandsHint') }}</p>
        </div>
        <span class="bot-bindings-icon" aria-hidden="true">
          <Icon name="send" size="md" />
        </span>
      </header>
      <p
        v-if="commandFeedback"
        class="bot-bindings-command-feedback"
        role="status"
        aria-live="polite"
      >
        {{ commandFeedback }}
      </p>
      <div class="bot-bindings-command-groups">
        <section v-for="group in commandGroups" :key="group.key" class="bot-bindings-command-group">
          <h3>{{ t(group.titleKey) }}</h3>
          <ul class="bot-bindings-command-list">
            <li v-for="item in group.items" :key="item.descriptionKey">
              <div class="bot-bindings-command-info">
                <code>{{ item.command }}</code>
                <span>{{ t(item.descriptionKey) }}</span>
                <small v-if="item.requiresBindingCode && !bindingCode">
                  {{ t('generateCodeFirst') }}
                </small>
              </div>
              <button
                class="btn btn-secondary bot-bindings-command-copy"
                type="button"
                :disabled="item.requiresBindingCode && !bindingCode"
                :aria-label="t('copyCommandFor', { command: item.command })"
                :title="
                  item.requiresBindingCode && !bindingCode
                    ? t('generateCodeFirst')
                    : t('copyCommandAction')
                "
                @click="copyBotCommand(item)"
              >
                <Icon name="copy" size="sm" />
                <span>{{ t('copyShort') }}</span>
              </button>
            </li>
          </ul>
        </section>
      </div>
    </section>
  </section>
</template>

<style scoped>
.bot-bindings-page {
  display: grid;
  gap: 1rem;
  min-width: 0;
  font-family: var(--font-app);
}

.bot-bindings-toolbar {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1rem;
}

.bot-bindings-toolbar > button {
  flex: 0 0 auto;
}

.bot-bindings-intro {
  max-width: 70rem;
  margin: 0;
  color: var(--tr-color-text-muted);
  line-height: 1.6;
}

.bot-bindings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}

.bot-bindings-card {
  display: grid;
  align-content: start;
  gap: 1rem;
  min-width: 0;
  padding: 1rem;
}

.bot-bindings-card-heading,
.bot-bindings-section-heading {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  min-width: 0;
}

.bot-bindings-icon {
  display: grid;
  width: 2.75rem;
  height: 2.75rem;
  flex: 0 0 auto;
  place-items: center;
  border: 1px solid var(--tr-color-border);
  border-radius: var(--radius-control);
  background: var(--tr-color-surface-muted);
  color: var(--tr-color-brand);
}

.bot-bindings-card-title {
  display: grid;
  gap: 0.25rem;
  min-width: 0;
  flex: 1;
}

.bot-bindings-card-title h2,
.bot-bindings-section-heading h2,
.bot-bindings-steps h3 {
  margin: 0;
  color: var(--tr-color-text);
  font-size: 1rem;
  line-height: 1.5;
}

.bot-bindings-card-title p,
.bot-bindings-section-heading p {
  margin: 0;
  color: var(--tr-color-text-muted);
  font-size: 0.875rem;
  line-height: 1.5;
}

.bot-bindings-status {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  flex: 0 0 auto;
  padding: 0.25rem 0.5rem;
  border-radius: var(--radius-compact);
  font-size: 0.8125rem;
  line-height: 1.25;
}

.bot-bindings-steps {
  display: grid;
  gap: 0.75rem;
}

.bot-bindings-steps h3 {
  font-size: 0.875rem;
}

.bot-bindings-steps ol {
  display: grid;
  gap: 0.5rem;
  margin: 0;
  padding-left: 1.25rem;
  color: var(--tr-color-text-muted);
  list-style: decimal;
  line-height: 1.6;
}

.bot-bindings-status--connected {
  background: color-mix(in srgb, var(--tr-color-success) 12%, transparent);
  color: var(--tr-color-success);
}

.bot-bindings-status--pending {
  background: color-mix(in srgb, var(--tr-color-warning) 14%, transparent);
  color: var(--tr-color-warning);
}

.bot-bindings-notice,
.bot-bindings-error {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  margin: 0;
  color: var(--tr-color-warning);
  line-height: 1.55;
}

.bot-bindings-error {
  color: var(--tr-color-danger);
}

.bot-bindings-identity,
.bot-bindings-reward {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  min-height: 3.75rem;
  padding: 0.75rem 1rem;
  border: 1px solid var(--tr-color-border);
  border-radius: var(--radius-control);
  background: var(--tr-color-surface-muted);
}

.bot-bindings-identity span,
.bot-bindings-reward span {
  color: var(--tr-color-text-muted);
  font-size: 0.875rem;
}

.bot-bindings-identity strong {
  color: var(--tr-color-text);
  overflow-wrap: anywhere;
}

.bot-bindings-reward strong {
  color: var(--tr-color-text);
  font-size: 1.375rem;
  font-variant-numeric: tabular-nums;
}

.bot-bindings-guidance {
  margin: 0;
  color: var(--tr-color-text-muted);
  line-height: 1.55;
}

.bot-bindings-unbind,
.bot-bindings-generate {
  justify-self: start;
}

.bot-bindings-code-panel {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
  min-width: 0;
  padding: 1rem;
  border: 1px solid var(--tr-color-border);
  border-radius: var(--radius-surface);
  background: var(--tr-color-surface-muted);
}

.bot-bindings-code-value {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  width: 100%;
}

.bot-bindings-code-value > span {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--tr-color-text);
  font-size: 1.75rem;
  font-variant-numeric: tabular-nums;
  font-weight: 650;
  letter-spacing: 0.04em;
}

.bot-bindings-code-panel p {
  margin: 0;
  color: var(--tr-color-text-muted);
  line-height: 1.5;
}

.bot-bindings-code-panel code,
.bot-bindings-command-list code,
.bot-bindings-checkin-command {
  padding: 0.5rem 0.75rem;
  border-radius: var(--radius-compact);
  background: var(--tr-color-surface);
  color: var(--tr-color-text);
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 0.875rem;
  line-height: 1.5;
}

.bot-bindings-code-expiry {
  color: var(--tr-color-text-muted);
  font-size: 0.8125rem;
  line-height: 1.5;
}

.bot-bindings-copy {
  flex: 0 0 auto;
  min-width: 2.75rem;
  min-height: 2.75rem;
  padding: 0.75rem;
}

.bot-bindings-checkin-command {
  display: inline-flex;
  width: max-content;
  align-items: center;
  justify-content: center;
}

.bot-bindings-failure {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
}

.bot-bindings-failure p {
  margin: 0;
  color: var(--tr-color-danger);
}

.bot-bindings-section-heading {
  justify-content: space-between;
}

.bot-bindings-section-heading > div {
  display: grid;
  gap: 0.5rem;
  min-width: 0;
}

.bot-bindings-command-groups {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
  min-width: 0;
}

.bot-bindings-command-group {
  display: grid;
  align-content: start;
  gap: 0.5rem;
  min-width: 0;
  padding: 1rem;
  border: 1px solid var(--tr-color-border);
  border-radius: var(--radius-control);
  background: var(--tr-color-surface);
}

.bot-bindings-command-group h3 {
  margin: 0;
  color: var(--tr-color-text);
  font-size: 0.875rem;
  line-height: 1.5;
}

.bot-bindings-command-feedback {
  margin: 0;
  color: var(--tr-color-danger);
  line-height: 1.5;
}

.bot-bindings-command-list {
  display: grid;
  gap: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}

.bot-bindings-command-list li {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  min-width: 0;
  padding: 0.75rem 0;
  border-top: 1px solid var(--tr-color-border);
  line-height: 1.5;
}

.bot-bindings-command-info {
  display: grid;
  justify-items: start;
  gap: 0.5rem;
  min-width: 0;
}

.bot-bindings-command-list code {
  flex: 0 1 auto;
  background: var(--tr-color-surface-muted);
  white-space: normal;
  overflow-wrap: anywhere;
}

.bot-bindings-command-info > span {
  min-width: 0;
  color: var(--tr-color-text-muted);
}

.bot-bindings-command-info > small {
  color: var(--tr-color-text-muted);
  font-size: 0.8125rem;
}

.bot-bindings-command-copy {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  flex: 0 0 auto;
  min-height: 2.75rem;
  padding: 0.5rem 0.75rem;
}

@media (max-width: 1023px) {
  .bot-bindings-grid,
  .bot-bindings-command-groups {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 639px) {
  .bot-bindings-toolbar {
    align-items: flex-start;
    flex-direction: column;
  }

  .bot-bindings-card {
    gap: 1rem;
    padding: 1rem;
  }

  .bot-bindings-card-heading {
    flex-wrap: wrap;
  }

  .bot-bindings-status {
    margin-left: auto;
  }

  .bot-bindings-identity,
  .bot-bindings-reward {
    align-items: flex-start;
    flex-direction: column;
    gap: 0.5rem;
  }
}
</style>
