<script setup lang="ts">
/**
 * Copies `value` and says whether that worked. Show the value next to the button, in an
 * element that can be selected: over plain HTTP, browsers don't let a page copy anything.
 */
const props = defineProps<{
  value: string
  /** Says what is copied, such as "client ID". */
  name: string
}>()

const confirmationMs = 2000

const looks = {
  idle: { icon: 'i-lucide-copy', color: 'neutral', label: 'Copy' },
  copied: { icon: 'i-lucide-check', color: 'neutral', label: 'Copied' },
  failed: { icon: 'i-lucide-copy-x', color: 'error', label: 'Couldn\'t copy' },
} as const

const state = ref<keyof typeof looks>('idle')
const look = computed(() => looks[state.value])

let confirmationTimer: ReturnType<typeof setTimeout> | undefined
onScopeDispose(() => clearTimeout(confirmationTimer))

async function handleCopy() {
  clearTimeout(confirmationTimer)
  try {
    // Over plain HTTP `clipboard` is undefined, which ends up in `catch` too.
    await navigator.clipboard.writeText(props.value)
  }
  catch {
    state.value = 'failed'
    return
  }
  state.value = 'copied'
  confirmationTimer = setTimeout(() => {
    state.value = 'idle'
  }, confirmationMs)
}
</script>

<template>
  <div class="flex flex-col items-end gap-1">
    <UButton
      :icon="look.icon"
      :color="look.color"
      variant="outline"
      size="sm"
      @click="handleCopy"
    >
      {{ look.label }} <span class="sr-only">{{ name }}</span>
    </UButton>
    <p
      role="status"
      :class="state === 'failed' ? 'text-xs text-error' : 'sr-only'"
    >
      <template v-if="state === 'copied'">
        The {{ name }} is copied.
      </template>
      <template v-else-if="state === 'failed'">
        Select the {{ name }} and copy it by hand.
      </template>
    </p>
  </div>
</template>
