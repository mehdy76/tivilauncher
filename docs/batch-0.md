# Batch 0 result: ETW path is viable

Measured on 2026-12-26 on the target PC, not elevated, with
`tivilauncher-bridge --diagnose --presses 50` and a 15 ms flush interval.

| Criterion | Target | Measured |
|---|---|---|
| Buttons decoded | 11 | 11 |
| Latency, 42 injected presses | p95 <= 100 ms | median 10.1, p95 10.6, max 10.7 ms |
| Ghost keys suppressed | all | 17 of 17 (OK 3, Home 6, Mic 8 presses) |
| Ghosts replayed by mistake | 0 | 0 |
| Lost releases | 0 | 0 |

Latency runs from the Bluetooth driver's timestamp to the end of `SendInput`,
so radio time is not included. Mic presses are excluded: they inject nothing.

Not tested: a physical keyboard's right arrow while the bridge runs, the handle
after pairing again, sleep and resume, reconnection.
