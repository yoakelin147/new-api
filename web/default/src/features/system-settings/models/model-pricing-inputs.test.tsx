import { createInstance } from 'i18next'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { renderToStaticMarkup } from 'react-dom/server'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { PriceInput, PricingCurrencySwitch } from './model-pricing-inputs'
import { PricingCurrencyContext } from './pricing-currency'

test('each visual price has a single input in the selected unit, without writing the USD value', async () => {
  const i18n = createInstance()
  await i18n.use(initReactI18next).init({
    lng: 'en',
    resources: { en: { translation: {} } },
  })
  const render = (exchangeRate?: number, cnyRate?: number) =>
    renderToStaticMarkup(
      <I18nextProvider i18n={i18n}>
        <PricingCurrencyContext
          value={{ exchangeRate, cnyRate, setUnit: () => assert.fail() }}
        >
          <PricingCurrencySwitch />
          <PriceInput
            label='Cache read price'
            value={0.3}
            onChange={() => assert.fail()}
          />
        </PricingCurrencyContext>
      </I18nextProvider>
    )
  const yuan = render(7.2, 7.2)
  const dollar = render(7.2)
  const usdOnly = render()
  for (const html of [yuan, dollar, usdOnly]) {
    assert.equal(html.match(/<input\b/g)?.length, 1)
  }
  assert.match(yuan, /aria-label="Cache read price \(CNY\)"/)
  assert.match(yuan, /value="2\.16"/)
  for (const html of [dollar, usdOnly]) {
    assert.match(html, /aria-label="Cache read price \(USD\)"/)
    assert.match(html, /value="0\.3"/)
  }
  assert.match(yuan, /1 USD = 7\.2 CNY/)
  assert.match(dollar, /1 USD = 7\.2 CNY/)
  assert.doesNotMatch(usdOnly, /CNY/)
})
