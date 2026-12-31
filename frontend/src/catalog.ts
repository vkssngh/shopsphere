// Types and helpers for the public catalog. The field names are the API's.
import { request } from './api'

export interface ProductSummary {
  id: string
  name: string
  slug: string
  brand: string
  category: string
  min_price_paise: number
  in_stock: boolean
}

export interface ProductList {
  items: ProductSummary[]
  /** Missing on the last page. */
  next_cursor?: string
}

export interface Sku {
  id: string
  code: string
  name: string
  price_paise: number
  in_stock: boolean
}

export interface ProductDetail {
  id: string
  name: string
  slug: string
  brand: string
  description: string
  breadcrumb: { name: string; slug: string }[]
  images: string[]
  skus: Sku[]
}

export interface Category {
  name: string
  slug: string
  children: Category[]
}

/** The filters as they appear in the page URL. Prices there are in rupees. */
export function apiQuery(page: URLSearchParams, cursor: string): string {
  const query = new URLSearchParams()
  const q = page.get('q')?.trim() ?? ''
  if (q) query.set('q', q)
  const category = page.get('category')
  if (category) query.set('category', category)
  const sort = page.get('sort')
  // The API refuses relevance without a search text.
  if (sort && (sort !== 'relevance' || q)) query.set('sort', sort)
  for (const [from, to] of [['min', 'min_price_paise'], ['max', 'max_price_paise']] as const) {
    const paise = rupeesToPaise(page.get(from) ?? '')
    if (paise !== null) query.set(to, String(paise))
  }
  if (page.get('in_stock') === 'true') query.set('in_stock', 'true')
  if (cursor) query.set('cursor', cursor)
  return query.toString()
}

/**
 * "499.9" becomes 49990. Done on the text, because in floating point
 * 1.15 * 100 is 114.99999999999999. Returns null for anything else.
 */
export function rupeesToPaise(text: string): number | null {
  const match = /^(\d{1,8})(?:\.(\d{1,2}))?$/.exec(text.trim())
  if (!match) return null
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
}

const rupees = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR' })

export const formatPaise = (paise: number) => rupees.format(paise / 100)

export const fetchProducts = (query: string, signal: AbortSignal) =>
  request<ProductList>(`/products?${query}`, { signal })

export const fetchProduct = (slug: string, signal: AbortSignal) =>
  request<ProductDetail>(`/products/${encodeURIComponent(slug)}`, { signal })

export const fetchCategories = (signal: AbortSignal) =>
  request<{ items: Category[] }>('/categories', { signal })

/** The tree as a flat list with its depth, for a <select>. */
export function flatten(categories: Category[], depth = 0): { category: Category; depth: number }[] {
  return categories.flatMap((category) => [{ category, depth }, ...flatten(category.children, depth + 1)])
}
