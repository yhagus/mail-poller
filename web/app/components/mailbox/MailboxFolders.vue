<script setup lang="ts">
const props = defineProps<{
  mailboxName: string
  /** The name of the folder whose Messages are shown. */
  selected: string
}>()

const url = folderListUrl(props.mailboxName)
const { data: list, status, error, refresh } = useApiFetch<FolderList>(url, { key: url })
const folders = computed(() => list.value?.folders.map(({ name }) => ({ name, label: revealDirectionMarks(name) })) ?? [])

function openFolder(name: string) {
  return navigateTo(mailboxLocation(props.mailboxName, { folder: name }))
}
</script>

<template>
  <div>
    <UAlert
      v-if="error"
      role="alert"
      color="error"
      variant="subtle"
      title="The folders couldn't be loaded"
      :description="readApiError(error).message"
      :actions="[{
        label: 'Try again',
        color: 'neutral',
        variant: 'outline',
        loading: status === 'pending',
        onClick: () => refresh(),
      }]"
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
              :class="name === selected ? 'bg-elevated font-medium text-highlighted' : 'text-muted hover:bg-elevated/50'"
            >
              <span class="line-clamp-3">{{ label }}</span>
            </ULink>
          </li>
        </ul>
      </nav>
    </template>
  </div>
</template>
