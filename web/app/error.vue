<script setup lang="ts">
import type { NuxtError } from '#app'

const props = defineProps<{ error: NuxtError }>()

const isUnknownPage = computed(() => props.error.status === 404)

function handleReload() {
  window.location.reload()
}
</script>

<template>
  <UApp>
    <main class="grid min-h-svh place-items-center p-4">
      <UEmpty
        v-if="isUnknownPage"
        icon="i-lucide-circle-help"
        title="There is no such page"
        :actions="[{ label: 'Go to the start page', onClick: () => clearError({ redirect: '/' }) }]"
      />
      <UEmpty
        v-else
        icon="i-lucide-circle-alert"
        title="The dashboard can't be shown"
        :description="error.message"
        :actions="[{ label: 'Try again', onClick: handleReload }]"
      />
    </main>
  </UApp>
</template>
