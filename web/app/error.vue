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
    <main class="dark pitch grid min-h-svh items-center bg-pitch-900 px-6 py-10 sm:px-[12.5%]">
      <div class="max-w-xl space-y-6">
        <h1 class="wide text-4xl leading-none wrap-anywhere sm:text-5xl">
          {{ isUnknownPage ? 'There is no such page' : 'The dashboard can\'t be shown' }}
        </h1>
        <p v-if="!isUnknownPage">
          {{ error.message }}
        </p>
        <UButton
          v-if="isUnknownPage"
          size="xl"
          @click="clearError({ redirect: '/' })"
        >
          Go to the start page
        </UButton>
        <UButton
          v-else
          size="xl"
          @click="handleReload"
        >
          Try again
        </UButton>
      </div>
    </main>
  </UApp>
</template>
