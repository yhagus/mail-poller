<script setup lang="ts">
const props = defineProps<{ links: MessageLink[] }>()

// A newsletter can have hundreds of links, and the text of the Message is below them.
const firstLinkCount = 5

const isAllShown = ref(false)
const shownLinks = computed(() => isAllShown.value ? props.links : props.links.slice(0, firstLinkCount))
</script>

<template>
  <section class="space-y-2">
    <h3 class="text-sm font-medium text-highlighted">
      Links
    </h3>
    <p
      v-if="links.length === 0"
      class="text-sm text-muted"
    >
      No links were found.
    </p>
    <template v-else>
      <!-- Many links work only once, so they are copied to where they are tested, not opened here. -->
      <ul class="divide-y divide-default rounded-md bg-elevated px-3">
        <li
          v-for="(link, index) in shownLinks"
          :key="link.url"
          class="flex items-start justify-between gap-3 py-3"
        >
          <div class="min-w-0 space-y-1 text-sm">
            <p
              v-if="link.text"
              class="line-clamp-3 text-highlighted wrap-anywhere"
            >
              {{ revealDirectionMarks(link.text) }}
            </p>
            <MessageLinkUrl :url="link.url" />
          </div>
          <CopyButton
            :value="link.url"
            :name="`link ${index + 1}`"
          />
        </li>
      </ul>
      <UButton
        v-if="shownLinks.length < links.length"
        color="neutral"
        variant="ghost"
        size="sm"
        @click="isAllShown = true"
      >
        Show all {{ links.length }} links
      </UButton>
    </template>
  </section>
</template>
