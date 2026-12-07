# ITOM 1.7.0 RC18 — diagnostic candidate

Source base: regular RC17 d4e1ea0ba46fdb152ad5362ab87c9cc64d0130ec (preserves compact encrypted invitations).
This is an isolated field branch, not a production promotion.

## Android

Native Compose aurora backdrop, blurred decorative layer, cyan/violet/green color hierarchy, translucent glass panels and specular rims, gradient primary actions, animated switch and navigation states, connection glow, improved speed cards, an intentional empty-profile onboarding state, matching conversation styling. No new runtime dependency. Glass is a lightweight approximation, not live optical refraction; blur falls back to smooth gradients on unsupported devices. Existing touch targets, font scaling, routing, profile storage and account security are retained.

## Transport

RC16 field evidence: Wi-Fi 114/135 Mbps vs RC14 118/130, idle app median 150.9 vs 122.0 ms, p95 256.9 vs 193.1. Cellular 15.4/28.4 Mbps vs 38.9/45.6; VLESS reference also fell from 97.1/56.7 to 53.4/34.0. Relative download efficiency fell from 40.1% to 28.8%. Cellular download was still ramping in the last interval. A near-idle stall reached 990 ms application RTT and 1011 ms IMAP latency. It is not established that bulk caused that stall.

The delivery estimator now distinguishes an actual idle-to-bulk epoch from late callbacks during an outstanding flight. Idle control-only stalls retain temporary safety protection without permanently erasing learned capacity. Guard expiry uses the dispatch clock. New separate relative-guard activation/evidence and delivery-reset/idle-tail counters make attribution possible. Existing authenticated grant, protected namespace, admission and queue bounds are not removed.

## Validation

Three new controller regressions, existing controller/pacing regressions, native/manager safety suites, build identity and APK signing verification, independent isolated visual fixture screenshots, home native-TUN short screen and matched 15/60-second mobile reference runs. Home short screen cannot qualify production; cellular measurements report relative performance, not a fabricated home-throughput threshold. Actual matched-device/provider tests remain necessary. No claim that RC18 fixes the idle provider stall or meets median <125ms.
