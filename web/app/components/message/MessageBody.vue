<script setup lang="ts">
import type { TabsItem } from '@nuxt/ui'

defineProps<{
  message: Message
  textFromHtml: string | null
}>()

// Plain text comes first for every Message. Its HTML is only shown when it is asked for.
const tabs: TabsItem[] = [
  { label: 'Plain text', slot: 'text' as const },
  { label: 'HTML', slot: 'html' as const },
]
</script>

<template>
  <section class="space-y-2">
    <h3 class="text-sm font-medium text-highlighted">
      Content
    </h3>
    <MessageText
      v-if="message.html === null"
      :message="message"
      :text-from-html="textFromHtml"
    />
    <UTabs
      v-else
      :items="tabs"
      color="neutral"
      size="sm"
      :ui="{ list: 'w-fit' }"
      class="items-start gap-3"
    >
      <template #text>
        <MessageText
          :message="message"
          :text-from-html="textFromHtml"
        />
      </template>
      <template #html>
        <MessageHtml :html="message.html" />
      </template>
    </UTabs>
  </section>
</template>
