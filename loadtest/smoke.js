// Smoke test: a few users browsing. It answers "does everything work, and is it
// fast enough when the load is small?" It is not a capacity test.
//   docker run --rm -i --network host grafana/k6:2.4.0 run - < loadtest/smoke.js
import http from 'k6/http'
import { check, sleep } from 'k6'

const BASE = __ENV.BASE_URL || 'http://127.0.0.1:18080/api/v1'

export const options = {
  vus: 5, // virtual users
  duration: '1m',
  // The run fails (exit code 99) when a threshold is not met.
  thresholds: {
    checks: ['rate==1'],
    http_req_failed: ['rate==0'],
    // p95 < 200 ms for lists and details is the design target. The search
    // limit is looser and only a starting point.
    'http_req_duration{name:list}': ['p(95)<200'],
    'http_req_duration{name:next_page}': ['p(95)<200'],
    'http_req_duration{name:filtered}': ['p(95)<200'],
    'http_req_duration{name:detail}': ['p(95)<200'],
    'http_req_duration{name:categories}': ['p(95)<200'],
    'http_req_duration{name:search}': ['p(95)<500'],
  },
}

// The name groups requests, so every product is counted as "detail".
function get(path, name) {
  const res = http.get(BASE + path, { tags: { name } })
  check(res, { [`${name} is 200`]: (r) => r.status === 200 })
  return res
}

const pick = (list) => list[Math.floor(Math.random() * list.length)]

// Think time: a person reads the page before the next click.
const think = () => sleep(1 + Math.random())

// One visit of one user. k6 repeats it until the time is over.
export default function () {
  get('/categories', 'categories')
  const first = get('/products', 'list')
  if (first.status !== 200) return
  think()

  const cursor = first.json('next_cursor')
  if (cursor) get(`/products?cursor=${cursor}`, 'next_page')
  think()

  const category = pick(['seed-phones', 'seed-laptops', 'seed-men', 'seed-women'])
  get(`/products?category=${category}&sort=price_asc&in_stock=true`, 'filtered')
  think()

  // Whole words only: typo search is known to be slow and is measured apart.
  get(`/products?q=${pick(['laptop', 'phone', 'zenith+phone', 'classic+men'])}`, 'search')
  think()

  const items = first.json('items')
  if (items.length > 0) get(`/products/${pick(items).slug}`, 'detail')
  think()
}
