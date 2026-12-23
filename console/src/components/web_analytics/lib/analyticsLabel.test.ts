import { expect, it } from 'vitest'
import { countryName } from './isoCountries'
import { getDimensionLabel } from './dimensions'
import { sourceFieldOptions } from './filterCatalog'
import { i18n } from '@lingui/core'

it('resolves labels after the console changes language', () => {
  i18n.loadAndActivate({
    locale: 'fr',
    messages: { 'Landing Page': 'Page d’entrée', 'Current Path': 'Chemin actuel' }
  })
  expect(countryName('DEU')).toBe('Allemagne')
  expect(getDimensionLabel('landing_page')).toBe('Page d’entrée')
  expect(
    sourceFieldOptions()
      .flatMap((g) => g.options)
      .find((o) => o.value === 'path')?.label
  ).toBe('Chemin actuel')
  i18n.loadAndActivate({ locale: 'ja', messages: { 'Geographic region': '地域' } })
  expect(countryName('DE')).toBe('ドイツ')
  expect(countryName('unknown')).toBe('unknown')
  expect(getDimensionLabel('region')).toBe('地域')
  expect(getDimensionLabel('custom_1', { custom_1: 'Plan' })).toBe('Plan')
})
