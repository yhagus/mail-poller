<script setup lang="ts">
/** Asks before `change`, then makes that change to `client`. */
const props = defineProps<{ client: ManagedClient }>()

/** The change that is being made. `null` when the dialog is closed. */
const change = defineModel<ClientChange | null>({ required: true })

const emit = defineEmits<{
  revoked: []
  /** The secret was replaced. This is the only time that the new one is known. */
  issued: [client: IssuedClient]
}>()

const { $api } = useNuxtApp()

async function replaceSecret(): Promise<void> {
  emit('issued', await $api<IssuedClient>(`${clientPath(props.client.clientId)}/secret`, { method: 'POST' }))
}

async function revoke(): Promise<void> {
  await $api(`${clientPath(props.client.clientId)}/revoke`, { method: 'POST' })
  emit('revoked')
}

function close(): void {
  change.value = null
}
</script>

<template>
  <ConfirmDialog
    :open="change === 'replaceSecret'"
    :title="`Replace the secret of ${client.name}?`"
    :description="`The current secret of ${nameClient(client)} stops working at once. Tests that use it fail until they get the new one.`"
    confirm-label="Replace secret"
    :action="replaceSecret"
    @update:open="close"
  />
  <ConfirmDialog
    :open="change === 'revoke'"
    :title="`Revoke ${client.name}?`"
    :description="`${nameClient(client)} loses access at once, and tests that use it fail. Revoking is final and can't be undone.`"
    confirm-label="Revoke Client"
    :action="revoke"
    @update:open="close"
  />
</template>
