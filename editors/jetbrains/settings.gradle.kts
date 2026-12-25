// Lets Gradle download the Java compiler the build needs (JDK 21) when the
// machine has none. It goes into Gradle's own cache folder.
plugins {
    id("org.gradle.toolchains.foojay-resolver-convention") version "1.0.0"
}

rootProject.name = "claimtag-jetbrains"
