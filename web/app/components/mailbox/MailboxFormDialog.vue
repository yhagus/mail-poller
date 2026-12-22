<script setup lang="ts">
/** Adds or edits a Mailbox. The form starts anew each time the dialog opens. */
defineProps<{
  /** The Mailbox to edit, or `null` to add one. */
  mailbox: Mailbox | null
}>()

const isOpen = defineModel<boolean>('open', { required: true })

const form = useTemplateRef('form')
const isSaving = computed(() => form.value?.isSaving ?? false)
</script>

<template>
  <UModal
    v-model:open="isOpen"
    :title="mailbox ? `Edit ${mailbox.name}` : 'Add Mailbox'"
    description="The service reads its Messages over IMAP and never changes them."
    :dismissible="!isSaving"
    :close="!isSaving"
  >
    <template #body>
      <MailboxForm
        ref="form"
        :mailbox="mailbox"
        @saved="isOpen = false"
        @cancel="isOpen = false"
      />
    </template>
  </UModal>
</template>
