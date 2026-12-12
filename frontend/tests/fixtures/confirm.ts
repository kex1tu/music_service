import { expect, type Page } from '@playwright/test'

export async function settleConfirmation(page: Page, accepted = true) {
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  const actions = dialog.locator('.ui-confirm-actions')
  const buttons = actions.getByRole('button')
  await (accepted ? buttons.last() : buttons.first()).click()
  await expect(dialog).toBeHidden()
}
