<script setup lang="ts">
/** Shows a time in the browser's time zone. Its tooltip has the time in UTC, as the API gives it. */
defineProps<{ time: string }>()
</script>

<template>
  <time
    :datetime="time"
    :title="time"
    class="tabular-nums"
  >{{ formatLocalTime(time) }}</time>
</template>
