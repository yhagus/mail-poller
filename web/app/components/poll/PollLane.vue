<script setup lang="ts">
/**
 * Draws one Poll on the clock: from its Bookmark on the left to where it ended, with a faint
 * line up to its time limit. It is decoration, so the same facts must be next to it as text.
 */
withDefaults(defineProps<{
  waitedMs: number
  limitSeconds: number | null
  tone: StatusTone
  isSmall?: boolean
}>(), { isSmall: false })

// The last check of a Poll can end after its time limit, and so after the end of the lane.
function toPercent(seconds: number): string {
  return `${Math.min(seconds / longestPollSeconds, 1) * 100}%`
}

const runs = {
  worked: 'bg-worked',
  unmatched: 'bg-amber-500',
  failed: 'bg-failed',
  unknown: 'bg-muted',
} satisfies Record<StatusTone, string>
</script>

<template>
  <div
    aria-hidden="true"
    class="relative h-full [clip-path:inset(-0.5rem_-1rem_-0.5rem_-1rem)]"
  >
    <span
      v-if="limitSeconds"
      class="absolute inset-y-0 start-0 my-auto h-1 rounded-full bg-accented/40"
      :style="{ width: toPercent(limitSeconds) }"
    />
    <span
      class="run-out absolute inset-y-0 start-0 flex items-center"
      :style="{ width: toPercent(waitedMs / 1000) }"
    >
      <span
        class="w-full rounded-full"
        :class="[runs[tone], isSmall ? 'h-1' : 'h-2']"
      />
      <span
        class="absolute end-0 translate-x-1/2 ring-2 ring-default"
        :class="[runs[tone], isSmall ? 'size-2' : 'size-3', tone === 'worked' ? 'rounded-full' : 'rotate-45 rounded-xs']"
      />
    </span>
  </div>
</template>
