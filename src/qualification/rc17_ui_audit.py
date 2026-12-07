"""Source-level design contracts. Native visual review is a separate gate."""
from pathlib import Path
import re
root = Path(__file__).resolve().parents[1] / 'android/app/src/main/java/org/itom/client'
screens = ['MainActivity','RulesScreens','AdminScreen','SettingsScreens','TransportDiagnostics','ProfileEditorScreen','ProfileScreens','HomeScreens','SocksScreen','DNSScreen','AppsScreen','UiComponents','ExitIdentityTitle','ConversationsScreen']
for name in screens:
    s=(root/f'{name}.kt').read_text()
    assert ' · ' not in s and ' • ' not in s, name
    assert not re.search(r'\b(GradientButton|InfoCard|IconBadge|PowerOrb)\(',s),name
    assert not re.search(r'\bSwitch\(',s),name
    assert not re.search(r'\bUiLabel\([^\)\n]*?maxLines\s*=\s*[2-9]',s),name
    assert 'import androidx.compose.foundation.border' not in s or '.border(' in s,name
for name in ['RulesScreens','SettingsScreens','HomeScreens']:
    assert 'ListSection(' in (root/f'{name}.kt').read_text(), name
s=(root/'Theme.kt').read_text()
assert 'OptionMinHeight = 48.dp' in s and 'role = Role.Switch' in s
assert 'maxLines = 1' in s and 'softWrap = false' in s
assert 'Int.MAX_VALUE' in s # explanatory text is readable, not silently truncated
s=(root/'ConversationsScreen.kt').read_text()
assert 'maxWidth >= 600.dp' in s and 'BackHandler(enabled = !wide && selected != null)' in s
s=(root/'MainActivity.kt').read_text()
assert 'if (page in listOf(Page.HOME, Page.PROFILES, Page.RULES, Page.SETTINGS)) ItomBottomBar' in s
print('RC17: compact native controls, explicit hierarchy, adaptive chat, preserved accessible touch targets; static checks passed.')
