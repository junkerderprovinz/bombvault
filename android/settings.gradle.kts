pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositories {
        google()
        mavenCentral()
        // GlimStone for Compose, built from its release tag.
        maven("https://jitpack.io") {
            content { includeModule("com.github.junkerderprovinz", "glimstone") }
        }
    }
}

rootProject.name = "BombVault"
include(":app")
