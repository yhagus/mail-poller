<script setup lang="ts">
const route = useRoute()
const mailboxName = String(route.params.name)

useHead({ title: mailboxName })

// The address holds what the page shows, so a reload or the back button works.
const view = computed(() => readMailboxView(route.query))

/** Loads the folder's newest Messages, with the Message `openMessageId` open, or none. */
async function showNewest(openMessageId: string) {
  const isShowingNewest = view.value.cursor === ''
  await navigateTo(mailboxLocation(mailboxName, { folder: view.value.folder, messageId: openMessageId }))
  // Otherwise the new address already loads another page of the list.
  if (isShowingNewest) await refreshNuxtData(messagePageUrl(mailboxName, view.value))
}

const isRefreshing = ref(false)

async function handleRefresh() {
  isRefreshing.value = true
  try {
    await Promise.all([
      showNewest(view.value.messageId),
      refreshNuxtData(folderListUrl(mailboxName)),
    ])
  }
  finally {
    isRefreshing.value = false
  }
}
</script>

<template>
  <UDashboardPanel
    id="mailbox"
    :ui="{ body: 'gap-0 overflow-hidden p-0 sm:gap-0 sm:p-0 xl:flex-row' }"
  >
    <template #header>
      <UDashboardNavbar :title="mailboxName">
        <template #leading>
          <UButton
            to="/mailboxes"
            color="neutral"
            variant="ghost"
            icon="i-lucide-arrow-left"
            aria-label="All Mailboxes"
          />
        </template>
        <template #right>
          <UButton
            color="neutral"
            variant="ghost"
            icon="i-lucide-refresh-cw"
            aria-label="Refresh"
            :loading="isRefreshing"
            @click="handleRefresh"
          >
            <span class="max-sm:hidden">Refresh</span>
          </UButton>
        </template>
      </UDashboardNavbar>
    </template>

    <template #body>
      <!-- Folders, list and Message are side by side on a wide screen. Without room for the
           folders they become a menu, and a phone shows either the list or the open Message. -->
      <MailboxFolders
        :mailbox-name="mailboxName"
        :selected="view.folder"
        class="shrink-0 border-b border-default px-4 py-3 xl:w-60 xl:overflow-y-auto xl:border-e xl:border-b-0 xl:px-3"
        :class="{ 'max-lg:hidden': view.messageId }"
      />
      <div class="flex min-h-0 min-w-0 flex-1">
        <section
          aria-label="Messages"
          class="overflow-y-auto border-default max-lg:min-w-0 max-lg:flex-1 lg:w-80 lg:shrink-0 lg:border-e 2xl:w-96"
          :class="{ 'max-lg:hidden': view.messageId }"
        >
          <MessageList
            :key="messagePageUrl(mailboxName, view)"
            :mailbox-name="mailboxName"
            :view="view"
            @start-over="showNewest('')"
          />
        </section>
        <section
          aria-label="Open Message"
          class="min-w-0 flex-1 overflow-y-auto p-4 sm:p-6"
          :class="{ 'max-lg:hidden': !view.messageId }"
        >
          <template v-if="view.messageId">
            <UButton
              :to="mailboxLocation(mailboxName, { ...view, messageId: '' })"
              color="neutral"
              variant="ghost"
              icon="i-lucide-arrow-left"
              class="mb-4 lg:hidden"
            >
              Back to the list
            </UButton>
            <MessageView
              :key="messageUrl(mailboxName, view)"
              :mailbox-name="mailboxName"
              :view="view"
              @start-over="showNewest('')"
            />
          </template>
          <UEmpty
            v-else
            variant="naked"
            icon="i-lucide-mail-open"
            title="No Message is open"
            description="Open one to see its text, OTP and links."
          />
        </section>
      </div>
    </template>
  </UDashboardPanel>
</template>
