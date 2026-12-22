<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

const route = useRoute()
const session = useSession()
const toast = useToast()

const pages = computed<NavigationMenuItem[]>(() => [
  // The router doesn't count the page of one Mailbox as part of this one.
  { label: 'Mailboxes', icon: 'i-lucide-mailbox', to: '/mailboxes', active: route.path.startsWith('/mailboxes') },
  { label: 'Clients', icon: 'i-lucide-key-round', to: '/clients' },
  { label: 'Activity log', icon: 'i-lucide-scroll-text', to: '/activity' },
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
    <UDashboardSidebar>
      <template #header>
        <span class="font-semibold text-highlighted">Mail Poller</span>
      </template>

      <UNavigationMenu
        :items="pages"
        orientation="vertical"
        aria-label="Pages"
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
