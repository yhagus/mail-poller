<script setup lang="ts">
defineProps<{ otp: Otp }>()
</script>

<template>
  <section
    v-if="otp.status === 'none'"
    class="flex gap-3 text-sm"
  >
    <h3 class="font-semibold text-highlighted">
      OTP
    </h3>
    <p class="text-muted">
      No OTP was found.
    </p>
  </section>
  <section
    v-else
    class="dark pitch space-y-1 rounded-2xl bg-pitch-900 p-5"
  >
    <h3 class="text-sm font-semibold">
      OTP
    </h3>
    <div
      v-if="otp.status === 'found'"
      class="flex flex-wrap items-center justify-between gap-3"
    >
      <code class="wide font-sans text-5xl leading-none tabular-nums select-all wrap-anywhere">{{ otp.value }}</code>
      <CopyButton
        :value="otp.value"
        name="OTP"
      />
    </div>
    <template v-else>
      <p class="text-sm">
        Several codes in this Message could be the OTP, so none was chosen. A Poll with an OTP pattern can pick the right one.
      </p>
      <ul class="pt-1">
        <li
          v-for="candidate in otp.candidates"
          :key="candidate"
          class="flex items-center justify-between gap-3 py-2"
        >
          <span class="flex min-w-0 items-center gap-3">
            <StatusMark tone="unmatched" />
            <code class="wide font-sans text-2xl leading-none tabular-nums select-all wrap-anywhere">{{ candidate }}</code>
          </span>
          <CopyButton
            :value="candidate"
            :name="`OTP ${candidate}`"
          />
        </li>
      </ul>
    </template>
  </section>
</template>
