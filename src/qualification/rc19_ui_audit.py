"""RC16 layout is the immutable baseline; RC19 is a theme pass, not a layout redesign."""
from pathlib import Path
import hashlib
import runpy

root = Path(__file__).resolve().parents[1] / 'android/app/src/main/java/org/itom/client'
baseline = {
    "AdminScreen.kt": "773272a9779a4484dbb2db2b50313cccf34aa39a",
    "AppsScreen.kt": "7d08f385711f9aca2bdedb6a0f81ebf028b18d63",
    "DNSScreen.kt": "e8c216cdb454574e23a762a9686bc6fc00dd366b",
    "ExitIdentityTitle.kt": "060ef4d64fff212dc8bc68f5050ca73e3fa3833e",
    "ProfileEditorScreen.kt": "14a0fc4642f4ceda378c1531212ffb68b28b7108",
    "ProfileScreens.kt": "3cd5629d6fbd84d5a7d2c376d2b4c9478fceb451",
    "RulesScreens.kt": "6e17e4f379acf2b485d196e45212ea9242421a59",
    "SettingsScreens.kt": "91bbbf8bb2ad8e20d3f5c7b5744ed3c400de9a56",
    "SocksScreen.kt": "568ffb4c71b343dd341bff70fbec26a3c6c9b8bb",
    "TransportDiagnostics.kt": "42d62323447b8817ac1bdc46cef87cc26f073805"
}
for name, expected in baseline.items():
    data = (root/name).read_bytes()
    actual = hashlib.sha1(f'blob {len(data)}\0'.encode() + data).hexdigest()
    assert actual == expected, f'{name}: RC16 layout source changed'
runpy.run_path(str(Path(__file__).with_name('rc16_ui_audit.py')))
theme = (root/'Theme.kt').read_text()
home = (root/'HomeScreens.kt').read_text()
ui = (root/'UiComponents.kt').read_text()
main = (root/'MainActivity.kt').read_text()
assert 'val Background = Color(0xFF07070A)' in theme and 'val Green = Color(0xFF00E5C0)' in theme
assert '.blur(28.dp)' in theme and 'fun InfoCard(' in theme
assert 'fun PowerOrb(' in home and 'Presentation.orbit(' in home and 'Modifier.weight(1f).fillMaxWidth()' in home
assert 'fun GradientButton(' in ui and 'RoundedCornerShape(26.dp)' in ui
assert 'var orbit by rememberSaveable' in main and 'HomeScreen(config, session, { orbit }, { orbit = it }' in main
assert 'Codec.requiresInvitationKey(raw)' in main and 'Codec.INVITATION_LINK_LIMIT' in main
print('RC19: ten presentation files exactly RC16, original orbital layout/navigation restored, CSQTT-inspired midnight palette; compact invitation path retained.')
