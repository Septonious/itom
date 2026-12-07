"""Static source audit of the single-line UI contract; not a rendered screenshot test."""
from pathlib import Path
import re
root = Path(__file__).resolve().parents[1] / 'android/app/src/main/java/org/itom/client'
screens = ['MainActivity', 'RulesScreens', 'AdminScreen', 'SettingsScreens', 'TransportDiagnostics', 'ProfileEditorScreen', 'ProfileScreens', 'HomeScreens', 'SocksScreen', 'DNSScreen', 'AppsScreen', 'UiComponents', 'ExitIdentityTitle', 'ConversationsScreen']
# Full paragraphs, selectable output, chat text and attachment detail are deliberate content exceptions.
allowed = {
 'MainActivity': ('Text(issue)',),
 'RulesScreens': ('Text("google.com\\n.ru\\n192.0.2.0/24")', 'Text("Import ${rules.Block.size}'),
 'AdminScreen': ('Text(invitation, fontFamily', 'Text(change.detail)', 'Text(text, style = MaterialTheme.typography.bodySmall, fontFamily', 'Text(serverMessageText('),
 'ConversationsScreen': ('Text(chatMarkdownText(', 'Text("The message and its attachments', 'Text(item.name,maxLines=3'),
 'HomeScreens': ('Text(errorText(errorCode))',),
 'ProfileEditorScreen': ('Text(if (reload) "The draft will be replaced',),
 'ProfileScreens': ('Text("Local settings and secrets for this profile',),
}
labels = 0
for name in screens:
    body = (root / f'{name}.kt').read_text()
    labels += len(re.findall(r'\bUiLabel\(', body))
    for match in re.finditer(r'\bText\(', body):
        assert any(body.startswith(p, match.start()) for p in allowed.get(name, ())), (name, body[match.start():match.start()+90])
    assert not re.search(r'\bSwitch\(', body), f'{name}: raw switch bypasses OptionRow'
    assert not re.search(r'\bUiLabel\([^\)\n]*?maxLines\s*=\s*[2-9]', body), f'{name}: multiline UI label'
theme = (root/'Theme.kt').read_text()
assert 'maxLines = 1' in theme and 'softWrap = false' in theme
assert 'heightIn(min = OptionMinHeight)' in theme
for name in ['RulesScreens','AppsScreen','SettingsScreens','DNSScreen','SocksScreen']:
    assert 'OptionRow(' in (root/f'{name}.kt').read_text(), name
print(f'RC16: {len(screens)} UI source files; {labels} regular labels; explicit multiline content exceptions; shared option rows.')
