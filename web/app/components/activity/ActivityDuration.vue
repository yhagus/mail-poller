<script setup lang="ts">
/** How long something took. A Poll also gets its lane of the Poll clock, 0 to 120 seconds. */
defineProps<{ entry: ActivityEntry }>()
</script>

<template>
  <div class="flex items-center gap-3 whitespace-nowrap tabular-nums">
    <div
      v-if="entry.action === 'poll'"
      class="h-7 w-24 shrink-0 rounded-sm bg-stripe px-2.5"
    >
      <PollLane
        is-small
        :waited-ms="entry.durationMs"
        :limit-seconds="readPollRun(entry).limitSeconds"
        :tone="outcomeTone(entry.outcome)"
      />
    </div>
    {{ formatDuration(entry.durationMs) }}
  </div>
</template>
