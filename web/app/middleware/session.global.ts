/** Lets nobody past the sign-in page without a session. */
export default defineNuxtRouteMiddleware(async (to) => {
  let isSignedIn: boolean
  try {
    isSignedIn = await useSession().check()
  }
  catch (error) {
    return abortNavigation(createError({ message: readApiError(error).message, fatal: true }))
  }

  if (to.path === signInPath) {
    return isSignedIn ? navigateTo(readReturnPath(to.query.return), { replace: true }) : undefined
  }
  return isSignedIn ? undefined : navigateTo(signInLocation(to.fullPath), { replace: true })
})
