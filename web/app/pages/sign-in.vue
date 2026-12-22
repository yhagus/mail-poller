<script setup lang="ts">
definePageMeta({ layout: false })
useHead({ title: 'Sign in' })

const route = useRoute()
const session = useSession()

const password = ref('')
const passwordInput = useTemplateRef('passwordInput')

const { submit, isSubmitting, formError } = useFormSubmit(['password'], async () => {
  await session.signIn(password.value)
  await navigateTo(readReturnPath(route.query.return), { replace: true })
})

async function handleSubmit() {
  const isSignedIn = await submit()
  if (!isSignedIn) passwordInput.value?.inputRef?.select()
}
</script>

<template>
  <main class="grid min-h-svh place-items-center p-4">
    <UCard class="w-full max-w-sm">
      <template #header>
        <h1 class="text-lg font-semibold text-highlighted">
          Sign in to Mail Poller
        </h1>
      </template>

      <form
        class="space-y-4"
        @submit.prevent="handleSubmit"
      >
        <UAlert
          v-if="formError.general"
          role="alert"
          color="error"
          variant="subtle"
          icon="i-lucide-circle-alert"
          :title="formError.general"
        />
        <UFormField
          label="Administrator password"
          :error="formError.byField.password"
        >
          <UInput
            ref="passwordInput"
            v-model="password"
            type="password"
            autocomplete="current-password"
            autofocus
            required
            class="w-full"
          />
        </UFormField>
        <UButton
          type="submit"
          block
          :loading="isSubmitting"
        >
          Sign in
        </UButton>
      </form>
    </UCard>
  </main>
</template>
