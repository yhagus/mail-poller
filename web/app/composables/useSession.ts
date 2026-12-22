const sessionUrl = '/api/v1/admin/session'

type Session = {
  /** Asks the API once. After that, a refused request tells when the session has ended. */
  check: () => Promise<boolean>
  signIn: (password: string) => Promise<void>
  signOut: () => Promise<void>
  /** Call it when the API refused a request because there is no session any more. */
  markEnded: () => void
}

/**
 * The administrator's session. It lives in a cookie that scripts can't read, so only the
 * API knows whether there is one.
 */
export function useSession(): Session {
  // `null` until the API was asked.
  const isSignedIn = useState<boolean | null>('is-signed-in', () => null)

  async function check(): Promise<boolean> {
    isSignedIn.value ??= await hasSession()
    return isSignedIn.value
  }

  async function signIn(password: string): Promise<void> {
    try {
      await $fetch(sessionUrl, { method: 'POST', body: { password } })
    }
    catch (thrown) {
      const error = readApiError(thrown)
      if (error.code !== 'unauthorized') throw error
      throw new ApiError({ code: error.code, message: error.message, details: { field: 'password' } })
    }
    isSignedIn.value = true
  }

  async function signOut(): Promise<void> {
    try {
      await $fetch(sessionUrl, { method: 'DELETE' })
    }
    catch (thrown) {
      const error = readApiError(thrown)
      if (error.code !== 'unauthorized') throw error // Otherwise the session had already ended.
    }
    isSignedIn.value = false
  }

  function markEnded(): void {
    isSignedIn.value = false
  }

  return { check, signIn, signOut, markEnded }
}

async function hasSession(): Promise<boolean> {
  try {
    await $fetch(sessionUrl)
    return true
  }
  catch (thrown) {
    const error = readApiError(thrown)
    if (error.code === 'unauthorized') return false
    throw error
  }
}
