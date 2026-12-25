<script setup lang="ts">
const props = defineProps<{
  message: Message
  textFromHtml: string | null
}>()

const text = computed(() => props.textFromHtml ?? props.message.text ?? '')
</script>

<template>
  <p
    v-if="text.trim() === ''"
    class="text-sm text-muted"
  >
    This Message has no text.
  </p>
  <div
    v-else
    class="space-y-3"
  >
    <p
      v-if="textFromHtml !== null"
      class="text-xs text-muted"
    >
      This Message has no plain text. This is the text in its HTML.
    </p>
    <p
      dir="auto"
      class="max-w-prose text-sm whitespace-pre-wrap wrap-anywhere"
    >
      {{ text }}
    </p>
  </div>
</template>
