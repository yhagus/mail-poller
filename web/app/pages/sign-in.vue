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
  <main class="grid min-h-svh place-items-center bg-ground px-5 py-10">
    <div class="sheet w-full max-w-md space-y-7 p-6 sm:p-10">
      <UIcon
        name="i-lucide-mail"
        class="size-10 text-primary"
      />
      <h1 class="wide text-2xl text-highlighted sm:text-3xl">
        Sign in to Mail Poller
      </h1>

      <form
        class="space-y-5"
        @submit.prevent="handleSubmit"
      >
        <FormFailure
          v-if="formError.general"
          :message="formError.general"
        />
        <UFormField
          label="Administrator password"
          :error="formError.byField.password"
        >
          <UInput
            ref="passwordInput"
            v-model="password"
            type="password"
            size="xl"
            autocomplete="current-password"
            autofocus
            required
            class="w-full"
          />
        </UFormField>
        <UButton
          type="submit"
          block
          size="xl"
          :loading="isSubmitting"
        >
          Sign in
        </UButton>
      </form>
    </div>
  </main>
</template>
