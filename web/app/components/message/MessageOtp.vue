<script setup lang="ts">
defineProps<{ otp: Otp }>()
</script>

<template>
  <section class="space-y-2">
    <h3 class="text-sm font-medium text-highlighted">
      OTP
    </h3>
    <p
      v-if="otp.status === 'none'"
      class="text-sm text-muted"
    >
      No OTP was found.
    </p>
    <div
      v-else-if="otp.status === 'found'"
      class="flex items-center justify-between gap-3 rounded-md bg-elevated p-3"
    >
      <code class="text-2xl font-semibold tracking-wider text-highlighted select-all wrap-anywhere">{{ otp.value }}</code>
      <CopyButton
        :value="otp.value"
        name="OTP"
      />
    </div>
    <template v-else>
      <p class="text-sm">
        Several codes in this Message could be the OTP, so none was chosen. A Poll with an OTP pattern can pick the right one.
      </p>
      <ul class="divide-y divide-default rounded-md bg-elevated px-3">
        <li
          v-for="candidate in otp.candidates"
          :key="candidate"
          class="flex items-center justify-between gap-3 py-2"
        >
          <code class="text-lg font-semibold tracking-wider text-highlighted select-all wrap-anywhere">{{ candidate }}</code>
          <CopyButton
            :value="candidate"
            :name="`OTP ${candidate}`"
          />
        </li>
      </ul>
    </template>
  </section>
</template>
