# Human gates and attestation

## `transition --by` satisfies `gate: human` with any name

The lifecycle gate checks only that an approver string is supplied —
`ox-agent transition <wi> shipped --by <name>` records
`approved_by=<name>` and passes, no durable input request required.
The gate is an attestation mechanism, not a verification: it cannot
tell human from agent.

Convention: prefer the durable input-request path (attempt the bare
`transition`, let it file IN-NNNN, have the human
`input respond --approve`) when a real human decision is intended.
Bare `--by` is acceptable for agent-driven flows the user has
explicitly delegated in-thread (e.g. "ride this WI to shipped") —
but record who actually approved, and disclose self-attestation in
the retrospective rather than letting `approved_by=devin` pass
unremarked. WI-0023 shipped on `approved_by=devin` under the standing
delegation from WI-0022's identical gate.
