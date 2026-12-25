<script setup lang="ts">
const route = useRoute()
const mailboxName = String(route.params.name)

useHead({ title: `Settings of ${mailboxName}` })

const { $api } = useNuxtApp()
const toast = useToast()

const { data: list, status, error, refresh } = useMailboxList()

// The form keeps what it started with. A connection test loads the list again, and that must
// not change the form.
const mailbox = shallowRef<Mailbox | null>(null)
watch(list, (loaded) => {
  mailbox.value ??= loaded?.mailboxes.find(({ name }) => name === mailboxName) ?? null
}, { immediate: true })

async function handleSaved(name: string) {
  toast.add({ title: `${name} was saved`, icon: 'i-lucide-check', color: 'success' })
  await navigateTo(mailboxPath(name))
}

const parent = computed(() => mailbox.value
  ? { label: `Back to ${mailboxName}`, to: mailboxPath(mailboxName) }
  : { label: 'All Mailboxes', to: '/mailboxes' },
)

const isRemovalOpen = ref(false)

async function removeMailbox() {
  await $api(mailboxPath(mailboxName), { method: 'DELETE' })
  await navigateTo('/mailboxes')
}
</script>

<template>
  <DashboardPage
    :title="`Settings of ${mailboxName}`"
    :parent="parent"
  >
    <template v-if="mailbox">
      <MailboxForm
        :mailbox="mailbox"
        @saved="handleSaved"
      />
      <DangerZone
        title="Remove this Mailbox"
        description="Clients lose access to it, and the service deletes its settings and password. The mail server keeps its Messages."
      >
        <UButton
          color="error"
          variant="outline"
          size="lg"
          icon="i-lucide-trash-2"
          @click="isRemovalOpen = true"
        >
          Remove Mailbox
        </UButton>
      </DangerZone>
      <MailboxRemovalDialog
        v-model:open="isRemovalOpen"
        :mailbox-name="mailboxName"
        :action="removeMailbox"
      />
    </template>
    <LoadFailure
      v-else-if="error"
      title="The Mailbox couldn't be loaded"
      :description="readApiError(error).message"
      :is-retrying="status === 'pending'"
      @retry="refresh()"
    />
    <LoadFailure
      v-else-if="list"
      :title="`There is no Mailbox called &quot;${mailboxName}&quot;`"
      description="It may have been renamed or removed."
      :can-retry="false"
      :is-retrying="false"
      :other-actions="[{ label: 'Go to Mailboxes', to: '/mailboxes' }]"
    />
    <LoadingNote v-else>
      Loading the settings
    </LoadingNote>
  </DashboardPage>
</template>
