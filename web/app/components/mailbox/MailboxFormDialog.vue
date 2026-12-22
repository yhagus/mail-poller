<script setup lang="ts">
/** Adds or edits a Mailbox. The form starts anew each time the dialog opens. */
defineProps<{
  /** The Mailbox to edit, or `null` to add one. */
  mailbox: Mailbox | null
}>()

const isOpen = defineModel<boolean>('open', { required: true })

const formId = useId()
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
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <MailboxForm
        :id="formId"
        ref="form"
        :mailbox="mailbox"
        @saved="isOpen = false"
      />
    </template>
    <template #footer="{ close }">
      <UButton
        color="neutral"
        variant="outline"
        :disabled="isSaving"
        @click="close"
      >
        Cancel
      </UButton>
      <UButton
        type="submit"
        :form="formId"
        :loading="isSaving"
      >
        {{ mailbox ? 'Save changes' : 'Add Mailbox' }}
      </UButton>
    </template>
  </UModal>
</template>
