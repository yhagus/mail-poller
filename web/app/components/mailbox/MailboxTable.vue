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
  { id: 'actions', header: 'Actions', meta: { class: { th: 'text-right' } } },
]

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
    caption="Mailboxes"
    :ui="{ root: 'shrink-0', th: 'px-3 py-2', td: 'px-3 py-3 align-top whitespace-normal' }"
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
    <template #actions-cell="{ row: { original: mailbox } }">
      <div class="flex justify-end gap-2">
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          icon="i-lucide-pencil"
          :aria-label="`Edit ${mailbox.name}`"
          @click="emit('edit', mailbox)"
        >
          <span class="max-sm:hidden">Edit</span>
        </UButton>
        <UButton
          color="error"
          variant="outline"
          size="sm"
          icon="i-lucide-trash-2"
          :aria-label="`Remove ${mailbox.name}`"
          @click="emit('remove', mailbox)"
        >
          <span class="max-sm:hidden">Remove</span>
        </UButton>
      </div>
    </template>
    <template #loading>
      <LoadingNote class="justify-center">
        Loading Mailboxes
      </LoadingNote>
    </template>
  </UTable>
</template>
