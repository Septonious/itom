"""Audit authored Android UI, not arbitrary server/user-supplied message content."""
from pathlib import Path
import re
root = Path(__file__).resolve().parents[1] / 'android'
files = list((root/'app/src/main').rglob('*.kt')) + list((root/'app/src/debug').rglob('*.kt')) + list((root/'domain/src/main').rglob('*.kt'))
for p in files:
    text = p.read_text()
    assert not re.search(r'[\u00b7\u2022\u2027\u2219\u22c5\u25cf\u25cb\u25e6]', text), f'{p}: decorative text dot'
    assert not re.search(r'\b(?:Violet|Purple)\b|0xFF(?:C499FF|CB9FFF)', text), f'{p}: violet palette'
theme = (root/'app/src/main/java/org/itom/client/Theme.kt').read_text()
home = (root/'app/src/main/java/org/itom/client/HomeScreens.kt').read_text()
main = (root/'app/src/main/java/org/itom/client/MainActivity.kt').read_text()
ui = (root/'app/src/main/java/org/itom/client/UiComponents.kt').read_text()
rules = (root/'app/src/main/java/org/itom/client/RulesScreens.kt').read_text()
assert 'homeAccentEnabled(p: Phase) = p == Phase.CONNECTED' in theme
assert 'Phase.OFF, Phase.CONNECTING -> Silver; Phase.CONNECTED -> Green; Phase.ERROR -> Red' in theme
assert 'accentStrength = illumination' in home and 'tween(650)' in home
assert 'homePhase = session.phase.takeIf { page == Page.HOME }' in main
assert 'ItomBottomBar(page, session.phase)' in main
assert 'fun PowerOrb(' in home and 'Presentation.orbit(' in home
assert 'RoundedCornerShape(26.dp)' in ui
assert 'Check destination' in rules and 'Column(Modifier.weight(1f)' in rules
assert 'Codec.requiresInvitationKey(raw)' in main
print('RC20: authored palette and separator checks, phase-gated dashboard, original orbital layout, compact rules and invitation path.')
