"""Create an isolated visual-review project; do not mutate the released source/APK."""
from pathlib import Path
import shutil, sys, zipfile
src, dest = map(Path, sys.argv[1:3])
assert not dest.exists()
shutil.copytree(src, dest, ignore=shutil.ignore_patterns('build', '.gradle', '.kotlin'))
app = dest/'app'
# Java bindings are needed for compilation, but no JNI is executed by ReviewActivity.
aar = app/'libs/itom.aar'; tmp = aar.with_suffix('.review')
with zipfile.ZipFile(aar) as z, zipfile.ZipFile(tmp, 'w', compression=zipfile.ZIP_DEFLATED) as out:
    for i in z.infolist():
        if not i.filename.startswith('jni/'):
            out.writestr(i, z.read(i))
tmp.replace(aar)
build = app/'build.gradle.kts'
s = build.read_text().replace('applicationIdSuffix = ".testing"', 'applicationIdSuffix = ".uireview"').replace('isMinifyEnabled = true','isMinifyEnabled = false').replace('isShrinkResources = true','isShrinkResources = false').replace('isDebuggable = false','isDebuggable = true')
build.write_text(s)
(app/'src/main/AndroidManifest.xml').write_text('''<manifest xmlns:android="http://schemas.android.com/apk/res/android"><application android:name="android.app.Application" android:label="ITOM UI Review" android:theme="@style/Theme.ITOM" android:allowBackup="false"><activity android:name=".UiReviewActivity" android:exported="true"><intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter></activity></application></manifest>''')
shutil.copy2(Path(__file__).with_name('ReviewActivity.kt'), app/'src/main/java/org/itom/client/UiReviewActivity.kt')
