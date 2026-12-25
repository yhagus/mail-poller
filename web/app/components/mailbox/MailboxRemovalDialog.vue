<script setup lang="ts">
defineProps<{
  mailboxName: string
  /** Makes the request. It throws what `$api` throws. */
  action: () => Promise<void>
}>()

const isOpen = defineModel<boolean>('open', { required: true })
</script>

<template>
  <ConfirmDialog
    v-model:open="isOpen"
    :title="`Remove ${mailboxName}?`"
    description="Clients lose access to it, and the service deletes its settings and password. The mail server keeps its Messages."
    confirm-label="Remove Mailbox"
    :action="action"
  />
</template>
