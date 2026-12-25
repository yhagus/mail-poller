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
  <DashboardPage
    :title="mailboxName"
    :parent="{ label: 'All Mailboxes', to: '/mailboxes' }"
    is-filling
  >
    <template #refresh>
      <RefreshButton
        :is-loading="isRefreshing"
        @refresh="handleRefresh"
      />
    </template>
    <template #actions>
      <UButton
        :to="{ path: '/activity', query: { action: 'poll', mailbox: mailboxName } }"
        color="neutral"
        variant="ghost"
        icon="i-lucide-scroll-text"
        class="max-sm:-ms-2.5"
      >
        Its Polls
      </UButton>
      <UButton
        :to="mailboxSettingsPath(mailboxName)"
        color="neutral"
        variant="ghost"
        icon="i-lucide-settings-2"
      >
        Settings
      </UButton>
    </template>

    <div class="flex min-h-0 flex-1 flex-col xl:flex-row">
      <!-- Folders, list and Message are side by side on a wide screen. Without room for the
           folders they become a menu, and a phone shows either the list or the open Message. -->
      <MailboxFolders
        :mailbox-name="mailboxName"
        :selected="view.folder"
        class="shrink-0 border-default bg-default max-xl:border-b xl:border-e px-4 py-3 sm:px-6 xl:w-56 xl:overflow-y-auto xl:px-3 xl:py-4"
        :class="{ 'max-lg:hidden': view.messageId }"
      />
      <div class="flex min-h-0 min-w-0 flex-1">
        <section
          aria-label="Messages"
          class="overflow-y-auto border-default lg:border-e max-lg:min-w-0 max-lg:flex-1 lg:w-88 lg:shrink-0 2xl:w-104"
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
          class="min-w-0 flex-1 overflow-y-auto bg-default p-4 sm:p-6 lg:px-9"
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
          <EmptyNote
            v-else
            title="No Message is open"
            description="Open one to see its text, OTP and links."
          />
        </section>
      </div>
    </div>
  </DashboardPage>
</template>
