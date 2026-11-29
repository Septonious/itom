plugins { id("com.android.application") }
android {
 namespace = "org.itom.rawinfra"
 compileSdk = 37
 defaultConfig { applicationId = "org.itom.rawinfra"; minSdk = 29; targetSdk = 35; versionCode = 1; versionName = "1.0" }
 compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
}
dependencies { implementation(files("libs/probe.aar")) }
