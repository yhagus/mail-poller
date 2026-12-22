<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

defineProps<{
  mailboxes: Mailbox[]
  isLoading: boolean
}>()

const emit = defineEmits<{
  edit: [mailbox: Mailbox]
  remove: [mailbox: Mailbox]
}>()

// A narrow screen has no room for these columns. The name's cell has their values there.
const onlyOnWideScreens = { class: { th: 'max-xl:hidden', td: 'max-xl:hidden' } }

const columns: TableColumn<Mailbox>[] = [
  { accessorKey: 'name', header: 'Name' },
  { accessorKey: 'loginStatus', header: 'Login', meta: onlyOnWideScreens },
  { id: 'connection', header: 'Signs in with', meta: onlyOnWideScreens },
  { id: 'actions', header: 'Actions' },
]

function actionsFor(mailbox: Mailbox): RowAction[] {
  return [
    { label: 'Edit', icon: 'i-lucide-pencil', run: () => emit('edit', mailbox) },
    { label: 'Remove', icon: 'i-lucide-trash-2', isDestructive: true, run: () => emit('remove', mailbox) },
  ]
}

function describeServer({ host, port, tlsMode }: Mailbox): string {
  return `${host}, port ${port}, ${tlsModeLabels[tlsMode]}`
}
</script>

<template>
  <UTable
    :data="mailboxes"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="mailbox => mailbox.name"
    caption="Mailboxes, sorted by name"
    :ui="{ root: 'shrink-0', th: 'px-3 py-2', td: 'px-3 py-2 align-top whitespace-normal' }"
  >
    <template #name-cell="{ row: { original: mailbox } }">
      <ULink
        :to="mailboxPath(mailbox.name)"
        class="font-medium text-highlighted underline-offset-4 wrap-anywhere hover:underline"
      >
        {{ mailbox.name }}
      </ULink>
      <div class="mt-1 space-y-1 text-xs wrap-anywhere xl:hidden">
        <p>{{ mailbox.username }}</p>
        <p>{{ describeServer(mailbox) }}</p>
        <MailboxLoginStatus :status="mailbox.loginStatus" />
      </div>
    </template>
    <template #loginStatus-cell="{ row: { original: mailbox } }">
      <MailboxLoginStatus :status="mailbox.loginStatus" />
    </template>
    <template #connection-cell="{ row: { original: mailbox } }">
      <div class="wrap-anywhere">
        <p>{{ mailbox.username }}</p>
        <p>{{ describeServer(mailbox) }}</p>
      </div>
    </template>
    <template #actions-header>
      <span class="sr-only">Actions</span>
    </template>
    <template #actions-cell="{ row: { original: mailbox } }">
      <div class="flex justify-end">
        <RowActions
          :target="mailbox.name"
          :actions="actionsFor(mailbox)"
        />
      </div>
    </template>
    <template #loading>
      <LoadingNote class="justify-center">
        Loading Mailboxes
      </LoadingNote>
    </template>
  </UTable>
</template>
