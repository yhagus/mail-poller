<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

defineProps<{ client: ManagedClient }>()

const emit = defineEmits<{
  choose: [change: ClientChange]
}>()

const menuButton = useTemplateRef('menuButton')
let chosen: ClientChange | null = null

const items: DropdownMenuItem[][] = [
  [
    { label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => { chosen = 'edit' } },
    { label: 'Replace secret', icon: 'i-lucide-rotate-ccw-key', onSelect: () => { chosen = 'replaceSecret' } },
  ],
  [
    { label: 'Revoke', icon: 'i-lucide-ban', color: 'error', onSelect: () => { chosen = 'revoke' } },
  ],
]

/**
 * A dialog returns the focus to what had it when the dialog opened. So the choice is told
 * only now that the menu is closed, and after the focus is back on the button.
 */
function handleMenuClosed(event: Event): void {
  if (!chosen) return
  event.preventDefault() // The menu would move the focus too late.
  menuButton.value?.$el.focus()
  emit('choose', chosen)
  chosen = null
}
</script>

<template>
  <UDropdownMenu
    :items="items"
    :content="{ align: 'end', onCloseAutoFocus: handleMenuClosed }"
  >
    <UButton
      ref="menuButton"
      color="neutral"
      variant="ghost"
      icon="i-lucide-ellipsis-vertical"
      :aria-label="`Actions for ${nameClient(client)}`"
    />
  </UDropdownMenu>
</template>
