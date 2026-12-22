<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

/**
 * The menu at the end of a table's row. It is a menu and not buttons, because a phone has no
 * room for labels on buttons, and icons alone don't tell "Remove" from "Revoke". It is also
 * one stop for the Tab key per row instead of one per action.
 */
const props = defineProps<{
  /** What the actions are for, such as the name of a Mailbox. */
  target: string
  actions: RowAction[]
}>()

const menuButton = useTemplateRef('menuButton')
let chosen: RowAction | null = null

const items = computed(() => [
  props.actions.filter(action => !action.isDestructive).map(toMenuItem),
  props.actions.filter(action => action.isDestructive).map(toMenuItem),
])

function toMenuItem(action: RowAction): DropdownMenuItem {
  return {
    label: action.label,
    icon: action.icon,
    color: action.isDestructive ? 'error' : undefined,
    onSelect: () => { chosen = action },
  }
}

/**
 * A dialog returns the focus to what had it when the dialog opened. So the action runs
 * only now that the menu is closed, and after the focus is back on the button.
 */
function handleMenuClosed(event: Event): void {
  if (!chosen) return
  event.preventDefault() // The menu would move the focus too late.
  menuButton.value?.$el.focus()
  chosen.run()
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
      :aria-label="`Actions for ${target}`"
    />
  </UDropdownMenu>
</template>
