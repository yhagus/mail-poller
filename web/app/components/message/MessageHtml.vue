<script setup lang="ts">
const props = defineProps<{ html: string }>()

const isolatedHtml = computed(() => isolateHtml(props.html))
</script>

<template>
  <div class="space-y-2">
    <p class="text-xs text-muted">
      Remote images aren't shown, because loading them would tell the sender that the Message was opened. Links don't
      open here: copy them from the list above.
    </p>
    <!-- An attacker may have written this HTML. The empty sandbox gives it no scripts, forms, popups or access to
         this page. Never add permissions to it, and never show the HTML outside this frame. -->
    <iframe
      sandbox=""
      :srcdoc="isolatedHtml"
      title="HTML of the Message"
      class="h-[70svh] w-full rounded-md border border-default bg-white"
    />
  </div>
</template>
