import { expect, test } from '@playwright/test'

const widths = [320, 360, 390, 412, 430, 480, 630, 768, 1024, 1440, 1920]
const labels = ['Загрузки', 'SoundCloud', 'Медиатека', 'Радар', 'Аудит']

test.beforeEach(async ({ page }) => {
  await page.route('**/api/auth/me', (route) => route.fulfill({ json: { authenticated: false, login: '' } }))
})

test('guest stays in each section and can choose when to open sign-in', async ({ page }) => {
  await page.goto('/downloads')
  const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
  for (const [path, label] of [
    ['/downloads', 'Загрузки'],
    ['/soundcloud', 'SoundCloud'],
    ['/library', 'Медиатека'],
    ['/radar', 'Радар'],
    ['/audit', 'Аудит'],
  ]) {
    await navigation.getByRole('link', { name: label }).click()
    await expect(page).toHaveURL(path)
    await expect(page.getByText(`Для раздела «${label}» требуется вход.`)).toBeVisible()
    await expect(page.getByRole('link', { name: 'Перейти ко входу' })).toBeVisible()
  }
})

for (const width of widths) {
  test(`navigation remains usable at ${width} CSS px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/downloads')
    const navigation = page.getByRole('navigation', { name: width < 768 ? 'Нижняя навигация' : 'Основная навигация' })
    await expect(navigation).toBeVisible()
    for (const label of labels) {
      await navigation.getByRole('link', { name: label }).click()
      await expect(page.getByRole('heading', { name: label })).toBeVisible()
      await expect(navigation.getByRole('link', { name: label })).toHaveAttribute('aria-current', 'page')
    }
    const overflow = await page.evaluate(() => {
      const documentWidth = document.documentElement.scrollWidth - document.documentElement.clientWidth
      const containers = ['.app-layout', '.main-shell', '.main-content', '.app-navigation--bottom', '.section-page', '.app-navigation--bottom .nav-link span']
        .flatMap((selector) => [...document.querySelectorAll(selector)])
        .filter((element): element is Element => element !== null && getComputedStyle(element).display !== 'none')
        .map((element) => ({ name: element.className, excess: element.scrollWidth - element.clientWidth }))
      const offscreen = [...document.querySelectorAll('a, button')]
        .filter((element) => getComputedStyle(element).display !== 'none')
        .filter((element) => { const rect = element.getBoundingClientRect(); return rect.width > 0 && (rect.left < -1 || rect.right > innerWidth + 1) })
        .map((element) => element.textContent?.trim() || element.getAttribute('aria-label'))
      return { documentWidth, containers, offscreen }
    })
    expect(overflow.documentWidth).toBeLessThanOrEqual(0)
    expect(overflow.containers.filter(({ excess }) => excess > 1)).toEqual([])
    expect(overflow.offscreen).toEqual([])
    await page.screenshot({ path: testInfo.outputPath(`navigation-${width}.png`), fullPage: true })
  })
}

test('branding is visible in expanded, collapsed and mobile navigation', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/downloads')
  await expect(page).toHaveTitle('Music Service')
  const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
  await expect(navigation.getByRole('img', { name: 'Music Service', exact: true })).toBeVisible()
  const logo = navigation.locator('.brand-logo')
  const symbol = navigation.locator('.brand-symbol')
  await expect(logo).toBeVisible()
  await expect.poll(() => logo.evaluate((image: HTMLImageElement) => image.complete && image.naturalWidth > 0)).toBe(true)
  await expect(symbol).toBeHidden()

  await navigation.getByRole('button', { name: 'Свернуть меню' }).click()
  await expect(logo).toBeHidden()
  await expect(symbol).toBeVisible()
  await expect.poll(() => symbol.evaluate((image: HTMLImageElement) => image.complete && image.naturalWidth > 0)).toBe(true)

  await page.setViewportSize({ width: 390, height: 844 })
  const mobile = page.getByRole('img', { name: 'Music Service', exact: true })
  await expect(mobile).toBeVisible()
  await expect.poll(() => mobile.evaluate((image: HTMLImageElement) => image.complete && image.naturalWidth > 0)).toBe(true)
  const favicon = await page.locator('link[rel="icon"]').getAttribute('href')
  expect(favicon).toBeTruthy()
  expect(await page.evaluate(async (href) => {
    const response = await fetch(href!)
    return response.ok && (await response.text()).includes('<svg')
  }, favicon)).toBe(true)
})

test('reduced motion removes transitions', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/downloads')
  const duration = await page.getByRole('navigation', { name: 'Основная навигация' }).getByRole('link', { name: 'Загрузки' }).evaluate((element) => getComputedStyle(element).transitionDuration)
  expect(duration).toBe('0s')
})

test('all sidebar sections remain reachable in a short landscape viewport', async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 320 })
  await page.goto('/downloads')
  const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
  await navigation.evaluate((element) => { element.scrollTop = element.scrollHeight })
  const auditBottom = await navigation.getByRole('link', { name: 'Аудит' }).evaluate((element) => element.getBoundingClientRect().bottom)
  expect(auditBottom).toBeLessThanOrEqual(320)
  await navigation.getByRole('link', { name: 'Аудит' }).click()
  await expect(page.getByRole('heading', { name: 'Аудит' })).toBeVisible()
  await expect(navigation.getByRole('link', { name: 'Аудит' })).toBeInViewport()
})

for (const width of [768, 1280, 1920]) {
  test(`sidebar icons retain their vertical positions at ${width} CSS px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/downloads')
    const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
    const layout = page.locator('.app-layout')
    await expect(navigation.getByRole('button', { name: 'Свернуть меню' })).toBeVisible()

    const geometry = () => navigation.evaluate((element) => {
      const rect = (selector: string) => {
        const { y, height } = element.querySelector(selector)!.getBoundingClientRect()
        return { y, height }
      }
      return {
        width: element.getBoundingClientRect().width,
        brand: rect('.brand'),
        symbol: rect('.brand-symbol'),
        toggle: rect('.sidebar-collapse'),
        toggleIcon: rect('.sidebar-collapse svg'),
        links: Array.from(element.querySelectorAll('.nav-link'), (link) => {
          const { y, height } = link.getBoundingClientRect()
          const icon = link.querySelector('svg')!.getBoundingClientRect()
          return { y, height, iconY: icon.y, iconHeight: icon.height }
        }),
      }
    })

    const expanded = await geometry()
    expect(expanded.width).toBe(212)
    expect(expanded.brand.height).toBe(38)
    expect(expanded.toggle.height).toBe(40)
    expect(expanded.links).toHaveLength(labels.length)
    expect(expanded.links.every((link) => link.height === 44)).toBe(true)

    await navigation.getByRole('button', { name: 'Свернуть меню' }).click()
    await expect(layout).toHaveClass(/is-sidebar-collapsed/)
    await expect.poll(geometry).toEqual({ ...expanded, width: 64 })

    await navigation.getByRole('button', { name: 'Развернуть меню' }).click()
    await expect(layout).not.toHaveClass(/is-sidebar-collapsed/)
    await expect.poll(geometry).toEqual(expanded)
  })
}

test('sidebar collapses to labeled icons and remembers the choice', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/downloads')
  const navigation = page.getByRole('navigation', { name: 'Основная навигация' })
  await navigation.getByRole('button', { name: 'Свернуть меню' }).click()
  await expect(page.locator('.app-layout')).toHaveClass(/is-sidebar-collapsed/)
  await page.screenshot({ path: testInfo.outputPath('sidebar-collapsed.png') })
  await navigation.getByRole('link', { name: 'Медиатека' }).click()
  await expect(page).toHaveURL('/library')
  await page.reload()
  await expect(page.locator('.app-layout')).toHaveClass(/is-sidebar-collapsed/)
  await navigation.getByRole('button', { name: 'Развернуть меню' }).click()
  await expect(page.locator('.app-layout')).not.toHaveClass(/is-sidebar-collapsed/)
})

for (const width of [390, 1280]) {
  test(`keyboard users can skip the navigation at ${width} CSS px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/downloads')
    const skipLink = page.getByRole('link', { name: 'К содержимому' })
    const main = page.getByRole('main')
    // Navigation completion alone does not guarantee that React has committed
    // the shell. Wait for the real keyboard target before sending the first Tab.
    await expect(skipLink).toBeAttached()
    await expect(page.getByRole('heading', { name: 'Загрузки', exact: true })).toBeVisible()
    await page.keyboard.press('Tab')
    await expect(skipLink).toBeFocused()
    await expect(skipLink).toBeInViewport()
    await page.keyboard.press('Enter')
    await expect(main).toHaveAttribute('id', 'main-content')
    await expect(main).toBeFocused()
  })
}
