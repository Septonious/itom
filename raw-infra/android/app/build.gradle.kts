plugins { id("com.android.application") }
android {
 namespace = "org.itom.rawinfra"
 compileSdk = 37
 defaultConfig { applicationId = "org.itom.rawinfra"; minSdk = 29; targetSdk = 35; versionCode = 2; versionName = "1.1" }
 compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
}
dependencies { implementation(files("libs/probe.aar")) }
