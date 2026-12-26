import { http, HttpResponse } from 'msw'

import {
  greeting010,
  greetingFiles,
  greetingProto,
  greetingSummary,
  helloService010,
  helloServiceSummary,
} from './fixtures'

export const handlers = [
  http.get('/healthz', () => new HttpResponse('ok\n')),
  http.get('/v1/packages', () =>
    HttpResponse.json({ packages: [greetingSummary, helloServiceSummary] }),
  ),
  http.get('/v1/packages/acme/greeting/versions', () =>
    HttpResponse.json({ name: 'acme/greeting', versions: [greeting010] }),
  ),
  http.get('/v1/packages/acme/hello-service/versions', () =>
    HttpResponse.json({ name: 'acme/hello-service', versions: [helloService010] }),
  ),
  http.get('/v1/packages/acme/greeting/versions/0.1.0/files', () =>
    HttpResponse.json(greetingFiles),
  ),
  http.get(
    '/v1/packages/acme/greeting/versions/0.1.0/files/acme/greeting/v1/greeting.proto',
    () => new HttpResponse(greetingProto, { headers: { 'Content-Type': 'text/plain' } }),
  ),
]
