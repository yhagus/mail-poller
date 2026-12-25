<script setup lang="ts">
/** The latest Polls next to each other on one clock, of everyone or of one Client. */
const props = withDefaults(defineProps<{
  /** Shows only the Polls of the Client with this ID. */
  clientId?: string
}>(), { clientId: '' })

const shownPolls = 5
const query = computed(() => withoutEmpty({ action: 'poll', client: props.clientId }))

const { data: page, status, error, refresh } = useApiFetch<ActivityPage>('/activity', {
  key: `latest-polls-${props.clientId}`,
  query: { ...query.value, limit: shownPolls },
})
const runs = computed(() => page.value?.entries.map(readPollRun) ?? [])

const tickSeconds = Array.from({ length: longestPollSeconds / 15 + 1 }, (_, index) => index * 15)

defineExpose({ refresh })
</script>

<template>
  <section
    aria-labelledby="latest-polls"
    class="sheet @container px-4 py-4 sm:px-6 sm:py-5"
  >
    <div class="flex items-center justify-between gap-3">
      <h2
        id="latest-polls"
        class="wide text-xl text-highlighted"
      >
        Latest Polls
      </h2>
      <UButton
        v-if="runs.length"
        :to="{ path: '/activity', query }"
        variant="link"
        trailing-icon="i-lucide-arrow-right"
        class="-me-2"
      >
        All Polls
      </UButton>
    </div>
    <div
      v-if="runs.length && !error"
      class="mt-3 grid gap-x-6 @3xl:grid-cols-[13.5rem_1fr_12rem]"
    >
      <div
        aria-hidden="true"
        class="relative mx-4 h-6 text-xs text-muted tabular-nums @3xl:col-start-2"
      >
        <span
          v-for="second in tickSeconds"
          :key="second"
          class="absolute -translate-x-1/2 whitespace-nowrap"
          :class="{ '@max-xl:hidden': second % 30 !== 0 }"
          :style="{ left: `${second / longestPollSeconds * 100}%` }"
        >{{ second }}s</span>
      </div>
    </div>

    <div
      v-if="error || !page || runs.length === 0"
      class="grid min-h-24 content-center text-sm"
    >
      <p
        v-if="error"
        role="status"
      >
        The latest Polls couldn't be loaded.
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          class="ms-2"
          :loading="status === 'pending'"
          @click="refresh()"
        >
          Load the Polls again
        </UButton>
      </p>
      <LoadingNote v-else-if="!page">
        Loading the latest Polls
      </LoadingNote>
      <p
        v-else
        class="max-w-prose text-muted"
      >
        No Poll in the last 7 days. The next Poll will show how long it waited for a Message.
      </p>
    </div>
    <ol
      v-else
      class="divide-y divide-default border-t border-default"
    >
      <li
        v-for="run in runs"
        :key="run.id"
        class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 @max-3xl:pt-3 @3xl:min-h-14 @3xl:gap-x-6 @3xl:grid-cols-[13.5rem_1fr_12rem]"
      >
        <div class="min-w-0 leading-tight">
          <p
            v-if="!clientId"
            class="truncate text-sm font-semibold"
          >
            <ULink
              v-if="run.client"
              :to="clientPath(run.client.clientId)"
              class="text-highlighted hover:underline"
            >{{ run.client.name }}</ULink>
            <template v-else>
              Unknown Client
            </template>
          </p>
          <p
            class="truncate"
            :class="clientId ? 'text-sm font-semibold' : 'text-xs text-muted'"
          >
            <template v-if="run.mailbox">
              <ULink
                :to="mailboxPath(run.mailbox)"
                class="underline decoration-current/30 hover:text-highlighted hover:decoration-current"
                :class="clientId ? 'text-highlighted' : 'text-muted'"
              >{{ run.mailbox }}</ULink>,
            </template>
            <LocalTime
              :time="run.time"
              is-short
              :class="{ 'text-xs font-normal text-muted': clientId }"
            />
          </p>
        </div>
        <div class="chalk mx-4 h-6 self-stretch @max-3xl:my-1 @max-3xl:col-span-2 @max-3xl:row-start-2 @3xl:h-full">
          <PollLane
            :waited-ms="run.waitedMs"
            :limit-seconds="run.limitSeconds"
            :tone="run.tone"
          />
        </div>
        <div class="min-w-0 text-end leading-tight wrap-anywhere @max-3xl:max-w-36">
          <p
            v-if="run.tone === 'worked'"
            class="flex items-center justify-end gap-1.5 font-semibold text-worked tabular-nums"
          >
            <StatusMark tone="worked" />
            <span class="sr-only">Match after </span>{{ run.summary }}
          </p>
          <template v-else>
            <p
              class="text-sm font-semibold"
              :class="{ 'text-(--amber)': run.tone === 'unmatched', 'text-error': run.tone === 'failed' }"
            >
              <ULink
                v-if="run.nextStep"
                :to="run.nextStep"
                class="text-inherit underline decoration-current/40 decoration-1 hover:text-inherit hover:decoration-current"
              >
                {{ run.summary }}
              </ULink>
            </p>
            <p
              v-if="run.tone === 'unmatched'"
              :title="run.searchedFor"
              class="ms-auto max-w-full truncate text-xs text-muted"
            >
              {{ run.searchedFor || 'Any Message' }}
            </p>
          </template>
        </div>
      </li>
    </ol>
  </section>
</template>
