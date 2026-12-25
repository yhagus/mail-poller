<script setup lang="ts">
useHead({ title: 'Create Client' })

const { $api } = useNuxtApp()

// The Mailboxes page leads here with the Mailbox that has no Client yet.
const mailboxName = readParameter(useRoute().query, 'mailbox')
const initialFields: ClientFields = { name: '', mailboxes: mailboxName ? [mailboxName] : [] }

// Holds a client secret, which must not outlive this page: never keep it anywhere else.
const issuedClient = shallowRef<IssuedClient | null>(null)

async function createClient(fields: ClientFields): Promise<void> {
  issuedClient.value = await $api<IssuedClient>('/clients', { method: 'POST', body: fields })
}

// Whoever has the credentials is done here. The form would only create a second Client.
watch(issuedClient, (client) => {
  if (!client) navigateTo('/clients')
})

const handedOver = [
  { variable: 'MAIL_POLLER_URL', meaning: 'The address of this service.' },
  { variable: 'MAIL_POLLER_CLIENT_ID', meaning: 'Names the Client. You can look it up later.' },
  { variable: 'MAIL_POLLER_CLIENT_SECRET', meaning: 'Shown once, right after you create the Client.' },
]
</script>

<template>
  <DashboardPage
    title="Create Client"
    :parent="{ label: 'All Clients', to: '/clients' }"
  >
    <div class="grid items-start gap-x-10 gap-y-8 lg:grid-cols-[minmax(0,36rem)_minmax(0,23rem)]">
      <ClientForm
        submit-label="Create Client"
        :initial-fields="initialFields"
        :save="createClient"
      />
      <section
        aria-labelledby="handed-over"
        class="dark pitch space-y-4 rounded-2xl bg-pitch-900 p-5 lg:sticky lg:top-6"
      >
        <h2
          id="handed-over"
          class="wide text-lg leading-tight"
        >
          What you hand over
        </h2>
        <dl class="space-y-3 text-sm">
          <div
            v-for="{ variable, meaning } in handedOver"
            :key="variable"
          >
            <dt class="font-mono text-xs font-semibold wrap-anywhere">
              {{ variable }}
            </dt>
            <dd class="text-muted">
              {{ meaning }}
            </dd>
          </div>
        </dl>
      </section>
    </div>
    <ClientCredentialsDialog v-model="issuedClient" />
  </DashboardPage>
</template>
