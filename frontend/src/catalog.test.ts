import { describe, expect, it } from 'vitest'
import { apiQuery, flatten, rupeesToPaise } from './catalog'

describe('rupeesToPaise', () => {
  it('converts without floating point', () => {
    expect(rupeesToPaise('499')).toBe(49900)
    expect(rupeesToPaise(' 499.9 ')).toBe(49990)
    expect(rupeesToPaise('1.15')).toBe(115)
  })
  it('refuses everything else', () => {
    for (const bad of ['', '-1', '1e3', '499.999', 'abc', '1,000']) expect(rupeesToPaise(bad)).toBeNull()
  })
})

describe('apiQuery', () => {
  const query = (page: string, cursor = '') => apiQuery(new URLSearchParams(page), cursor)

  it('sends only the filters that are set, with prices in paise', () => {
    expect(query('q=+&category=&min=&max=')).toBe('')
    expect(query('q=red+mug&min=10&max=20.5&in_stock=true', 'abc')).toBe(
      'q=red+mug&min_price_paise=1000&max_price_paise=2050&in_stock=true&cursor=abc',
    )
  })
  it('drops the relevance sort without a search text', () => {
    expect(query('sort=relevance')).toBe('')
    expect(query('sort=price_asc')).toBe('sort=price_asc')
  })
})

it('flattens the category tree in order', () => {
  const tree = [{ name: 'A', slug: 'a', children: [{ name: 'B', slug: 'b', children: [] }] }]
  expect(flatten(tree).map((c) => [c.category.slug, c.depth])).toEqual([['a', 0], ['b', 1]])
})
