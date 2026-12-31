import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import type { FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { apiQuery, fetchCategories, fetchProducts, flatten, formatPaise, rupeesToPaise } from '../catalog'

export function Products() {
  // The URL is the state of the filters.
  const [params, setParams] = useSearchParams()
  const filters = apiQuery(params, '')

  const categories = useQuery({ queryKey: ['categories'], queryFn: ({ signal }) => fetchCategories(signal) })
  const products = useInfiniteQuery({
    // A different key is a different list, cached on its own.
    queryKey: ['products', filters],
    queryFn: ({ pageParam, signal }) => fetchProducts(apiQuery(params, pageParam), signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor,
  })
  const items = products.data?.pages.flatMap((page) => page.items) ?? []
  const badPrice = ['min', 'max'].some((name) => params.get(name) && rupeesToPaise(params.get(name)!) === null)

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const next = new URLSearchParams()
    for (const [name, value] of new FormData(event.currentTarget)) {
      if (typeof value === 'string' && value.trim()) next.set(name, value.trim())
    }
    setParams(next)
  }

  return (
    <>
      <h1>Products</h1>
      {/* The key rebuilds the form when the URL changes, for example on Back. */}
      <form className="filters" key={`${params}|${categories.isSuccess}`} onSubmit={search}>
        <label>
          Search
          <input name="q" type="search" maxLength={100} defaultValue={params.get('q') ?? ''} />
        </label>
        <label>
          Category
          <select name="category" defaultValue={params.get('category') ?? ''}>
            <option value="">All</option>
            {flatten(categories.data?.items ?? []).map(({ category, depth }) => (
              <option key={category.slug} value={category.slug}>
                {'— '.repeat(depth) + category.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Sort
          <select name="sort" defaultValue={params.get('sort') ?? ''}>
            <option value="">Default</option>
            <option value="newest">Newest</option>
            <option value="price_asc">Price: low to high</option>
            <option value="price_desc">Price: high to low</option>
          </select>
        </label>
        <label>
          Min ₹
          <input name="min" inputMode="decimal" defaultValue={params.get('min') ?? ''} />
        </label>
        <label>
          Max ₹
          <input name="max" inputMode="decimal" defaultValue={params.get('max') ?? ''} />
        </label>
        <label className="check">
          <input name="in_stock" type="checkbox" value="true" defaultChecked={params.get('in_stock') === 'true'} />
          In stock only
        </label>
        <button type="submit">Search</button>
      </form>

      {badPrice && <p role="alert">A price that is not a number like 499 or 499.50 is ignored.</p>}
      {products.error && <p role="alert">{products.error.message}</p>}
      {products.isPending && <p>Loading…</p>}
      {products.isSuccess && items.length === 0 && <p>No products found.</p>}

      <ul className="grid">
        {items.map((product) => (
          // A stable key lets React keep existing cards when more arrive.
          <li key={product.id}>
            <Link to={`/products/${product.slug}`}>{product.name}</Link>
            <span>{product.brand}</span>
            <strong>{formatPaise(product.min_price_paise)}</strong>
            {!product.in_stock && <span className="out">Out of stock</span>}
          </li>
        ))}
      </ul>

      {products.hasNextPage && (
        <button type="button" disabled={products.isFetchingNextPage} onClick={() => void products.fetchNextPage()}>
          {products.isFetchingNextPage ? 'Loading…' : 'Load more'}
        </button>
      )}
    </>
  )
}
