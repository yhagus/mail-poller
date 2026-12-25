<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

const route = useRoute()
const session = useSession()
const toast = useToast()

// The router doesn't count pages such as the one of a single Mailbox as part of these.
const pages = computed<NavigationMenuItem[]>(() => [
  {
    label: 'Mailboxes',
    icon: 'i-lucide-mailbox',
    to: '/mailboxes',
    active: route.path.startsWith('/mailboxes') || route.path === addMailboxPath,
  },
  { label: 'Clients', icon: 'i-lucide-key-round', to: '/clients', active: route.path.startsWith('/clients') },
  { label: 'Activity log', icon: 'i-lucide-activity', to: '/activity' },
])

const isSigningOut = ref(false)

async function handleSignOut() {
  isSigningOut.value = true
  try {
    await session.signOut()
    await navigateTo(signInPath)
  }
  catch (error) {
    toast.add({
      color: 'error',
      icon: 'i-lucide-circle-alert',
      title: 'You are still signed in',
      description: readApiError(error).message,
    })
  }
  finally {
    isSigningOut.value = false
  }
}
</script>

<template>
  <UDashboardGroup storage="local">
    <UDashboardSidebar
      class="rail w-60 border-e border-default"
      :ui="{
        header: 'h-24 px-6',
        body: 'px-4 sm:px-4',
        footer: 'mx-4 border-t border-default py-5',
        content: 'rail divide-y-0',
      }"
    >
      <template #header>
        <span class="wide flex items-center gap-2.5 text-2xl text-primary">
          <UIcon
            name="i-lucide-mail"
            class="size-7"
          />
          Mail Poller
        </span>
      </template>

      <UNavigationMenu
        :items="pages"
        orientation="vertical"
        aria-label="Pages"
        :ui="{ link: 'gap-2.5 px-3 py-2.5 font-semibold text-sm before:rounded-lg' }"
      />

      <template #footer>
        <UButton
          color="neutral"
          variant="ghost"
          icon="i-lucide-log-out"
          class="flex-1"
          :loading="isSigningOut"
          @click="handleSignOut"
        >
          Sign out
        </UButton>
        <UColorModeButton />
      </template>
    </UDashboardSidebar>

    <!-- It can take the focus when what had it is gone (ConfirmDialog.vue). -->
    <main
      tabindex="-1"
      class="flex min-w-0 flex-1 outline-none"
    >
      <slot />
    </main>
  </UDashboardGroup>
</template>
