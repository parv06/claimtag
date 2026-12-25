# claimtag for JetBrains IDEs

Works with the claimtag vault on the same machine. It depends on the platform module only, so it loads in IntelliJ IDEA, PyCharm, GoLand, WebStorm and the other IDEs built on the IntelliJ Platform (2026.3 and newer).

- **Hover over a mask** to see which secret it stands for and where the vault may send the original.
- **A warning** appears where a secret the vault knows is written in clear, with the quick fix **Replace with mask** (Alt+Enter).
- **The status bar** shows whether the vault is unlocked, locked or not running.
- **Tools | Claimtag: Write Ignore Files** runs `claimtag ignore sync` for the project and shows the change before anything is written.

The plugin stores no secret and never asks the vault for one. To check an open file it sends the file's text to the vault service on this machine, over its local socket. Nothing goes anywhere else.

Limits: files over 1 MB are not checked; only secrets already in the vault are found; nothing is checked while the vault is locked.

## Where things are

| File | What it is |
| --- | --- |
| `Logic.kt` | Everything that needs no IDE: finding where a text and its masked version differ, the hover text, the status text. Covered by `LogicTest` |
| `VaultClient.kt`, `Json.kt` | The conversation with the vault over its socket. Covered by `VaultClientTest`, against a real vault with fake secrets |
| `VaultCache.kt` | Asks the vault every 15 seconds in the background, so the editor never waits |
| `OriginalAnnotator.kt` | The warning and its quick fix |
| `MaskDocumentationProvider.kt` | The hover |
| `VaultStatusWidget.kt` | The status bar text |
| `IgnoreSyncAction.kt` | The menu entry |
| `META-INF/plugin.xml` | Tells the IDE about each of the above |

## Build

    ./gradlew test           # unit tests
    ./gradlew verifyPlugin   # JetBrains' Plugin Verifier
    ./gradlew buildPlugin    # build/distributions/claimtag-jetbrains-0.1.0.zip

The first run downloads the IDE the plugin is compiled against (about 1.5 GB) and, if the machine has no Java compiler, a JDK.

Install: Settings, Plugins, the gear menu, "Install Plugin from Disk".

Plugin Verifier 1.411 against IntelliJ IDEA 2026.3.2 (build 263.9005.84): **Compatible**, with 2 uses of a deprecated method. Both are the same method, `StatusBarWidget.getPresentation(PlatformType)`: the plugin's code does not call it; the Kotlin compiler writes a forwarding copy of it into every class that implements the interface.

Not tested: the plugin was not run inside an IDE. The unit tests cover the logic and the vault client; the classes that touch the IDE are checked by the compiler and the Plugin Verifier only.
