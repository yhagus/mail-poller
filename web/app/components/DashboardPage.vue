<script setup lang="ts">
/**
 * A page of the dashboard: a header with the title and actions, and the page's content
 * below it. The head can hold more in its `head` slot, such as the latest Polls. On a phone
 * only `refresh` fits next to the title, and `actions` go below it.
 */
withDefaults(defineProps<{
  title: string
  /** Leads back to the list that this page belongs to. */
  parent?: { label: string, to: string } | null
  /** On a wide screen the content fills the rest of the screen and scrolls by itself. */
  isFilling?: boolean
}>(), { parent: null, isFilling: false })
</script>

<template>
  <div
    class="flex min-w-0 flex-1 flex-col overflow-y-auto bg-ground"
    :class="{ 'overflow-hidden': isFilling }"
  >
    <header class="shrink-0 space-y-6 px-4 pt-5 sm:px-6 lg:px-10 lg:pt-8">
      <div class="flex min-h-10 flex-wrap items-center gap-x-2 gap-y-3">
        <UDashboardSidebarToggle class="-ms-1.5" />
        <UButton
          v-if="parent"
          :to="parent.to"
          color="neutral"
          variant="ghost"
          size="lg"
          icon="i-lucide-arrow-left"
          :aria-label="parent.label"
          class="-ms-2"
        />
        <h1 class="wide min-w-0 flex-1 basis-40 text-2xl leading-tight text-highlighted wrap-anywhere sm:text-3xl">
          {{ title }}
        </h1>
        <slot name="refresh" />
        <div
          v-if="$slots.actions"
          class="flex shrink-0 flex-wrap items-center gap-2"
        >
          <slot name="actions" />
        </div>
      </div>
      <slot name="head" />
    </header>

    <div
      class="flex flex-1 flex-col"
      :class="isFilling ? 'mt-6 min-h-0 border-t border-default' : 'gap-6 px-4 pt-6 pb-10 sm:px-6 lg:px-10'"
    >
      <slot />
    </div>
  </div>
</template>
