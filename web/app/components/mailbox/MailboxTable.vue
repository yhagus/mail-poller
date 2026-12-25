<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

const props = defineProps<{
  mailboxes: Mailbox[]
  /** `null` as long as they aren't known. */
  clients: ManagedClient[] | null
  isLoading: boolean
}>()

const emit = defineEmits<{
  remove: [mailbox: Mailbox]
}>()

// A rejected login stops every test that uses the Mailbox, so it comes before the others.
const sortedMailboxes = computed(() =>
  props.mailboxes.toSorted((one, other) => Number(isRejected(other)) - Number(isRejected(one))),
)

function isRejected({ loginStatus }: Mailbox): boolean {
  return loginStatus === 'rejected'
}

function clientsOf(mailbox: Mailbox): ManagedClient[] | null {
  return props.clients?.filter(client => !client.revokedAt && client.mailboxes.includes(mailbox.name)) ?? null
}

// A narrow screen has no room for these columns. The name's cell has their values there.
const onlyOnWideScreens = { class: { th: 'max-xl:hidden', td: 'max-xl:hidden' } }

const columns: TableColumn<Mailbox>[] = [
  { accessorKey: 'name', header: 'Mailbox', meta: { class: { th: 'xl:w-[28%]' } } },
  { accessorKey: 'loginStatus', header: 'Login', meta: { class: { th: 'max-xl:hidden xl:w-[29%]', td: 'max-xl:hidden' } } },
  { id: 'clients', header: 'Client access', meta: onlyOnWideScreens },
  { id: 'actions', header: 'Actions' },
]

function actionsFor(mailbox: Mailbox): RowAction[] {
  return [
    { label: 'Edit', icon: 'i-lucide-pencil', run: () => navigateTo(mailboxSettingsPath(mailbox.name)) },
    { label: 'Remove', icon: 'i-lucide-trash-2', isDestructive: true, run: () => emit('remove', mailbox) },
  ]
}

function describeServer({ host, port, tlsMode }: Mailbox): string {
  return `${host}, port ${port}, ${tlsModeLabels[tlsMode]}`
}
</script>

<template>
  <UTable
    :data="sortedMailboxes"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="mailbox => mailbox.name"
    :meta="{ class: { tr: row => isRejected(row.original) ? 'bg-booked-50 dark:bg-booked-950/50' : '' } }"
    caption="Mailboxes, the ones with a rejected login first"
  >
    <template #name-cell="{ row: { original: mailbox } }">
      <ULink
        :to="mailboxPath(mailbox.name)"
        class="text-base leading-tight font-semibold text-highlighted wrap-anywhere hover:underline"
      >
        {{ mailbox.name }}
      </ULink>
      <p class="text-xs text-muted wrap-anywhere">
        {{ mailbox.username }}
      </p>
      <p class="text-xs text-muted wrap-anywhere">
        {{ describeServer(mailbox) }}
      </p>
      <div class="mt-3 space-y-2 xl:hidden">
        <MailboxLoginStatus :status="mailbox.loginStatus" />
        <div>
          <p class="text-xs text-muted">
            Clients that can Poll it
          </p>
          <MailboxClients
            :mailbox-name="mailbox.name"
            :clients="clientsOf(mailbox)"
          />
        </div>
        <UButton
          v-if="isRejected(mailbox)"
          :to="mailboxSettingsPath(mailbox.name)"
          size="lg"
          color="error"
          variant="outline"
          class="sm:hidden"
        >
          Enter new password
        </UButton>
      </div>
    </template>
    <template #loginStatus-cell="{ row: { original: mailbox } }">
      <MailboxLoginStatus :status="mailbox.loginStatus" />
    </template>
    <template #clients-cell="{ row: { original: mailbox } }">
      <MailboxClients
        :mailbox-name="mailbox.name"
        :clients="clientsOf(mailbox)"
      />
    </template>
    <template #actions-header>
      <span class="sr-only">Actions</span>
    </template>
    <template #actions-cell="{ row: { original: mailbox } }">
      <div class="flex items-center justify-end gap-1 whitespace-nowrap">
        <UButton
          v-if="isRejected(mailbox)"
          :to="mailboxSettingsPath(mailbox.name)"
          size="lg"
          color="error"
          variant="outline"
          class="max-sm:hidden"
        >
          Enter new password
        </UButton>
        <UButton
          v-else
          :to="mailboxPath(mailbox.name)"
          variant="ghost"
          :aria-label="`Open ${mailbox.name}`"
          class="max-sm:hidden"
        >
          Open
        </UButton>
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
