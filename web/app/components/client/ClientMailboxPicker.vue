<script setup lang="ts">
defineProps<{ error?: string }>()

/** Names of the chosen Mailboxes. */
const selected = defineModel<string[]>({ required: true })

const { data, status, error: loadError, refresh } = useApiFetch<{ mailboxes: { name: string }[] }>('/mailboxes')
const names = computed(() => data.value?.mailboxes.map(mailbox => mailbox.name) ?? [])
const isNothingRegistered = computed(() => status.value === 'success' && names.value.length === 0)
</script>

<template>
  <UAlert
    v-if="isNothingRegistered && selected.length === 0"
    color="neutral"
    variant="subtle"
    icon="i-lucide-mailbox"
    title="No Mailboxes are registered yet"
  >
    <template #description>
      Add one on the <ULink
        to="/mailboxes"
        class="font-medium text-primary underline"
      >Mailboxes page</ULink>, then choose it here. Without a Mailbox, the Client can't Poll anything yet.
    </template>
  </UAlert>
  <UFormField
    v-else
    label="Mailboxes"
    description="The Client can Poll only these."
    :help="selected.length === 0 ? 'Without a Mailbox, the Client can\'t Poll anything yet.' : undefined"
    :error="error"
  >
    <UInputMenu
      v-model="selected"
      multiple
      open-on-click
      :items="names"
      :loading="status === 'pending'"
      placeholder="Search by name"
      class="w-full"
    />
  </UFormField>
  <UAlert
    v-if="loadError"
    role="alert"
    color="error"
    variant="subtle"
    icon="i-lucide-circle-alert"
    title="The Mailboxes couldn't be loaded"
    :description="readApiError(loadError).message"
    :actions="[{ label: 'Try again', color: 'neutral', variant: 'outline', onClick: () => refresh() }]"
  />
</template>
