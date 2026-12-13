plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}
android {
    sourceSets.getByName("main").kotlin.srcDir("src/shared/java")
    namespace = "org.itom.preview"
    compileSdk = 37
    compileSdkMinor = 0
    defaultConfig {
        applicationId = "org.itom.client.preview"
        minSdk = 29
        targetSdk = 37
        versionCode = 20009
        versionName = "2.0.0-ui9"
    }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
    buildFeatures { compose = true }
    flavorDimensions += "mode"
    productFlavors {
        create("field") {
            dimension = "mode"
            applicationId = "org.itom.client.field"
            ndk { abiFilters += "arm64-v8a" }
            versionCode = 20010
            versionName = "2.0.0-field1"
            proguardFiles("src/field/keep.pro")
        }
        create("clean") { dimension = "mode" }
        create("simulation") { dimension = "mode"; applicationIdSuffix = ".simulation"; versionNameSuffix = "-sim" }
    }
    sourceSets.getByName("field").jniLibs.srcDir(layout.buildDirectory.dir("field-jni").get().asFile)
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            // Keep the Stage I test-signing configuration; not a production release key.
            signingConfig = signingConfigs.getByName("debug")
        }
    }
    packaging {
        resources.excludes += "/META-INF/{AL2.0,LGPL2.1}"
        // Prefer a small downloadable APK. Android extracts compressed DEX at install.
        dex.useLegacyPackaging = true
    }
}
kotlin { compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) } }
dependencies {
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.core:core-ktx:1.19.1")
    testImplementation("junit:junit:4.13.2")
}
