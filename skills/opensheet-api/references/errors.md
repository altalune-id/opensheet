# Failures

Every failure is the same envelope:

```json
{ "error": { "code": "SHT013", "message": "row not found" } }
```

Log the `code`. It is stable and greppable; the message is for humans and may be localised.
The full table lives in `docs/errors/opensheet.md`.

## Status meanings

| Status | Meaning                                      | First thing to check                                                          |
| ------ | -------------------------------------------- | ----------------------------------------------------------------------------- |
| `304`  | Not modified                                 | Expected when sending `If-None-Match`.                                        |
| `400`  | Malformed request                            | Clause syntax, unknown query param, bad JSON.                                 |
| `401`  | Access token refused (`TKN001`, `GEN002`)    | `TKN001` expired: refresh. `GEN002` invalid: get a token for the API.         |
| `403`  | The _sheet_ forbids it                       | `SHT009` not writable, `SHT006` public reads disabled. Not a key problem.     |
| `404`  | Unknown slug **or** the key may not touch it | See masking below — this is the common one.                                   |
| `409`  | Conflict                                     | Duplicate id (`SHT012`), or `Idempotency-Key` replayed with a different body. |
| `412`  | Precondition failed                          | `If-Match` is stale (`SHT030`) — re-read and retry.                           |
| `413`  | Body too large                               | `SHT007`/`SHT028` — split the batch.                                          |
| `429`  | Rate limited (`RTL001`) or Google's limit    | Honour `Retry-After`. Cache harder; purge less. See rate limits below.        |
| `502`  | Google unavailable                           | Retry with backoff.                                                           |
| `503`  | Credential check unavailable (`TKN002`)      | Retry with backoff. The key or token was not judged.                          |

**A `401` is only ever an access token problem.** An expired token is `TKN001`, an invalid one
`GEN002`, each with `WWW-Authenticate: Bearer error="invalid_token"`. A bad or missing API key is
still `404` — do not wait for a `401` to detect a bad key.

## Rate limits

`429` with `RTL001` and `Retry-After` (seconds) when a budget runs out. Wait that long; do not retry sooner.

| Budget                  | Default                              | Spent by                                                   |
| ----------------------- | ------------------------------------ | ---------------------------------------------------------- |
| Per key or person       | 60 requests per minute, burst 20     | every authenticated request                                |
| Per org                 | 300 requests per minute, burst 60    | every authenticated request, across all its keys           |
| Per Google credential   | 30 Google calls per minute, burst 10 | reads that miss the cache, writes, tab listing, publishing |
| Google calls per org    | 30 per minute, burst 10              | the same calls, across all the org's credentials           |
| Public sheet reads (IP) | 60 per minute, burst 30              | reads of a public sheet without a credential               |
| Failed credentials (IP) | 30 per minute                        | requests whose key or token is refused or rate limited     |

Cached reads spend no Google budget. A read refused by a Google budget is served stale, with `X-Opensheet-Stale`, when a snapshot exists. Minting more keys does not buy throughput: the org budget is shared.

## The 404 mask

`handler.go` states it directly: _"every refusal becomes the shared NotFoundError, so a key
for another project, a key missing the scope, a key not granted this sheet and a slug that
does not exist are one indistinguishable answer."_

So `404` covers all of:

- the slug really does not exist
- no `Authorization` header at all
- the API key is malformed or revoked
- the key belongs to another project
- the key lacks the scope, or was restricted to other sheets
- an OAuth token whose person is not a member of the org, or which lacks the scope

Work through them in that order. The server logs the real reason under the request id; the
response deliberately withholds it so slugs cannot be enumerated by probing.

## Code prefixes

| Prefix | Area                             |
| ------ | -------------------------------- |
| `SHT`  | published sheet and its rows     |
| `SPR`  | registered spreadsheet           |
| `APK`  | API key minting and grants       |
| `GEN`  | generic: auth, scope, validation |
| `TKN`  | credential check unavailable     |
| `CRD`  | Google credential                |
| `GSH`  | Google's answer, passed through  |

`GSH001` (not found) on a document you can open yourself usually means the Google credential
never received a `drive.file` grant for it — re-add the spreadsheet through the Picker rather
than by pasting its URL.
