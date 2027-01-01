# Spec — WI-0029 binary size measurement

## Intent
Measure release binary size, assess diet candidates, and record a
durable recommendation.

## Acceptance criteria
1. Report records dev and -s -w release sizes, embedded asset size,
   and dependency inventory.
2. Each WI-0011 option-F candidate (gzip-embed, dep swap, build
   tags) has a measured cost/benefit verdict.
3. Recommendation is explicit: act or don't act, with rationale.

## Non-goals
- No binary changes, no dependency changes, no docs edits unless the
  recommendation calls for them.
