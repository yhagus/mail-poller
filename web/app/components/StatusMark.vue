<script setup lang="ts">
defineProps<{ tone: StatusTone }>()

const looks = {
  worked: { icon: 'i-lucide-circle-check', color: 'text-worked' },
  unmatched: { icon: 'i-lucide-clock', color: 'text-(--amber)' },
  failed: { icon: 'i-lucide-circle-alert', color: 'text-error' },
  unknown: { icon: 'i-lucide-circle-dashed', color: 'text-muted' },
} satisfies Record<StatusTone, { icon: string, color: string }>
</script>

<template>
  <UIcon
    :name="looks[tone].icon"
    class="h-[1lh] w-4 shrink-0"
    :class="looks[tone].color"
    aria-hidden="true"
  />
</template>
