# Event contract fixtures v1

Fixed path: `testdata/fixtures/event-contract/v1/` (F06 v0.3.18 §4.2.6).

Each case contains `request.json` and either `expected.event.json` (positive) or
`expected.reject.json` (negative). Positive events may also have
`parts/<contentId>.bin`; `create-no-binary/` intentionally has no `parts/`.

`expected.reject.json` values:

- `emitsEvent` is always `false`;
- `label` is exactly one of the twelve F06 §4.2.7 rejection labels and is a
  design acceptance category, not an IPC `error.code`.

`case.json` is target-repository test metadata for faults that cannot be
expressed by a valid `request.json` + `parts/` pair alone (truncated multipart,
duplicate Content-ID, injected wrapper key, dropped descriptor). It does not add
3GPP fields and is not consumed by the Next Host.

`expected.event.json` omits dynamic `eventId`, `ingressId`,
`responseChannelId` and `stagingPath`; tests assert their format and relative
root separately.
