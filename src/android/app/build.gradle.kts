plugins { id("com.android.application"); kotlin("plugin.serialization"); id("org.jetbrains.kotlin.plugin.compose") }
val itomSigningStore = providers.environmentVariable("ITOM_ANDROID_SIGNING_STORE_FILE").orNull
// A compact device APK uses one complete Go transport ABI; the universal option
// retains 32-bit compatibility without forcing all users to download both.
val itomAbi = providers.gradleProperty("itom.abi").orNull ?: "arm64"
require(itomAbi == "arm64" || itomAbi == "universal") { "itom.abi must be arm64 or universal" }
android {
    namespace = "org.itom.client"
    compileSdk = 37
    compileSdkMinor = 0
    defaultConfig {
        applicationId = "org.itom.client"
        minSdk = 29; targetSdk = 37
        versionCode = 10611; versionName = "1.6.0-rc11-field-diag"
        ndk { abiFilters.addAll(if (itomAbi == "arm64") listOf("arm64-v8a") else listOf("arm64-v8a", "armeabi-v7a")) }
        buildConfigField("String", "UI_BASELINE", "\"ui-rev15-admin-grid\"")
        buildConfigField("int", "CONFIG_SCHEMA", "5")
    }
    signingConfigs {
        if (itomSigningStore != null) {
            create("itomField") {
                storeFile = file(itomSigningStore)
                storePassword = providers.environmentVariable("ITOM_ANDROID_STORE_PASSWORD").get()
                keyAlias = providers.environmentVariable("ITOM_ANDROID_KEY_ALIAS").get()
                keyPassword = providers.environmentVariable("ITOM_ANDROID_KEY_PASSWORD").get()
            }
        }
    }
    buildTypes {
        debug {
            // Independently installable internal build. Only the signed
            // release variant may be published as the standard ITOM app.
            applicationIdSuffix = ".testing"
            versionNameSuffix = "-testing"
            // Field-testing APK is not debuggable: R8 cannot optimize debuggable builds.
            isDebuggable = false
            // Shrink *the distributed testing APK* as well, not just the release.
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            resValue("string", "app_name", "ITOM Development")
            if (itomSigningStore != null) signingConfig = signingConfigs.getByName("itomField")
        }
        release { isDebuggable = false; isMinifyEnabled = true; isShrinkResources = true;
            if (itomSigningStore != null) signingConfig = signingConfigs.getByName("itomField")
            resValue("string", "app_name", "ITOM"); proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro") }
    }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
    buildFeatures { compose = true; buildConfig = true; resValues = true }
    lint {
        abortOnError = true
        textReport = true
        textOutput = layout.buildDirectory.file("reports/lint-results.txt").get().asFile
        xmlReport = true
        xmlOutput = layout.buildDirectory.file("reports/lint-results.xml").get().asFile
    }
    packaging {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
        // Sideloaded APKs benefit from ZIP compression of large Go ELF libraries.
        // Android extracts them at installation (slightly more installed storage).
        jniLibs.useLegacyPackaging = true
    }
}
// AGP creates local tests for debug by default; qualify the shipped release too.
androidComponents {
    beforeVariants(selector().withBuildType("release")) { builder ->
        (builder as com.android.build.api.variant.HasUnitTestBuilder).enableUnitTest = true
    }
}
kotlin { compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) } }
dependencies {
    testImplementation(kotlin("test-junit"))
    testImplementation("junit:junit:4.13.2")
    implementation(files("libs/itom.aar"))
    implementation(project(":domain"))
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.11.0")
    implementation("androidx.core:core-ktx:1.19.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")
    implementation("com.google.zxing:core:3.5.4")
    // ui-tooling is IDE-only and adds a large runtime DEX dependency.
    debugImplementation("androidx.compose.ui:ui-tooling-preview")
}
