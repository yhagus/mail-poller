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
const loadError = computed(() =>
  placeFormError(error.value ? readApiError(error.value) : null, activityFilterNames),
)

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

function pageLocation(shownFilters: ActivityFilters, shownCursor = ''): PageLocation {
  return { path: route.path, query: withoutEmpty({ ...shownFilters, cursor: shownCursor }) }
}
</script>

<template>
  <UDashboardPanel id="activity">
    <template #header>
      <UDashboardNavbar title="Activity log">
        <template #right>
          <UButton
            color="neutral"
            variant="ghost"
            icon="i-lucide-refresh-cw"
            :loading="isLoading"
            @click="refresh()"
          >
            Refresh
          </UButton>
        </template>
      </UDashboardNavbar>
    </template>

    <template #body>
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

      <UAlert
        v-if="loadError.general"
        role="alert"
        color="error"
        variant="subtle"
        icon="i-lucide-circle-alert"
        title="The Activity log couldn't be loaded"
        :description="loadError.general"
        :actions="[{ label: 'Try again', color: 'neutral', variant: 'outline', onClick: () => refresh() }]"
      />

      <template v-if="!error">
        <ActivityTable
          :entries="page?.entries ?? []"
          :is-loading="isLoading"
        >
          <template #empty>
            {{ hasFilters ? 'No entries match these filters. Names have to match exactly.' : 'No entries.' }}
          </template>
        </ActivityTable>

        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-xs text-muted">
            Times are in your time zone, {{ timeZone }}. Entries are kept for 7 days.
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
    </template>
  </UDashboardPanel>
</template>
