"""RC18 source-level design contract (not a device rendering check)."""
from pathlib import Path
import re
root = Path(__file__).resolve().parents[1] / 'android/app/src/main/java/org/itom/client'
files = sorted(root.glob('*.kt'))
for p in files:
    body = p.read_text()
    assert not re.search(r'[·•●○]', body), f'{p.name}: decorative text separators'
    assert not re.search(r'\b(?:InfoCard|GradientButton|GlowDot|PowerOrb|ItomSwitch)\(', body), f'{p.name}: old design component'
    assert not re.search(r'\bUiLabel\([^\)\n]*?maxLines\s*=\s*[2-9]', body), f'{p.name}: multiline control'
    imports = re.findall(r'^import (.+)$', body, re.M)
    assert len(imports) == len(set(imports)), f'{p.name}: duplicate import'
theme = (root/'Theme.kt').read_text()
assert 'OptionMinHeight = 48.dp' in theme and 'toggleable(value = checked' in theme
assert 'fun ListSection' in theme and 'fun RowDivider' in theme
assert 'fun TonalPanel' in theme and 'glassSurface' in theme and '.blur(' in theme and 'Brush.' in theme
assert 'Brush.' in (root/'UiComponents.kt').read_text()
assert 'softWrap = false' in theme
rules = (root/'RulesScreens.kt').read_text()
assert 'ListSection("Bypass VPN")' in rules and 'ListSection("Blocking")' in rules and 'ListSection("Routing data")' in rules
print(f'RC18: {len(files)} Kotlin presentation files checked; glass surfaces, gradient/blur rendering and shared compact row contract.')
