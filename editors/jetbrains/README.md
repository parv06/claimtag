# claimtag for JetBrains IDEs

Finds secrets in open files while you write, and puts masks in their place. Works with the claimtag vault on the same machine. It depends on the platform module only, so it loads in IntelliJ IDEA, PyCharm, GoLand, WebStorm and the other IDEs built on the IntelliJ Platform (2026.3 and newer).

- **An error at a value** (red): the original of a secret from your vault stands there, in clear or in an encoding such as base64. The quick fix **Replace with the mask of NAME** (Alt+Enter) puts its mask there.
- **A warning at a value** (yellow): it looks like a secret, and the vault does not know it. The quick fix **Put it into the vault as NAME, and its mask here** stores it and replaces every copy in the file.
- **A line above the text** says the same for a file that the IDE does not check: a Java file outside of a source folder, a build script that it has not loaded yet, a file of more than 2.5 MB, any file in Power Save Mode.
- **The pointer on a mask** (`ctag_…`, or a mask in the shape of a key) shows which secret it stands for and where the vault may send the original.
- **The status bar** shows whether the vault is open, locked or not running.

In the menu **Tools | Claimtag**:

| Entry | |
| --- | --- |
| Masks on Every Save | On: the masks take the place of your vault's originals each time a file is written, by hand or by the IDE itself. It is off at first |
| Mark What Looks Like a Secret | Off: only the vault's own secrets are marked |
| Write Ignore Files | Runs `claimtag ignore sync` for the project, and shows the change before anything is written |

With masks on every save, a program that reads the original from the file will find the mask there instead: it gets the original through `claimtag run` or the broker. Values the vault does not know are never replaced without a click.

## What it needs

The `claimtag` program, which comes with the vault. The plugin looks for it on the `PATH` and in the folders the installers use. It starts `claimtag lsp` and shows what that says.

The plugin stores no secret and is never given one from the vault: what comes back from the program are names, places and masks. The text of an open file goes to the claimtag programs on this machine, and nowhere else. A project cannot change the plugin's settings.

## Limits

- The mark appears after the value is in the file. An AI assistant that sends the open file along may have sent it by then. The plugin helps you; it does not stop an AI tool. The hooks and the gate of claimtag do that.
- The IDE keeps earlier versions of a file in its local history, with what was in them.
- Files over 8 MB are not looked at, and the IDE shows only the beginning of files over 20 MB. While the vault is locked, only what looks like a secret is marked.
- With Remote Development the plugin runs where the project is, and uses a vault there.

## Where things are

| File | What it is |
| --- | --- |
| `LanguageServer.kt`, `Json.kt` | The conversation with `claimtag lsp`. `LanguageServerTest` holds it with the real program and a real vault with fake secrets |
| `Logic.kt` | Everything that needs no IDE: places and offsets, the program's place, texts. Covered by `LogicTest` |
| `Checker.kt` | Keeps the program running, and asks every 15 seconds how the vault is |
| `OriginalAnnotator.kt` | The marks and their quick fixes |
| `Banner.kt` | The line above the text |
| `MasksOnSave.kt`, `Settings.kt` | Masks on every save, and the two switches |
| `MaskDocumentationProvider.kt` | What a mask stands for |
| `VaultStatusWidget.kt` | The status bar text |
| `IgnoreSyncAction.kt` | The ignore files |
| `META-INF/plugin.xml` | Tells the IDE about each of the above |
| `src/inside/` | A second plugin that uses the first one inside the IDE, for `packaging/test-jetbrains.sh`. It is in no package |

## Build

    ./gradlew test           # unit tests, against the programs in ../../bin
    ./gradlew verifyPlugin   # JetBrains' Plugin Verifier
    ./gradlew buildPlugin    # build/distributions/claimtag-jetbrains-0.1.0.zip

The first run downloads the IDE the plugin is compiled against (about 1.5 GB) and, if the machine has no Java compiler, a JDK.

Install: Settings, Plugins, the gear menu, "Install Plugin from Disk".

## How it was tested

`sh packaging/test-jetbrains.sh`, from the top folder, runs the plugin inside the IDE it is compiled against, without a window, in a container without a network and with an empty profile. It opens files of 13 kinds, most of them full of errors, types, takes the quick fixes, stores a value, saves 40 files, locks and opens the vault. That was done with IntelliJ IDEA 2026.3.2 on Linux.

Plugin Verifier 1.411 against IntelliJ IDEA 2026.3.2 (build 263.9005.84): **Compatible**, with 2 uses of a deprecated method. Both are the same method, `StatusBarWidget.getPresentation(PlatformType)`: the plugin's code does not call it; the Kotlin compiler writes a forwarding copy of it into every class that implements the interface.

Not tested: how it looks in a window, the other IDEs, macOS and Windows.
