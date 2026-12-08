<template>
  <BaseDialog
    :show="rotatedKey !== null"
    :title="t('keys.keyRotatedSuccess')"
    width="narrow"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-400">{{ t('keys.rotatedKeyHint') }}</p>
      <code
        class="block break-all rounded-surface bg-gray-50 p-4 text-sm text-gray-900 dark:bg-dark-800 dark:text-gray-100"
      >
        {{ rotatedKey?.key }}
      </code>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button
          type="button"
          class="btn btn-secondary"
          :disabled="rotatedKey === null"
          @click="downloadSecret"
        >
          {{ t('keys.downloadRotatedKey') }}
        </button>
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.close') }}
        </button>
        <button
          type="button"
          class="btn btn-primary"
          @click="rotatedKey && emit('copy', rotatedKey.key, rotatedKey.id)"
        >
          {{ t('common.copy') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { saveAs } from 'file-saver'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { ApiKey } from '@/api/keys.types'

/**
 * KeyRotatedSecretModal.vue shows a newly rotated API-key credential and offers copy or download.
 * Rotation invalidates the previous credential, so users need a clear way to save the replacement
 * before closing this dialog. The parent owns clipboard feedback while this component saves the
 * visible credential as a plain-text file under a filename that identifies the key record.
 */

const props = defineProps<{
  rotatedKey: ApiKey | null // Newly rotated API key record or null when hidden.
}>()

const emit = defineEmits<{
  close: [] // Dismisses the rotated-secret dialog.
  copy: [secret: string, id: number] // Copies the new secret through the parent's clipboard controller.
}>()

const { t } = useI18n()

// downloadSecret saves the currently displayed rotated credential as a text file.
function downloadSecret(): void {
  const key = props.rotatedKey
  if (!key) return
  saveAs(new Blob([key.key], { type: 'text/plain;charset=utf-8' }), `api-key-${key.id}.txt`)
}
</script>
