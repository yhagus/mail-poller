<script setup lang="ts">
useHead({ title: 'Clients' })

const { data: list, status, error, refresh } = useClientList()
const isLoading = computed(() => status.value === 'pending')
const clients = computed(() => list.value?.clients ?? [])
const isEmpty = computed(() => list.value?.clients.length === 0)

const summary = computed(() => {
  const count = clients.value.length
  const revoked = clients.value.filter(client => client.revokedAt).length
  const all = count === 1 ? '1 Client' : `${count} Clients`
  return revoked === 0 ? all : `${all}, ${revoked} revoked`
})

const change = shallowRef<ClientChange | null>(null)
const clientToChange = shallowRef<ManagedClient | null>(null)

// Holds a client secret, which must not outlive this page: never keep it anywhere else.
const issuedClient = shallowRef<IssuedClient | null>(null)

// The credentials replace another dialog, which is gone when they close. Without this, the
// focus would be lost.
watch(issuedClient, (client) => {
  if (!client) document.querySelector('main')?.focus()
}, { flush: 'post' })

function startChange(chosenChange: ClientChange, client: ManagedClient): void {
  change.value = chosenChange
  clientToChange.value = client
}

function showCredentials(client: IssuedClient): void {
  issuedClient.value = client
  void refresh()
}
</script>

<template>
  <DashboardPage title="Clients">
    <template #refresh>
      <RefreshButton
        :is-loading="isLoading"
        @refresh="refresh()"
      />
    </template>
    <template #actions>
      <UButton
        :to="createClientPath"
        size="lg"
        icon="i-lucide-plus"
      >
        Create Client
      </UButton>
    </template>

    <LoadFailure
      v-if="error"
      title="The Clients couldn't be loaded"
      :description="readApiError(error).message"
      :is-retrying="isLoading"
      @retry="refresh()"
    />
    <EmptyNote
      v-else-if="isEmpty"
      title="No Clients yet"
      description="Create one for each QA engineer, so that everyone has their own access."
    />
    <section
      v-else
      aria-labelledby="client-summary"
      class="space-y-3"
    >
      <h2
        id="client-summary"
        class="wide text-xl text-highlighted"
      >
        {{ list ? summary : 'Clients' }}
      </h2>
      <ClientTable
        :clients="clients"
        :is-loading="isLoading"
        @choose="startChange"
      />
      <p class="text-xs text-muted">
        Times are in your time zone, {{ localTimeZone }}. A Client may have been used up to a minute later than shown.
      </p>
    </section>

    <ClientChangeDialog
      v-if="clientToChange"
      v-model="change"
      :client="clientToChange"
      @revoked="refresh()"
      @issued="showCredentials"
    />
    <ClientCredentialsDialog v-model="issuedClient" />
  </DashboardPage>
</template>
