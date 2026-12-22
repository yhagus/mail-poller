<script setup lang="ts">
defineProps<{ time: string | null }>()
</script>

<template>
  <time
    v-if="time"
    :datetime="time"
    :title="time"
    class="tabular-nums"
  >{{ formatLocalTime(time) }}</time>
  <span v-else>Never</span>
</template>
