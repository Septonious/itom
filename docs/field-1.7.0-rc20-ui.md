# RC20 UI-only candidate

RC20 Android presentation version, versionCode 10728. Native transport and wire revision remain **itom-1-7-0-rc19**. Use the existing RC19 server; no transport or configuration changes. This does not resolve RC19's mobile performance, strict home ramp-up or account-allocation gates.

- RC16-derived orbital dashboard: disconnected and connecting silver, connected mint green, failed red. Traffic accents and decorative backdrop fade in only on successful connection (650 ms); status transitions 500 ms. Home navigation neutral when inactive. Compose respects system animation scaling.
- Slate, silver, cyan and green palette; red and amber remain semantic error/warning colors. Remove violet from app theme, buttons, borders, background, chat surfaces, and syntax highlighting. Preserve explicitly formatted user/server message content.
- Accent panels use tint across the whole surface instead of fading into black. Settings icon gradient unchanged in structure.
- No authored dot separators; domain startup wording and UI tests updated. Actual status indicators are not spacer symbols.
- Compact spacing, accessible 48 dp minimum interactive targets, compact Rules actions and inline dataset update action. No change to rule evaluation, profile import, or messenger behavior.
