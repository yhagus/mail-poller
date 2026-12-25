<script setup lang="ts">
useHead({ title: 'Add Mailbox' })

const toast = useToast()

async function handleSaved(name: string) {
  toast.add({ title: `${name} was added`, icon: 'i-lucide-check', color: 'success' })
  await navigateTo('/mailboxes')
}
</script>

<template>
  <DashboardPage
    title="Add Mailbox"
    :parent="{ label: 'All Mailboxes', to: '/mailboxes' }"
  >
    <MailboxForm
      :mailbox="null"
      @saved="handleSaved"
    />
  </DashboardPage>
</template>
