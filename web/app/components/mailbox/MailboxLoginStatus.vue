<script setup lang="ts">
defineProps<{ status: Mailbox['loginStatus'] }>()

const looks = {
  ok: { label: 'Login works', tone: 'worked' },
  rejected: { label: 'Login rejected', tone: 'failed' },
  unknown: { label: 'Login not checked', tone: 'unknown' },
} satisfies Record<Mailbox['loginStatus'], { label: string, tone: StatusTone }>
</script>

<template>
  <div>
    <p
      class="flex gap-1.5 font-semibold"
      :class="{ 'text-error': status === 'rejected', 'text-worked': status === 'ok' }"
    >
      <StatusMark :tone="looks[status].tone" />
      {{ looks[status].label }}
    </p>
    <p
      v-if="status === 'rejected'"
      class="mt-1 max-w-sm text-xs"
    >
      Clients can't read this Mailbox until you enter a new password or a connection test succeeds.
    </p>
  </div>
</template>
