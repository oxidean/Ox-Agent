# Spec: eval pass baseline (WI-0024)

Emit eval packets for every case in every skill's evals.yaml and
record the coverage baseline. No code changes.

## Acceptance
1. `ox-agent eval --emit <skill>` run for all 15 eval-bearing skills — 46 packets under runtime/evals/.
2. `ox-agent eval <skill>` scored for all 15 — baseline recorded (0 recorded outputs, all awaiting).
3. Baseline report artifact committed under work item artifacts.

## Non-goals
Executing eval cases, changing evals.yaml, scoring infrastructure.
