<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import {
  TrBadge,
  TrButton,
  TrCard,
  useHost,
} from "@tokenflux/tokenrouter-plugin-sdk";

// ChannelStatus.vue previews public observation reports and requests explicit
// administrator deliveries. One pending action disables the controls, while the
// component's cancellation signal stops its host requests during unmount. A
// successful photo receipt remains a separate outcome from a later preview
// refresh, so an image refresh failure cannot invite a repeat of an already
// confirmed send. The server persists delivery timing independently of this view.
//
// Configuration stays in the host's native plugin form, including its secret
// editor. The page receives only credential presence, channel, destination, and
// scheduling flags. Confirmation names the displayed channel and destination;
// the delivery endpoint checks both again before sending the photo.

/** Preview contains the safe report and delivery fields exposed to administrators. */
interface Preview {
  title: string; // Configured image title.
  enabled: boolean; // Scheduled broadcast switch.
  interval_minutes: number; // Scheduled attempt spacing in minutes.
  channel: "telegram" | "qq"; // Configured delivery platform.
  credential_configured: boolean; // Selected platform credential presence only.
  destination: string; // Configured destination for the selected platform.
  last_attempt: string; // Last attempted delivery RFC3339 timestamp.
  last_sent: string; // Last confirmed delivery RFC3339 timestamp.
  last_sent_channel: "telegram" | "qq" | ""; // Platform used by the last confirmed delivery.
  last_sent_destination: string; // Destination used by the last confirmed delivery.
  message_id: string; // Last confirmed provider message identifier.
  last_error: string; // Safe delivery outcome diagnostic.
  collected_at: string; // Successful catalog collection RFC3339 timestamp.
  group_count: number; // Groups displayed in the image.
  total_groups: number; // Public groups in the catalog.
  stale: boolean; // Historical preview freshness flag.
  warning: string; // Safe report freshness explanation.
  image: string; // Rendered PNG data URL.
}

/** SendReceipt identifies the platform-confirmed message and any history persistence warning. */
interface SendReceipt {
  message_id: string; // Confirmed provider message identifier.
  sent_at: string; // Provider confirmation RFC3339 timestamp.
  attempted_at: string; // Admitted send attempt RFC3339 timestamp.
  channel: "telegram" | "qq"; // Platform confirming this delivery.
  destination: string; // Destination confirming this delivery.
  warning: string; // Safe history persistence warning.
}

// Page-owned state keeps one action active and retains the last image during
// refresh errors. The abort controller belongs to this component's mount lifetime.
const host = useHost();
const preview = ref<Preview | null>(null);
const busy = ref<"preview" | "send" | "">("");
const error = ref("");
const lifetime = new AbortController();
const canSend = computed(
  () => preview.value?.credential_configured && !!preview.value?.destination,
);

/** refreshPreview collects and displays the current public report through the host.
 * A pending page action owns the shared button state, preventing preview and send
 * requests from overlapping within this view. The component-lifetime signal aborts
 * host work after unmount, when its result no longer has a page to update.
 *
 * A failed refresh retains the last successful image and reports a retryable error;
 * the server marks a saved image as historical when its catalog refresh fails.
 * Completion releases the page action state, while cancellation suppresses stale
 * error feedback after navigation.
 */
async function refreshPreview(): Promise<void> {
  if (busy.value) return;
  busy.value = "preview";
  error.value = "";
  try {
    preview.value = await host.request<Preview>("POST", "/admin/preview", {
      signal: lifetime.signal,
    });
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      error.value =
        failure instanceof Error ? failure.message : "状态图生成失败，请重试。";
    }
  } finally {
    busy.value = "";
  }
}

/** sendNow requests one manually confirmed delivery to the displayed platform and destination.
 * It holds the page action state while confirmation and delivery are pending.
 * A successful receipt updates the displayed outcome directly, so no follow-up
 * refresh can turn a confirmed delivery into a retry prompt. Unmount before
 * confirmation resolves prevents sending; cancellation during delivery asks the
 * administrator to inspect the selected destination because remote acceptance
 * may precede a lost response. The backend records attempts before its external call.
 */
async function sendNow(): Promise<void> {
  if (busy.value || !canSend.value || !preview.value) return;
  busy.value = "send";
  error.value = "";
  try {
    const confirmed = await host.confirm({
      title: "发送渠道状态图",
      message: `将通过 ${channelName.value} 向 ${preview.value.destination} 发送一张最新状态图。`,
    });
    if (!confirmed || lifetime.signal.aborted) return;
    const receipt = await host.request<SendReceipt>(
      "POST",
      "/admin/send",
      {
        body: {
          channel: preview.value.channel,
          destination: preview.value.destination,
        },
        signal: lifetime.signal,
      },
    );
    preview.value.last_sent = receipt.sent_at;
    preview.value.last_attempt = receipt.attempted_at;
    preview.value.last_sent_channel = receipt.channel;
    preview.value.last_sent_destination = receipt.destination;
    preview.value.message_id = receipt.message_id;
    preview.value.last_error = receipt.warning;
    if (receipt.warning) {
      host.toast.info(receipt.warning);
    } else {
      host.toast.success("状态图已发送");
    }
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      error.value =
        failure instanceof Error
          ? failure.message
          : "发送结果未知，请查看目标群或频道。";
    }
  } finally {
    busy.value = "";
  }
}

/** formatTime presents a recorded timestamp in the administrator's browser locale. */
function formatTime(value?: string): string {
  if (!value) return "暂无";
  return new Intl.DateTimeFormat(host.locale.value, {
    dateStyle: "medium",
    timeStyle: "medium",
  }).format(new Date(value));
}

/** channelName labels the platform currently bound to the preview destination. */
const channelName = computed(() =>
  preview.value?.channel === "qq" ? "QQ 机器人" : "Telegram",
);

onMounted(refreshPreview);
onBeforeUnmount(() => {
  // Abort page-owned requests during unmount; confirmed remote deliveries remain recorded by the backend rather than this component.
  lifetime.abort();
});
</script>

<template>
  <section class="channel-report" aria-labelledby="channel-report-heading">
    <header class="channel-report-header">
      <div>
        <p class="channel-report-kicker">PUBLIC CHANNELS</p>
        <h1 id="channel-report-heading">公开渠道状态播报</h1>
        <p class="channel-report-description">
          把公开分组的历史观测整理成一张图，预览后发送到已配置的平台。
        </p>
      </div>
      <TrBadge :tone="preview?.enabled ? 'brand' : 'neutral'">
        {{
          preview
            ? preview.enabled
              ? "定时播报已开启"
              : "定时播报已关闭"
            : error
              ? "状态加载失败"
              : "正在读取配置"
        }}
      </TrBadge>
    </header>

    <TrCard class="channel-report-settings">
      <dl class="channel-report-facts">
        <div>
          <dt>播报平台</dt>
          <dd>{{ preview ? channelName : "正在读取" }}</dd>
        </div>
        <div>
          <dt>目标群或频道</dt>
          <dd>{{ preview?.destination || "尚未配置" }}</dd>
        </div>
        <div>
          <dt>机器人凭据</dt>
          <dd>{{ preview?.credential_configured ? "已配置" : "尚未配置" }}</dd>
        </div>
        <div>
          <dt>播报间隔</dt>
          <dd>{{ preview?.interval_minutes ?? 60 }} 分钟</dd>
        </div>
        <div>
          <dt>最近成功发送</dt>
          <dd>
            {{ formatTime(preview?.last_sent) }}
            <span v-if="preview?.last_sent_channel">
              · {{ preview.last_sent_channel === "qq" ? "QQ 机器人" : "Telegram" }}
              · {{ preview.last_sent_destination }}
            </span>
            <span v-else-if="preview?.last_sent"> · 历史回执未记录平台</span>
            <span v-if="preview?.message_id"> · 消息 {{ preview.message_id }}</span>
          </dd>
        </div>
      </dl>
      <p class="channel-report-hint">
        在「插件管理 → 公开渠道状态播报 →
        配置」中设置机器人、目标和播报间隔。首次安装默认关闭定时发送。
      </p>
      <p v-if="preview?.last_error" class="channel-report-error" role="status">
        上次播报：{{ preview.last_error }}
      </p>
    </TrCard>

    <div v-if="error" class="channel-report-alert" role="alert">
      {{ error }}
    </div>

    <TrCard class="channel-report-preview">
      <div class="channel-report-toolbar">
        <div>
          <h2>图片预览</h2>
          <p v-if="preview?.collected_at">
            目录采集 {{ formatTime(preview.collected_at) }} ·
            {{ preview.group_count }}/{{ preview.total_groups }} 个公开分组
          </p>
          <p v-else>刷新后显示公开目录的观测数据。</p>
        </div>
        <div class="channel-report-actions">
          <TrButton
            variant="secondary"
            :disabled="!!busy"
            :loading="busy === 'preview'"
            @click="refreshPreview"
            >刷新预览</TrButton
          >
          <a
            v-if="preview?.image"
            class="channel-report-download"
            :href="preview.image"
            download="helstare-channels.png"
            >下载 PNG</a
          >
          <TrButton
            :disabled="!!busy || !canSend"
            :loading="busy === 'send'"
            @click="sendNow"
            >发送到 {{ channelName }}</TrButton
          >
        </div>
      </div>
      <p v-if="preview?.warning" class="channel-report-warning" role="status">
        {{ preview.warning }}
      </p>
      <img
        v-if="preview?.image"
        class="channel-report-image"
        :src="preview.image"
        alt="公开分组窗口成功率、最近实测时间与历史时间桶状态图"
      />
      <div v-else class="channel-report-empty" role="status">
        {{
          busy === "preview"
            ? "正在生成状态图…"
            : "暂时没有预览，可点击刷新预览重试。"
        }}
      </div>
      <p class="channel-report-hint">
        图片只包含公开分组。灰色表示缺测，历史成功率与实时路由状态分别判断。
      </p>
    </TrCard>
  </section>
</template>
