import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { fetchProduct, formatPaise } from '../catalog'

export function ProductView() {
  const slug = useParams().slug!
  const { data: product, error } = useQuery({
    queryKey: ['product', slug],
    queryFn: ({ signal }) => fetchProduct(slug, signal),
  })
  const [chosen, setChosen] = useState('')

  if (error) return <p role="alert">{error.message}</p>
  if (!product) return <p>Loading…</p>

  // Worked out while rendering, not copied into state: the chosen SKU, or the
  // cheapest one in stock.
  const sku =
    product.skus.find((s) => s.id === chosen) ?? product.skus.find((s) => s.in_stock) ?? product.skus[0]

  return (
    <article>
      <nav aria-label="Breadcrumb">
        <Link to="/products">All</Link>
        {product.breadcrumb.map((c) => (
          <span key={c.slug}>
            {' / '}
            <Link to={`/products?category=${c.slug}`}>{c.name}</Link>
          </span>
        ))}
      </nav>
      <h1>{product.name}</h1>
      <p>{product.brand}</p>
      {product.images.map((url) => (
        <img key={url} src={url} alt={product.name} />
      ))}
      {sku && (
        <>
          <p>
            <strong>{formatPaise(sku.price_paise)}</strong> <small>(GST included)</small>
          </p>
          <fieldset>
            <legend>Choose</legend>
            {product.skus.map((s) => (
              <label key={s.id} className="check">
                <input type="radio" name="sku" checked={s.id === sku.id} onChange={() => setChosen(s.id)} />
                {s.name}
                {!s.in_stock && ' (out of stock)'}
              </label>
            ))}
          </fieldset>
          <p role="status">{sku.in_stock ? 'In stock' : 'Out of stock'}</p>
        </>
      )}
      <p>{product.description}</p>
    </article>
  )
}
