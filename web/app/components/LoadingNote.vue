<template>
  <p
    role="status"
    class="flex items-center gap-2 text-sm text-muted"
  >
    <UIcon
      name="i-lucide-loader-circle"
      class="size-4 shrink-0 animate-spin"
    />
    <slot />
  </p>
</template>
