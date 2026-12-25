<script setup lang="ts">
const props = defineProps<{
  mailboxName: string
  /** The name of the folder whose Messages are shown. */
  selected: string
}>()

const url = folderListUrl(props.mailboxName)
const { data: list, status, error, refresh } = useApiFetch<FolderList>(url, { key: url })
const folders = computed(() => list.value?.folders.map(({ name }) => ({ name, label: revealDirectionMarks(name) })) ?? [])

// Trying again doesn't help with these. The list of Messages is next to the folders and fails
// for the same reason, so it says what to do.
const wholeMailboxFailures = ['mailbox_login_rejected', 'mailbox_password_unreadable', 'mailbox_not_found']
const isWholeMailboxUnreadable = computed(() =>
  Boolean(error.value) && wholeMailboxFailures.includes(readApiError(error.value).code),
)

function openFolder(name: string) {
  return navigateTo(mailboxLocation(props.mailboxName, { folder: name }))
}
</script>

<template>
  <div>
    <p
      v-if="isWholeMailboxUnreadable"
      class="text-sm text-muted"
    >
      The folders couldn't be loaded.
    </p>
    <LoadFailure
      v-else-if="error"
      title="The folders couldn't be loaded"
      :description="readApiError(error).message"
      :is-retrying="status === 'pending'"
      @retry="refresh()"
    />
    <LoadingNote v-else-if="!list">
      Loading folders
    </LoadingNote>
    <template v-else>
      <!-- A narrow screen has no room for a list, and there can be dozens of folders. -->
      <USelectMenu
        :model-value="selected"
        :items="folders"
        value-key="name"
        :search-input="{ placeholder: 'Find a folder' }"
        :aria-label="`Folder: ${revealDirectionMarks(selected)}`"
        icon="i-lucide-folder"
        class="w-full xl:hidden"
        @update:model-value="openFolder"
      />
      <nav
        aria-label="Folders"
        class="max-xl:hidden"
      >
        <h2 class="mb-2 px-2.5 text-xs text-muted">
          Folders
        </h2>
        <ul class="space-y-0.5">
          <li
            v-for="{ name, label } in folders"
            :key="name"
          >
            <ULink
              raw
              :to="mailboxLocation(mailboxName, { folder: name })"
              :aria-current="name === selected ? 'page' : undefined"
              class="block rounded-md px-2.5 py-1.5 text-sm wrap-anywhere"
              :class="name === selected ? 'bg-primary font-semibold text-inverted' : 'text-default hover:bg-accented'"
            >
              <span class="line-clamp-3">{{ label }}</span>
            </ULink>
          </li>
        </ul>
      </nav>
    </template>
  </div>
</template>
