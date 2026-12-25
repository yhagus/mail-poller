import { expect, testWithImapServer as test } from './fixtures'

test('an administrator adds a Mailbox whose connection was tested first', async ({ page, signIn, imapServer }) => {
  await signIn()
  await page.goto('/')
  await page.getByRole('link', { name: 'Add Mailbox' }).click()
  await page.getByLabel('Name', { exact: true }).fill('sign-up 100%?') // It has to be encoded in URLs.
  await page.getByLabel('Host').fill(imapServer.host)
  await page.getByLabel('Port', { exact: true }).fill(String(imapServer.starttlsPort))
  await page.getByRole('radio', { name: /^STARTTLS/ }).check()
  await page.getByLabel('Username').fill(imapServer.username)

  await page.getByLabel('Password').fill('not the password')
  await page.getByRole('button', { name: 'Test connection' }).click()
  await expect(page.getByRole('alert')).toContainText('The mail server rejected the login')

  await page.getByLabel('Password').fill(imapServer.password)
  await expect(page.getByRole('alert')).toBeHidden()
  await page.getByRole('button', { name: 'Test connection' }).click()
  await expect(page.getByText('The connection works')).toBeVisible()

  await page.getByRole('button', { name: 'Add Mailbox' }).click()
  const mailbox = page.getByRole('row').filter({ hasText: 'sign-up 100%?' })
  await expect(mailbox).toContainText('Login not checked')

  await mailbox.getByRole('button', { name: 'Actions for' }).click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  await page.getByRole('button', { name: 'Test connection' }).click()
  await expect(page.getByText('The connection works')).toBeVisible()
  await page.getByRole('link', { name: 'Cancel' }).click()
  await page.getByRole('link', { name: 'All Mailboxes' }).click()
  await expect(mailbox).toContainText('Login works')
})
