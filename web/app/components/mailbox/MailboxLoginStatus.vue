<script setup lang="ts">
import type { BadgeProps } from '@nuxt/ui'

defineProps<{ status: Mailbox['loginStatus'] }>()

const badges = {
  ok: { label: 'Login works', icon: 'i-lucide-circle-check', color: 'neutral', variant: 'subtle' },
  rejected: { label: 'Login rejected', icon: 'i-lucide-circle-x', color: 'error', variant: 'solid' },
  unknown: { label: 'Login not checked', icon: 'i-lucide-circle-dashed', color: 'neutral', variant: 'subtle' },
} satisfies Record<Mailbox['loginStatus'], BadgeProps>
</script>

<template>
  <div>
    <UBadge
      v-bind="badges[status]"
      class="whitespace-nowrap"
    />
    <p
      v-if="status === 'rejected'"
      class="mt-1 max-w-sm text-xs text-default"
    >
      Clients can't read this Mailbox until you enter a new password or a connection test succeeds.
    </p>
  </div>
</template>
