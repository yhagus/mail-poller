<script setup lang="ts">
/** The credentials of a Client, next to its form. The secret itself can't be shown. */
defineProps<{ client: ManagedClient }>()

const emit = defineEmits<{ replaceSecret: [] }>()
</script>

<template>
  <section
    aria-labelledby="client-access"
    class="space-y-5 rounded-lg bg-stripe p-5"
  >
    <h2
      id="client-access"
      class="wide text-lg leading-tight text-highlighted"
    >
      Credentials
    </h2>
    <ClientCredential
      name="client ID"
      :value="client.clientId"
    />
    <div class="text-sm">
      <p class="font-semibold text-highlighted">
        Last used
      </p>
      <ClientLastUsed :time="client.lastUsedAt" />
      <p
        v-if="client.lastUsedAt"
        class="text-xs text-muted"
      >
        {{ localTimeZone }}. It can be up to a minute old.
      </p>
    </div>
    <div class="space-y-2 text-sm">
      <p class="font-semibold text-highlighted">
        Client secret
      </p>
      <p class="text-muted">
        It was shown once. If it is lost, replace it.
      </p>
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-rotate-ccw-key"
        @click="emit('replaceSecret')"
      >
        Replace secret
      </UButton>
    </div>
  </section>
</template>
