import { expect, type Locator } from '@playwright/test'

// Measure before any automatic scrolling: a trial click alone can scroll an
// overflow:hidden ancestor and conceal a horizontal clipping regression.
export async function expectControlsFit(scope: Locator, label: string) {
  const selector = 'button, a[href], input:not([type="hidden"]), select, textarea, audio[controls]'
  const result = await scope.evaluate((root, selector) => {
    const controls = Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(el => {
      const rect = el.getBoundingClientRect()
      return rect.width > 0 && rect.height > 0 && getComputedStyle(el).visibility === 'visible'
    })
    const failures: string[] = []
    const tolerance = 1
    for (const el of controls) {
      const rect = el.getBoundingClientRect()
      const name = el.getAttribute('aria-label') || el.textContent?.trim().slice(0, 100) || el.tagName
      if (rect.left < -tolerance || rect.right > document.documentElement.clientWidth + tolerance) {
        failures.push(name + ': outside viewport')
      }
      for (let parent = el.parentElement; parent; parent = parent.parentElement) {
        if (!['hidden', 'clip', 'auto', 'scroll'].includes(getComputedStyle(parent).overflowX)) continue
        const bounds = parent.getBoundingClientRect()
        const left = bounds.left + parent.clientLeft
        if (rect.left < left - tolerance || rect.right > left + parent.clientWidth + tolerance) {
          failures.push(name + ': clipped by ' + parent.tagName + '.' + parent.className)
        }
      }
    }
    return { count: controls.length, failures }
  }, selector)
  expect(result.count, label + ': controls present').toBeGreaterThan(0)
  expect(result.failures, label + ': horizontal clipping').toEqual([])
}

export async function expectActionReachable(action: Locator) {
  await expect(action).toBeVisible()
  await expect(action).toBeEnabled()
  // Playwright checks stability, visibility and hit testing without mutation.
  await action.click({ trial: true })
}
