<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

defineProps<{
  entries: ActivityEntry[]
  isLoading: boolean
}>()

// A narrow screen has no room for these columns. The action's cell has their values there.
const onlyOnWideScreens = { class: { th: 'max-xl:hidden', td: 'max-xl:hidden' } }

const columns: TableColumn<ActivityEntry>[] = [
  { accessorKey: 'time', header: 'Time' },
  { accessorKey: 'action', header: 'Action' },
  { accessorKey: 'outcome', header: 'Outcome', meta: onlyOnWideScreens },
  { id: 'who', header: 'Who', meta: onlyOnWideScreens },
  { accessorKey: 'mailbox', header: 'Mailbox', meta: onlyOnWideScreens },
  { accessorKey: 'durationMs', header: 'Duration', meta: onlyOnWideScreens },
  { accessorKey: 'sourceAddress', header: 'Source address', meta: onlyOnWideScreens },
]

function whoActed({ actor, client }: ActivityEntry): string {
  return actor === 'client' && client ? nameClient(client) : actor
}

/** Adds the client ID, because two Clients can have the same name. */
function nameClient({ name, clientId }: NonNullable<ActivityEntry['client']>): string {
  return `${name} (${clientId})`
}

/** Names the Client that the administrator acted on, and the filters that were used. */
function describeAction({ actor, client, filters }: ActivityEntry): string {
  const usedFilters = Object.entries(filters ?? {})
    .map(([name, value]) => `${name}: ${typeof value === 'string' ? value : JSON.stringify(value)}`)
  const changedClient = actor !== 'client' && client ? [`Client: ${nameClient(client)}`] : []
  return [...changedClient, ...usedFilters].join(', ')
}

function describeHiddenColumns(entry: ActivityEntry): string {
  return [whoActed(entry), entry.mailbox, entry.sourceAddress, formatDuration(entry.durationMs)]
    .filter(detail => detail !== null)
    .join(' · ')
}
</script>

<template>
  <UTable
    :data="entries"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="entry => String(entry.id)"
    caption="Activity log entries, newest first"
    :ui="{ root: 'shrink-0', th: 'px-3 py-2', td: 'px-3 py-2 align-top whitespace-normal' }"
  >
    <template #time-cell="{ row: { original: entry } }">
      <time
        :datetime="entry.time"
        :title="entry.time"
        class="tabular-nums sm:whitespace-nowrap"
      >{{ formatLocalTime(entry.time) }}</time>
    </template>
    <template #action-cell="{ row: { original: entry } }">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-highlighted">{{ entry.action }}</span>
        <ActivityOutcome
          :outcome="entry.outcome"
          class="xl:hidden"
        />
      </div>
      <p
        v-if="describeAction(entry)"
        class="text-xs wrap-anywhere"
      >
        {{ describeAction(entry) }}
      </p>
      <p class="text-xs wrap-anywhere xl:hidden">
        {{ describeHiddenColumns(entry) }}
      </p>
    </template>
    <template #who-cell="{ row: { original: entry } }">
      <div class="min-w-32 wrap-anywhere">
        {{ whoActed(entry) }}
      </div>
    </template>
    <template #outcome-cell="{ row: { original: entry } }">
      <ActivityOutcome
        :outcome="entry.outcome"
        class="whitespace-nowrap"
      />
    </template>
    <template #durationMs-cell="{ row: { original: entry } }">
      <span class="whitespace-nowrap tabular-nums">{{ formatDuration(entry.durationMs) }}</span>
    </template>
    <template #sourceAddress-cell="{ row: { original: entry } }">
      <span class="wrap-anywhere">{{ entry.sourceAddress }}</span>
    </template>
    <template #loading>
      Loading entries
    </template>
    <template #empty>
      <slot name="empty" />
    </template>
  </UTable>
</template>
