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
    }
}

// GlimStone for Compose sits beside this repository until it has a release.
includeBuild("../../gs-compose/packages/compose")

rootProject.name = "BombVault"
include(":app")
