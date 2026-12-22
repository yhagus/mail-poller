import { expect, test } from './fixtures'

test('an administrator creates a Client and sees its secret only once', async ({ page, request, signIn }) => {
  await signIn()
  const mailbox = {
    name: 'orders',
    host: 'mail.example.com',
    port: 993,
    tlsMode: 'implicit',
    username: 'orders@example.com',
    password: 'not a real password',
  }
  expect((await page.request.post('/api/v1/admin/mailboxes', { data: mailbox })).status()).toBe(201)

  await page.goto('/clients')
  await page.getByRole('button', { name: 'Create Client' }).click()
  const form = page.getByRole('dialog', { name: 'Create Client' })
  await form.getByLabel('Name').fill('Checkout tests')
  await form.getByLabel('Mailboxes').click()
  await page.getByRole('option', { name: 'orders' }).click()
  await form.getByRole('button', { name: 'Create Client' }).click()

  const credentials = page.getByRole('dialog', { name: 'Credentials of Checkout tests' })
  const clientId = await credentials.locator('code').first().innerText()
  const secret = await credentials.locator('code').last().innerText()
  const allowed = await request.get('/api/v1/mailboxes', {
    headers: { Authorization: `Basic ${Buffer.from(`${clientId}:${secret}`).toString('base64')}` },
  })
  expect(await allowed.json()).toEqual({ mailboxes: [{ name: 'orders' }] })

  // The secret can't be shown again, so nothing but the button closes the dialog.
  await page.keyboard.press('Escape')
  await page.mouse.click(5, 5)
  await expect(credentials).toBeVisible()
  await credentials.getByRole('button', { name: 'Done' }).click()
  await expect(credentials).toBeHidden()

  const row = page.getByRole('row').filter({ hasText: clientId })
  await expect(row).toContainText('orders')
  expect(await page.content()).not.toContain(secret)
  await page.reload()
  await expect(row).toContainText('orders')
  expect(await page.content()).not.toContain(secret)

  const kept = await page.context().storageState({ indexedDB: true })
  const keptForTab = await page.evaluate(() => JSON.stringify({ ...sessionStorage, state: history.state }))
  expect(JSON.stringify(kept) + keptForTab + page.url()).not.toContain(secret)
})
