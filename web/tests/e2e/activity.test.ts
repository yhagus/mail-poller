import { expect, test } from './fixtures'

test('an administrator finds an entry in the Activity log', async ({ page, signIn }) => {
  await page.request.post('/api/v1/admin/session', { data: { password: 'not the password' } })
  await signIn()
  await page.goto('/')
  await page.getByRole('link', { name: 'Activity log' }).click()
  const entries = page.getByRole('row').filter({ hasText: 'sign_in' })
  await expect(entries).toHaveCount(2)

  await page.getByLabel('Action').fill('sign_in')
  await page.getByLabel('Outcome').fill('unauthorized')
  await page.getByRole('button', { name: 'Apply filters' }).click()
  await expect(entries).toHaveCount(1)
  await expect(entries).toContainText('unauthorized')

  await page.reload()
  await expect(entries).toHaveCount(1)
  await expect(page.getByLabel('Outcome')).toHaveValue('unauthorized')
})
