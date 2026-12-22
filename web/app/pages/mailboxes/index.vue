<script setup lang="ts">
useHead({ title: 'Mailboxes' })

const { $api } = useNuxtApp()

const { data: list, status, error, refresh } = useMailboxList()
const isLoading = computed(() => status.value === 'pending')
const isEmpty = computed(() => list.value?.mailboxes.length === 0)

const isFormOpen = ref(false)
const editedMailbox = shallowRef<Mailbox | null>(null)

/** Opens the form to edit `mailbox`, or to add one. */
function openForm(mailbox: Mailbox | null) {
  editedMailbox.value = mailbox
  isFormOpen.value = true
}

const isRemovalOpen = ref(false)
const nameToRemove = ref('')

function askToRemove(mailbox: Mailbox) {
  nameToRemove.value = mailbox.name
  isRemovalOpen.value = true
}

async function removeMailbox() {
  await $api(mailboxPath(nameToRemove.value), { method: 'DELETE' })
  refresh()
}
</script>

<template>
  <UDashboardPanel id="mailboxes">
    <template #header>
      <UDashboardNavbar title="Mailboxes">
        <template #right>
          <UButton
            color="neutral"
            variant="ghost"
            icon="i-lucide-refresh-cw"
            aria-label="Refresh"
            :loading="isLoading"
            @click="refresh()"
          >
            <span class="max-sm:hidden">Refresh</span>
          </UButton>
          <UButton
            icon="i-lucide-plus"
            @click="openForm(null)"
          >
            Add Mailbox
          </UButton>
        </template>
      </UDashboardNavbar>
    </template>

    <template #body>
      <UAlert
        v-if="error"
        role="alert"
        color="error"
        variant="subtle"
        icon="i-lucide-circle-alert"
        title="The Mailboxes couldn't be loaded"
        :description="readApiError(error).message"
        :actions="[{ label: 'Try again', color: 'neutral', variant: 'outline', onClick: () => refresh() }]"
      />
      <UEmpty
        v-else-if="isEmpty"
        icon="i-lucide-mailbox"
        title="No Mailboxes yet"
        description="Add the Mailbox that receives your application's emails. Clients can then Poll it."
      />
      <MailboxTable
        v-else
        :mailboxes="list?.mailboxes ?? []"
        :is-loading="isLoading"
        @edit="openForm"
        @remove="askToRemove"
      />

      <MailboxFormDialog
        v-model:open="isFormOpen"
        :mailbox="editedMailbox"
      />
      <ConfirmDialog
        v-model:open="isRemovalOpen"
        :title="`Remove ${nameToRemove}?`"
        description="Clients lose access to it, and the service deletes its settings and password. The mail server keeps its Messages."
        confirm-label="Remove Mailbox"
        :action="removeMailbox"
      />
    </template>
  </UDashboardPanel>
</template>
