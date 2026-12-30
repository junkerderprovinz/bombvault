plugins {
    id("com.android.application") version "9.5.3"
    id("org.jetbrains.kotlin.plugin.compose") version "2.5.0"
}

// The app and the server it ships with carry one number, set in
// gradle.properties. A test build passes its own, below the first release.
val release = findProperty("bombvaultVersion") as String
val (major, minor, patch) = release.split(".").map { it.toInt() }

android {
    namespace = "bombvault.halleluja.design"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "bombvault.halleluja.design"
        // From 29 a certificate can be read back from an SSL error, which is
        // what pinning a self-signed server needs.
        minSdk = 29
        targetSdk = 36
        versionCode = major * 10000 + minor * 100 + patch
        versionName = release
        testInstrumentationRunner = "bombvault.halleluja.design.RecordsInstrumentation"
        manifestPlaceholders["appLabel"] = "@string/app_name"
        // A test copy sits beside the app from the store, which would
        // otherwise update a test build away.
        if (findProperty("bombvaultTestCopy") == "true") {
            applicationIdSuffix = ".test"
            manifestPlaceholders["appLabel"] = "BombVault Test"
        }
    }

    // A committed debug key keeps test builds updatable across machines. It is
    // Android's published debug key and grants nothing.
    signingConfigs {
        getByName("debug") {
            storeFile = rootProject.file("debug.keystore")
            storePassword = "android"
            keyAlias = "androiddebugkey"
            keyPassword = "android"
        }
        create("release") {
            val store = System.getenv("ANDROID_KEYSTORE")
            if (store != null) {
                storeFile = file(store)
                storePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("ANDROID_KEY_ALIAS")
                keyPassword = System.getenv("ANDROID_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            // Without the key a release build is a local test build, and an
            // unsigned APK does not install. The release workflow refuses a
            // debug-signed result. One line, because F-Droid strips signing
            // lines one at a time before it builds.
            val key = if (System.getenv("ANDROID_KEYSTORE") != null) "release" else "debug"
            signingConfig = signingConfigs.getByName(key)
        }
    }

    // The engine, restic and rclone are programs, not libraries. Android runs
    // them from the folder it unpacks the libraries into, which a compressed
    // page-aligned APK would not provide.
    packaging {
        jniLibs {
            useLegacyPackaging = true
            // Gradle would strip them with whichever NDK the machine has, and
            // F-Droid's build has to match ours byte for byte.
            keepDebugSymbols += "**/*.so"
        }
    }

    // F-Droid ships our signed APK and refuses one that carries the
    // dependency metadata block, which only Google can read. The bundle for
    // Play keeps it.
    dependenciesInfo {
        includeInApk = false
    }

    // The news in the app are the notes of the releases.
    sourceSets["main"].assets.srcDir("../../internal/releasenotes/notes")

    buildFeatures {
        compose = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlin {
        compilerOptions {
            jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        }
    }
}

// Without the engine the app would build and install, and do nothing.
val engine = file("src/main/jniLibs/arm64-v8a/libbombvault.so")
tasks.matching { it.name == "preReleaseBuild" }.configureEach {
    doFirst { check(engine.exists()) { "Run scripts/build-phone-engine.sh before a release build." } }
}

dependencies {
    implementation("com.github.junkerderprovinz:glimstone:v5.4.10")
    implementation(platform("androidx.compose:compose-bom:2026.12.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.activity:activity-compose:1.13.1")
    implementation("androidx.core:core-ktx:1.20.0")
    implementation("androidx.activity:activity-ktx:1.13.1")
    implementation("androidx.webkit:webkit:1.18.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    // The relay is a WebSocket, which the platform has no client for.
    implementation("com.squareup.okhttp3:okhttp:5.5.1")
    // Ed25519, which the members of a group sign with, from Android 10 on.
    implementation("org.bouncycastle:bcprov-jdk18on:1.87")
    // age, so the file matches the one ArrowLoop writes.
    implementation("com.github.android-password-store:kage:0.8.0") {
        // bcprov-jdk18on above carries the same classes.
        exclude(group = "org.bouncycastle", module = "bcprov-jdk15to18")
    }

    // Runs commands as the shell user for a phone without root, when the
    // person started Shizuku. Apache-2.0.
    implementation("dev.rikka.shizuku:api:13.1.5")
    implementation("dev.rikka.shizuku:provider:13.1.5")

    testImplementation("junit:junit:4.13.2")
    // Android's own org.json is a stub outside a device.
    testImplementation("org.json:json:20250517")
}
