# ITOM 2.0 Android

UI9 from `work-2.0-ui-final` at `94b7edb2` is the current Stage I base. Read the [closure](#final-stage-i-closure--2026-12-12) below. On the Stage II branch the separate `field` flavor connects Diagnostics to the paired IMAP test. Use the [field build workflow](../.github/workflows/itom-2-stage2-field.yml) and [setup guide](../docs/stage2/field-guide.md). Building a Gradle flavor without its native assets does not produce a usable field pair.

The following entries describe the history of the offline preview.

# ITOM 2.0 Stage I — UI preview

Standalone Kotlin/Compose project. Installs as org.itom.client.preview alongside
the old ITOM client. It contains no INTERNET permission, VPN service, native AAR,
IMAP or DNS implementation. Connection states and rates are explicitly simulated.
Profiles, selected profile, ordered rules, per-app policies, appearance and
connection preferences persist locally. Import recognizes an ITOM link only
to open a placeholder profile editor; no secret is retained or decoded.
The app policy selector queries launchable applications only when opened.

Build: from app/ run gradle :client:testDebugUnitTest :client:lintDebug
:client:assembleDebug with Java 17, Gradle 9.3.1 and SDK 37.0.
The UI workflow verifies package identity, APK signature, archive integrity,
and absence of transport native libraries or network/VPN permissions. Compose's
standard graphics library is explicitly allowed. No transport
qualification is claimed. Visual/device checks and full Russian translation
remain separate acceptance work; English fallback is intentional for the first
preview. No existing source or release branch is changed.

Stage I decisions: independent preview identity, dark/light/system palette,
four destinations and diagnostics, local-only state, no real credentials.
Review: check cancellation, removal of an active profile, persistence,
no networking privileges, screen scrolling and explicit demo labels.

UI2 adds a procedural green gas giant, independent optional DNS planet, starfield, animated navigation, settings subpages and local profile capability. Visual/device validation remains pending. DNS is a display-only flag; no transport is implemented.

UI3 fixes foreground contrast on transparent surfaces, uses a weighted fixed Home viewport, restores the selected server card and clipboard-only import, and introduces bespoke outline and adaptive twin-planet launcher icons. Other stored profiles remain selectable from Profile details. No transport code is included.

UI4 final polish candidate: remove the global default policy from model and persistence (old key ignored), preserve explicit route records, use local per-application overrides with Automatic meaning unset, group custom rules, remove About, add a separate applications list with installed icons and search, revise DNS glyph, and separate launcher planets with a starfield. Automatic handling is a UI state, not implemented detection or routing.

UI4 compact rule cards use 48 dp minimum switch rows, reduced vertical padding and concise source captions (planned GeoSite, GeoIP and HaGeZi datasets; not installed in preview). No route execution is implemented.

UI5 adds network-specific RTT health colors, connected/allocated/profile-total socket display, and demo-only health selection in Diagnostics. A socket shortfall is warning at 50% or above, critical below 50%. Idle or unknown allocation is neutral. Home uses a circular indication-free press target and scale feedback.

UI6: dark-only appearance, system locale (Russian or English fallback), no Appearance page or persisted theme/language/motion override. Foreground-only keep-screen-on prevents normal idle display dimming; no forced brightness override. The backdrop has no time or interaction state. Root tab headings are removed; nested navigation remains. Applications is the final Rules entry; automatic labels are preview predictions using the historical package/brand heuristic, not live routing. Profile and rule dialogs share a themed modal layout. Device visual and idle brightness verification remain required.

UI7 Stage I final candidate: removes runtime simulation and fabricated traffic, RTT, socket and failure controls. Default synthetic profile removed (untouched legacy sample migrated away). Import cannot create a fake server; connection and import explicitly indicate missing engine integration. Persistent orbital phase belongs to the navigation root, survives stop/failure and screen recreation, and pauses off Home. Profile actions have matched button styles. ConnectionPresentation is an immutable UI contract for future real measurements. UI remains offline and no transport is included. Physical-device visual approval remains the Stage I signoff.

UI8 final polish: Rules has uninterrupted card ordering, import errors animate inside the button with distinct empty/invalid/unavailable labels and restartable reset, and copy-summary feedback stays inside its control. No clipboard URI dereferencing, link persistence or fake import. Structural empty states stay in cards, service availability stays in labeled rows. Root motion, dark-only appearance and the offline engine boundary are unchanged. Stage I physical-device approval remains required.

UI8 compact candidate: removes the import plus icon, unused material-icons-core dependency, and switches the CI artifact to R8-optimized release bytecode with resource shrinking and compressed DEX. Stage I retains the debug signing configuration, not a production distribution key; hosted-runner certificate continuity is not assumed. No assets, UI behavior, transport boundaries, ABI support or app identity are intentionally changed. Build with :client:testDebugUnitTest :client:lintRelease :client:assembleRelease. Check actual APK bytes and physical-device behavior after shrinking.

## Stage I acceptance — 2026-12-12

**COMPLETE — explicitly accepted by the project owner.** Accepted UI baseline: UI8 compact, source `d8f1077379455fe2b3fa1015a1bb369ad1f571b4`, [successful CI run 48906568952](https://github.com/Septonious/itom/actions/runs/48906568952). This acceptance is of the UI milestone, not a production VPN release or independent physical-device test report. Stage II continues on its isolated work branch. No app/server transport integration until standalone synthetic qualification passes; Stage III DNS remains deferred until IMAP field acceptance. Do not reopen Stage I unless a concrete defect or integration requirement warrants it.

## UI9 integration handoff

Separate clean and simulation product flavors. Clean preserves the accepted offline UI, no invented profile or telemetry, no network/notification permissions and no simulator source. Simulation uses a separate application ID and local fictional data; notifications are visibly labeled and only posted while the simulated link is connected and the activity is foregrounded. No network probes, VPN, proxy, transport or automatic pause behavior are implemented. Network switches are saved preferences only. Home summary is informational; Diagnostics uses compact spacing and scrolls only on overflow. Notification rows use trailing arrows and hide DNS when not configured. Both are optimized and test-signed, not production-signed.

DNS visual identity: a cratered silver-gray moon in live state, smoothly separating into three rocky fragments on DNS failure and rejoining on recovery. Launcher uses the intact moon. No change to network functionality.

## Final Stage I closure — 2026-12-12

**COMPLETE — owner-directed final source freeze.** UI9 on `work-2.0-ui-final` supersedes UI8 as the authoritative application source for Stage II. The owner tested the clean/simulation candidate and requested only the final Network option subtitles and Home summary typography, tighter IMAP/DNS line spacing and vertically centered statistics columns, with no rebuild. These final adjustments are source-only. The latest verified binary baseline is `cfc4d1ddd08007629565f2dda2578d376571f43e`, [successful clean and simulation CI run 49020816671](https://github.com/Septonious/itom/actions/runs/49020816671). The closure commit deliberately skips CI at the owner's request; its exact binaries and on-device rendering have not been independently verified. Do not confuse the previous verified APKs with the final source revision.

Preserve the accepted UI, separate clean/simulation variants, seamless independent cloud and moon animation, hidden-UI suspension, reduced-motion and battery-saver policy, and default-off hotspot and kill-switch preferences. All networking behavior remains unimplemented in this standalone app; preferences do not imply enforcement. Stage II becomes the active development milestone, subject to the existing standalone qualification and integration gates. Stage III remains deferred. No further Stage I work unless explicitly reopened.

Final source-only visual correction: removed the Home Traffic header row entirely, including its reserved space. Keep the area above the download/upload cards free of Traffic and IDLE/LIVE badges. Stage I remains closed; no rebuild requested.
