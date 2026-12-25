<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

const props = defineProps<{
  clients: ManagedClient[]
  isLoading: boolean
}>()

const emit = defineEmits<{
  choose: [change: ClientChange, client: ManagedClient]
}>()

// A revoked Client stays in the list for good, and nothing can be done with it.
const sortedClients = computed(() =>
  props.clients.toSorted((one, other) => Number(Boolean(one.revokedAt)) - Number(Boolean(other.revokedAt))),
)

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
    { label: 'Edit', icon: 'i-lucide-pencil', run: () => navigateTo(clientPath(client.clientId)) },
    { label: 'Replace secret', icon: 'i-lucide-rotate-ccw-key', run: () => emit('choose', 'replaceSecret', client) },
    { label: 'Revoke', icon: 'i-lucide-ban', isDestructive: true, run: () => emit('choose', 'revoke', client) },
  ]
}
</script>

<template>
  <UTable
    :data="sortedClients"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="client => client.clientId"
    caption="Clients, the revoked ones last"
  >
    <template #name-cell="{ row: { original: client } }">
      <ULink
        :to="clientPath(client.clientId)"
        class="text-lg leading-tight font-bold wrap-anywhere hover:underline"
        :class="client.revokedAt ? 'text-muted' : 'text-highlighted'"
      >
        {{ client.name }}
      </ULink>
      <p class="font-mono text-xs text-muted wrap-anywhere">
        {{ client.clientId }}
      </p>
      <div
        v-if="client.revokedAt"
        class="mt-1 flex gap-2 text-sm text-muted"
      >
        <UIcon
          name="i-lucide-ban"
          class="size-4 h-[1lh] shrink-0"
        />
        <span>Revoked on <LocalTime :time="client.revokedAt" /></span>
      </div>
      <div class="mt-3 space-y-2 lg:hidden">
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
