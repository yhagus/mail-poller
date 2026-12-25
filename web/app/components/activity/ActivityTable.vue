<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

defineProps<{
  entries: ActivityEntry[]
  isLoading: boolean
}>()

// A narrow screen has no room for these columns. The action's cell has their values there.
const onlyOnWideScreens = { class: { th: 'max-[1400px]:hidden', td: 'max-[1400px]:hidden' } }

const columns: TableColumn<ActivityEntry>[] = [
  { accessorKey: 'time', header: 'Time' },
  // On a narrow screen this is the last cell of the row.
  { accessorKey: 'action', header: 'Action' },
  { accessorKey: 'outcome', header: 'Outcome', meta: onlyOnWideScreens },
  { id: 'who', header: 'Who', meta: onlyOnWideScreens },
  { accessorKey: 'mailbox', header: 'Mailbox', meta: onlyOnWideScreens },
  { accessorKey: 'durationMs', header: 'Duration', meta: onlyOnWideScreens },
  { accessorKey: 'sourceAddress', header: 'Source address', meta: onlyOnWideScreens },
]

const rowGrounds = {
  worked: '',
  unknown: '',
  unmatched: '[&>td]:bg-caution-400/12!',
  failed: '[&>td]:bg-booked-500/8!',
} satisfies Record<StatusTone, string>

/** Names the Client that the administrator acted on, and the filters that were used. */
function describeAction({ actor, client, filters }: ActivityEntry): string {
  const usedFilters = Object.entries(filters ?? {})
    .map(([name, value]) => `${name}: ${typeof value === 'string' ? value : JSON.stringify(value)}`)
  const changedClient = actor !== 'client' && client ? [`Client: ${nameClient(client)}`] : []
  return [...changedClient, ...usedFilters].join(', ')
}
</script>

<template>
  <UTable
    :data="entries"
    :columns="columns"
    :loading="isLoading"
    :get-row-id="entry => String(entry.id)"
    caption="Activity log entries, newest first"
    :meta="{ class: { tr: row => rowGrounds[outcomeTone(row.original.outcome)] } }"
    :ui="{ th: 'px-2.5', td: 'px-2.5 py-2.5' }"
  >
    <template #time-cell="{ row: { original: entry } }">
      <LocalTime
        :time="entry.time"
        class="block max-sm:w-20 max-sm:text-xs sm:whitespace-nowrap"
      />
    </template>
    <template #action-cell="{ row: { original: entry } }">
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-semibold text-highlighted">{{ entry.action }}</span>
        <ActivityOutcome
          :outcome="entry.outcome"
          class="min-[1400px]:hidden"
        />
      </div>
      <p
        v-if="describeAction(entry)"
        class="text-xs wrap-anywhere"
      >
        {{ describeAction(entry) }}
      </p>
      <div class="mt-1.5 flex flex-wrap items-center gap-x-5 gap-y-1.5 text-xs min-[1400px]:hidden">
        <ActivityActor :entry="entry" />
        <ActivityMailbox
          v-if="entry.mailbox"
          :name="entry.mailbox"
        />
        <ActivityDuration :entry="entry" />
        <p class="text-muted wrap-anywhere">
          {{ entry.sourceAddress }}
        </p>
      </div>
    </template>
    <template #who-cell="{ row: { original: entry } }">
      <ActivityActor
        :entry="entry"
        class="min-w-32"
      />
    </template>
    <template #mailbox-cell="{ row: { original: entry } }">
      <ActivityMailbox
        v-if="entry.mailbox"
        :name="entry.mailbox"
        class="block min-w-24"
      />
    </template>
    <template #outcome-cell="{ row: { original: entry } }">
      <ActivityOutcome
        :outcome="entry.outcome"
        class="min-w-48 max-w-56"
      />
    </template>
    <template #durationMs-cell="{ row: { original: entry } }">
      <ActivityDuration :entry="entry" />
    </template>
    <template #sourceAddress-cell="{ row: { original: entry } }">
      <!-- An IPv6 address is too long for one line. -->
      <div class="min-w-24 wrap-anywhere">
        {{ entry.sourceAddress }}
      </div>
    </template>
    <template #loading>
      <LoadingNote class="justify-center">
        Loading entries
      </LoadingNote>
    </template>
  </UTable>
</template>
