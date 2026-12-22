<script setup lang="ts">
/** Asks for whatever `change` needs, then makes that change to `client`. */
const props = defineProps<{ client: ManagedClient }>()

/** The change that is being made. `null` when the dialog is closed. */
const change = defineModel<ClientChange | null>({ required: true })

const emit = defineEmits<{
  changed: []
  /** The secret was replaced. This is the only time that the new one is known. */
  issued: [client: IssuedClient]
}>()

const { $api } = useNuxtApp()

const clientPath = computed(() => `/clients/${props.client.clientId}`)

async function saveFields(fields: ClientFields): Promise<void> {
  await $api(clientPath.value, { method: 'PATCH', body: fields })
  emit('changed')
}

async function replaceSecret(): Promise<void> {
  emit('issued', await $api<IssuedClient>(`${clientPath.value}/secret`, { method: 'POST' }))
}

async function revoke(): Promise<void> {
  await $api(`${clientPath.value}/revoke`, { method: 'POST' })
  emit('changed')
}

function close(): void {
  change.value = null
}
</script>

<template>
  <ClientFormDialog
    :open="change === 'edit'"
    :title="`Edit ${client.name}`"
    submit-label="Save changes"
    :initial-fields="{ name: client.name, mailboxes: client.mailboxes }"
    :save="saveFields"
    @update:open="close"
  />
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
