// Build file for the claimtag plugin for JetBrains IDEs.
//
//   ./gradlew test          runs the unit tests
//   ./gradlew verifyPlugin  runs JetBrains' Plugin Verifier against the IDE below
//   ./gradlew buildPlugin   writes build/distributions/claimtag-jetbrains-<version>.zip
//
// Nothing here signs or uploads the plugin.

plugins {
    id("org.jetbrains.kotlin.jvm") version "2.4.21"
    id("org.jetbrains.intellij.platform") version "2.20.1"
}

group = "io.claimtag"
version = "0.1.0"

kotlin {
    jvmToolchain(21)
}

repositories {
    mavenCentral()
    intellijPlatform {
        defaultRepositories()
    }
}

dependencies {
    intellijPlatform {
        // The IDE the plugin is compiled against. The plugin uses the
        // platform module only, so it also loads in PyCharm, GoLand,
        // WebStorm and the other IDEs built on the same platform.
        intellijIdea("2026.3.2")
        pluginVerifier()
    }
    testImplementation("junit:junit:4.13.2")
}

intellijPlatform {
    // The tests are plain unit tests and need no running IDE.
    buildSearchableOptions = false
    instrumentCode = false

    pluginConfiguration {
        ideaVersion {
            sinceBuild = "263"
        }
    }
    pluginVerification {
        ides {
            // Verify against the same IDE the plugin is compiled against.
            create("IU", "2026.3.2")
        }
    }
}

tasks.test {
    useJUnit()
    // Where the Go programs are, for the test that talks to a real vault.
    environment("CLAIMTAG_BIN", System.getenv("CLAIMTAG_BIN") ?: rootDir.resolve("../../bin").path)
}
