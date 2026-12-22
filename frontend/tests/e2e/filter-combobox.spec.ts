import { expect, test } from '@playwright/test'

test('filter combobox supports multi-select and single-select replacement', async ({ page }) => {
  await page.route('**/api/**', route => route.fulfill({ status: 503, json: { code: 'test_harness' } }))
  await page.goto('/')
  await page.evaluate(async () => {
    const { mountFilterComboboxHarness } = await import('/tests/fixtures/FilterComboboxHarness.ts')
    document.body.innerHTML = ''
    const host = document.createElement('div')
    host.id = 'combobox-harness'
    host.style.width = '280px'
    document.body.appendChild(host)
    mountFilterComboboxHarness(host, {
      multiple: true,
      options: [
        { label: 'Alpha', value: 'a' },
        { label: 'Beta', value: 'b' },
        { label: 'Gamma', value: 'c' },
      ],
    })
  })

  const multiple = page.getByRole('combobox', { name: 'Multiple', exact: true })
  await multiple.click()
  await page.getByRole('option', { name: 'Alpha', exact: true }).click()
  await expect(page.locator('#combobox-harness')).toHaveAttribute('data-value', '["a"]')
  await page.getByRole('option', { name: 'Beta', exact: true }).click()
  await expect(page.locator('#combobox-harness')).toHaveAttribute('data-value', '["a","b"]')
  await expect(page.getByRole('option', { name: 'Alpha', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('option', { name: 'Beta', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Escape')
  await expect(multiple).toHaveValue('Alpha, Beta')
  await multiple.click()
  await page.getByRole('option', { name: 'Alpha', exact: true }).click()
  await expect(page.locator('#combobox-harness')).toHaveAttribute('data-value', '["b"]')
  await page.keyboard.press('Escape')
  await expect(multiple).toHaveValue('Beta')
  await multiple.click()
  await page.getByRole('button', { name: /清除选择|Clear selection/ }).click()
  await expect(page.locator('#combobox-harness')).toHaveAttribute('data-value', '[]')
  await expect(multiple).toHaveValue('')
  await expect(page.getByRole('button', { name: /清除选择|Clear selection/ })).toHaveCount(0)

  await page.evaluate(async () => {
    const { mountFilterComboboxHarness } = await import('/tests/fixtures/FilterComboboxHarness.ts')
    document.body.innerHTML = ''
    const host = document.createElement('div')
    host.id = 'single-combobox-harness'
    host.style.width = '280px'
    document.body.appendChild(host)
    mountFilterComboboxHarness(host, {
      multiple: false,
      options: [
        { label: 'Alpha', value: 'a' },
        { label: 'Beta', value: 'b' },
      ],
    })
  })

  const single = page.getByRole('combobox', { name: 'Single', exact: true })
  await single.click()
  await page.getByRole('option', { name: 'Alpha', exact: true }).click()
  await expect(page.locator('#single-combobox-harness')).toHaveAttribute('data-value', '"a"')
  await single.click()
  await page.getByRole('option', { name: 'Beta', exact: true }).click()
  await expect(page.locator('#single-combobox-harness')).toHaveAttribute('data-value', '"b"')
  await expect(single).toHaveValue('Beta')
  await page.getByRole('button', { name: /清除选择|Clear selection/ }).click()
  await expect(page.locator('#single-combobox-harness')).toHaveAttribute('data-value', 'null')
  await expect(single).toHaveValue('')
})
