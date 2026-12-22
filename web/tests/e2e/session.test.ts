import { expect, test } from './fixtures'

test('signing in returns to the page that was open', async ({ page, service }) => {
  await page.goto('/activity?outcome=ok')
  await expect(page.getByRole('heading', { name: 'Sign in to Mail Poller' })).toBeVisible()

  await page.getByLabel('Administrator password').fill('not the password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('The password is wrong.')).toBeVisible()

  await page.getByLabel('Administrator password').fill(service.adminPassword)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Activity log' })).toBeVisible()
  await expect(page).toHaveURL('/activity?outcome=ok')
})

test('a session that ends while a page is open leads back to that page', async ({ page, service, signIn }) => {
  await signIn()
  await page.goto('/activity')
  await expect(page.getByRole('cell', { name: 'sign_in' })).toBeVisible()
  await page.context().clearCookies()

  await page.getByLabel('Outcome').fill('unauthorized')
  await page.getByRole('button', { name: 'Apply filters' }).click()

  await page.getByLabel('Administrator password').fill(service.adminPassword)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL('/activity?outcome=unauthorized')
})

test('signing out ends the session', async ({ page, signIn }) => {
  await signIn()
  await page.goto('/clients')
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { name: 'Sign in to Mail Poller' })).toBeVisible()

  await page.goto('/clients')
  await expect(page.getByRole('heading', { name: 'Sign in to Mail Poller' })).toBeVisible()
})
