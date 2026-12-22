<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

defineProps<{
  clients: ManagedClient[]
  isLoading: boolean
}>()

const emit = defineEmits<{
  choose: [change: ClientChange, client: ManagedClient]
}>()

// A narrow screen has no room for these columns. The Client's cell has their values there.
const onlyOnWideScreens = { class: { th: 'max-lg:hidden', td: 'max-lg:hidden' } }

const columns: TableColumn<ManagedClient>[] = [
  { accessorKey: 'name', header: 'Client' },
  { accessorKey: 'mailboxes', header: 'Mailboxes', meta: onlyOnWideScreens },
  { accessorKey: 'lastUsedAt', header: 'Last used', meta: onlyOnWideScreens },
  { id: 'actions', header: 'Actions' },
]

function actionsFor(client: ManagedClient): RowAction[] {
  return [
    { label: 'Edit', icon: 'i-lucide-pencil', run: () => emit('choose', 'edit', client) },
    { label: 'Replace secret', icon: 'i-lucide-rotate-ccw-key', run: () => emit('choose', 'replaceSecret', client) },
    { label: 'Revoke', icon: 'i-lucide-ban', isDestructive: true, run: () => emit('choose', 'revoke', client) },
  ]
}
</script>

<template>
  <UTable
    :data="clients"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="client => client.clientId"
    caption="Clients, sorted by name"
    :ui="{ root: 'shrink-0', th: 'px-3 py-2', td: 'px-3 py-2 align-top whitespace-normal' }"
  >
    <template #name-cell="{ row: { original: client } }">
      <p class="font-medium text-highlighted wrap-anywhere">
        {{ client.name }}
      </p>
      <p class="font-mono text-xs wrap-anywhere">
        {{ client.clientId }}
      </p>
      <UBadge
        v-if="client.revokedAt"
        color="error"
        variant="subtle"
        icon="i-lucide-ban"
        class="mt-2"
      >
        <span>Revoked on <LocalTime :time="client.revokedAt" /></span>
      </UBadge>
      <div class="mt-2 space-y-2 text-xs lg:hidden">
        <ClientMailboxes :mailboxes="client.mailboxes" />
        <p>Last used: <ClientLastUsed :time="client.lastUsedAt" /></p>
      </div>
    </template>
    <template #mailboxes-cell="{ row: { original: client } }">
      <ClientMailboxes :mailboxes="client.mailboxes" />
    </template>
    <template #lastUsedAt-cell="{ row: { original: client } }">
      <ClientLastUsed
        :time="client.lastUsedAt"
        class="whitespace-nowrap"
      />
    </template>
    <template #actions-header>
      <span class="sr-only">Actions</span>
    </template>
    <template #actions-cell="{ row: { original: client } }">
      <div class="flex justify-end">
        <RowActions
          v-if="!client.revokedAt"
          :target="nameClient(client)"
          :actions="actionsFor(client)"
        />
      </div>
    </template>
    <template #loading>
      <LoadingNote class="justify-center">
        Loading Clients
      </LoadingNote>
    </template>
  </UTable>
</template>
