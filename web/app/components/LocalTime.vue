<script setup lang="ts">
/** Shows a time in the browser's time zone. Its tooltip has the time in UTC, as the API gives it. */
withDefaults(defineProps<{
  time: string
  /** Leaves out the date for a time of today, and the seconds for any other. */
  isShort?: boolean
}>(), { isShort: false })
</script>

<template>
  <time
    :datetime="time"
    :title="time"
    class="tabular-nums"
  >{{ isShort ? formatShortTime(time, new Date()) : formatLocalTime(time) }}</time>
</template>
