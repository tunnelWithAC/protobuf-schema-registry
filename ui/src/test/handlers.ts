import { http, HttpResponse } from 'msw'

import { greeting010, greetingSummary, helloServiceSummary } from './fixtures'

export const handlers = [
  http.get('/healthz', () => new HttpResponse('ok\n')),
  http.get('/v1/packages', () =>
    HttpResponse.json({ packages: [greetingSummary, helloServiceSummary] }),
  ),
  http.get('/v1/packages/acme/greeting/versions', () =>
    HttpResponse.json({ name: 'acme/greeting', versions: [greeting010] }),
  ),
]
