<script setup lang="ts">
/**
 * Asks before `action` runs, and closes once it has worked. When it fails, the dialog
 * stays open and shows why, so the administrator can try again or cancel.
 */
const props = defineProps<{
  title: string
  /** What the action changes, and for whom. */
  description: string
  /** Names the action, such as "Remove Mailbox". */
  confirmLabel: string
  /** Makes the request. It throws what `$api` throws. */
  action: () => Promise<void>
}>()

const isOpen = defineModel<boolean>('open', { required: true })

const { submit, isSubmitting, formError, clearError } = useFormSubmit([], () => props.action())
watch(isOpen, clearError)

async function handleConfirm() {
  const isDone = await submit()
  if (isDone) isOpen.value = false
}
</script>

<template>
  <UModal
    v-model:open="isOpen"
    :title="title"
    :description="description"
    :dismissible="!isSubmitting"
    :close="!isSubmitting"
    :ui="{ footer: 'justify-end' }"
  >
    <template
      v-if="formError.general"
      #body
    >
      <UAlert
        role="alert"
        color="error"
        variant="subtle"
        icon="i-lucide-circle-alert"
        :title="formError.general"
      />
    </template>
    <template #footer="{ close }">
      <UButton
        color="neutral"
        variant="outline"
        :disabled="isSubmitting"
        @click="close"
      >
        Cancel
      </UButton>
      <UButton
        color="error"
        :loading="isSubmitting"
        @click="handleConfirm"
      >
        {{ confirmLabel }}
      </UButton>
    </template>
  </UModal>
</template>
