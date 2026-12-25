<script setup lang="ts">
useHead({ title: 'Activity log' })

const route = useRoute()

// The address holds what the page shows, so a reload or a shared link shows the same.
const filters = computed(() => readActivityFilters(route.query))
const cursor = computed(() => readParameter(route.query, 'cursor'))
const hasFilters = computed(() => Object.values(filters.value).some(value => value !== ''))

const { data: page, status, error, refresh } = useApiFetch<ActivityPage>('/activity', {
  query: computed(() => withoutEmpty({ ...filters.value, cursor: cursor.value })),
})
const isLoading = computed(() => status.value === 'pending')
// While other filters are loading, the page still has the entries of the ones before.
const isEmpty = computed(() => !isLoading.value && page.value?.entries.length === 0)
const loadError = computed(() =>
  placeFormError(error.value ? readApiError(error.value) : null, activityFilterNames),
)

// The questions that a failed test raises. They replace whatever filters are set.
const quickViews: { label: string, query: Record<string, string> }[] = [
  { label: 'Everything', query: {} },
  { label: 'Polls', query: { action: 'poll' } },
  { label: 'Polls without a match', query: { outcome: 'poll_timeout' } },
  { label: 'Rejected logins', query: { outcome: 'mailbox_login_rejected' } },
]

const usedFilters = computed(() => withoutEmpty(filters.value))

function isOpenView(query: Record<string, string>): boolean {
  return JSON.stringify(query) === JSON.stringify(usedFilters.value)
}

function pageLocation(shownFilters: ActivityFilters, shownCursor = ''): PageLocation {
  return { path: route.path, query: withoutEmpty({ ...shownFilters, cursor: shownCursor }) }
}
</script>

<template>
  <DashboardPage title="Activity log">
    <template #refresh>
      <RefreshButton
        :is-loading="isLoading"
        @refresh="refresh()"
      />
    </template>
    <template #head>
      <nav
        aria-label="Quick views"
        class="flex flex-wrap gap-1"
      >
        <UButton
          v-for="{ label, query } in quickViews"
          :key="label"
          :to="{ path: route.path, query }"
          color="primary"
          :variant="isOpenView(query) ? 'solid' : 'ghost'"
          :aria-current="isOpenView(query) ? 'true' : undefined"
        >
          {{ label }}
        </UButton>
      </nav>
    </template>

    <ActivityFilterForm
      :filters="filters"
      :errors="loadError.byField"
      @apply="applied => navigateTo(pageLocation(applied))"
    >
      <template #actions>
        <UButton
          v-if="hasFilters"
          :to="{ path: route.path }"
          color="neutral"
          variant="ghost"
        >
          Clear filters
        </UButton>
      </template>
    </ActivityFilterForm>

    <LoadFailure
      v-if="loadError.general"
      title="The Activity log couldn't be loaded"
      :description="loadError.general"
      :is-retrying="isLoading"
      @retry="refresh()"
    />

    <template v-if="!error">
      <EmptyNote
        v-if="isEmpty"
        :title="hasFilters ? 'No entries match these filters' : 'No entries'"
        :description="hasFilters ? 'Names have to match exactly.' : undefined"
      />
      <ActivityTable
        v-else
        :entries="page?.entries ?? []"
        :is-loading="isLoading"
      />

      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-xs text-muted">
          Times are in your time zone, {{ localTimeZone }}. Entries are kept for 7 days.
        </p>
        <nav
          v-if="cursor || page?.nextCursor"
          aria-label="Activity log pages"
          class="flex gap-2"
        >
          <UButton
            v-if="cursor"
            :to="pageLocation(filters)"
            color="neutral"
            variant="ghost"
          >
            Newest entries
          </UButton>
          <UButton
            v-if="page?.nextCursor"
            :to="pageLocation(filters, page.nextCursor)"
            color="neutral"
            variant="outline"
            trailing-icon="i-lucide-arrow-right"
          >
            Older entries
          </UButton>
        </nav>
      </div>
    </template>
  </DashboardPage>
</template>
