package io.claimtag.inside

import com.intellij.codeHighlighting.Pass
import com.intellij.codeInsight.daemon.impl.DaemonCodeAnalyzerEx
import com.intellij.codeInsight.daemon.impl.DaemonCodeAnalyzerImpl
import com.intellij.codeInsight.daemon.impl.EditorTracker
import com.intellij.codeInsight.daemon.impl.HighlightInfo
import com.intellij.codeInsight.daemon.impl.ShowIntentionsPass
import com.intellij.codeInsight.intention.IntentionAction
import com.intellij.codeInsight.intention.impl.ShowIntentionActionsHandler
import com.intellij.ide.PowerSaveMode
import com.intellij.ide.impl.ProjectUtil
import com.intellij.lang.annotation.HighlightSeverity
import com.intellij.openapi.actionSystem.ActionManager
import com.intellij.openapi.actionSystem.ActionPlaces
import com.intellij.openapi.actionSystem.ActionUiKind
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.actionSystem.CommonDataKeys
import com.intellij.openapi.actionSystem.ToggleAction
import com.intellij.openapi.actionSystem.ex.ActionUtil
import com.intellij.openapi.actionSystem.impl.SimpleDataContext
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.application.ModernApplicationStarter
import com.intellij.openapi.command.WriteCommandAction
import com.intellij.openapi.editor.Editor
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.fileEditor.FileEditor
import com.intellij.openapi.fileEditor.FileEditorManager
import com.intellij.openapi.fileEditor.OpenFileDescriptor
import com.intellij.openapi.module.ModuleManager
import com.intellij.openapi.project.Project
import com.intellij.openapi.roots.ModuleRootModificationUtil
import com.intellij.openapi.ui.TestDialog
import com.intellij.openapi.ui.TestDialogManager
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.wm.StatusBarWidget
import com.intellij.openapi.wm.StatusBarWidgetFactory
import com.intellij.platform.backend.documentation.DocumentationTargetProvider
import com.intellij.psi.PsiDocumentManager
import com.intellij.psi.PsiFile
import com.intellij.ui.EditorNotificationPanel
import com.intellij.ui.EditorNotificationProvider
import com.intellij.ui.HyperlinkLabel
import com.intellij.util.ui.UIUtil
import io.claimtag.jetbrains.Settings
import java.io.File
import java.nio.file.Files
import java.nio.file.Path
import java.util.concurrent.atomic.AtomicBoolean
import java.util.function.Function
import javax.swing.JComponent
import kotlin.concurrent.thread
import kotlin.system.exitProcess

// Inside uses the plugin in a real IDE that has no window: it opens files,
// types, takes the fixes that Alt+Enter offers, saves. packaging/test-jetbrains.sh
// starts it. What it finds goes into the file REPORT.
class Inside : ModernApplicationStarter() {
    private val folder = Path.of(System.getenv("PROJECT"))
    private val claimtag = System.getenv("CLAIMTAG")
    private val first = "STRIPE_KEY" to System.getenv("FIRST")
    private val second = "DB_PASSWORD" to System.getenv("SECOND")
    private lateinit var project: Project

    override suspend fun start(args: List<String>) {
        val report = File(System.getenv("REPORT"))
        var failed = 0
        Thread {
            try {
                project = ProjectUtil.openOrImport(folder, null, true) ?: error("the project did not open")
                for ((name, step) in steps) {
                    val problem = runCatching(step).exceptionOrNull()
                    report.appendText(if (problem == null) "ok    $name\n" else "FAIL  $name: $problem\n${problem.stackTrace.take(12).joinToString("\n") { "        $it" }}\n")
                    if (problem != null) failed++
                }
                report.appendText("== $failed failed\n")
            } catch (e: Throwable) {
                failed++
                report.appendText("FAIL  $e\n${e.stackTrace.take(20).joinToString("\n") { "        $it" }}\n")
            }
            Runtime.getRuntime().halt(if (failed == 0) 0 else 1)
        }.start()
    }

    // ---- what a user does

    private fun <T> onScreen(what: () -> T): T {
        var result: Result<T>? = null
        ApplicationManager.getApplication().invokeAndWait { result = runCatching(what) }
        return result!!.getOrThrow()
    }

    private fun show(name: String, text: String): Editor {
        val file = folder.resolve(name)
        Files.createDirectories(file.parent)
        Files.writeString(file, text)
        return onScreen {
            val v = LocalFileSystem.getInstance().refreshAndFindFileByNioFile(file) ?: error("no file $name")
            val editor = FileEditorManager.getInstance(project).openTextEditor(OpenFileDescriptor(project, v), true) ?: error("no editor for $name")
            // Without a window no editor is in front of anybody, and the IDE
            // looks only at those that are.
            val tracker = EditorTracker.getInstance(project)
            tracker.javaClass.getDeclaredMethod("updateLocalActiveEditors", List::class.java).apply { isAccessible = true }.invoke(tracker, listOf(editor))
            editor
        }
    }

    private fun psi(editor: Editor): PsiFile =
        ApplicationManager.getApplication().runReadAction<PsiFile> { PsiDocumentManager.getInstance(project).getPsiFile(editor.document) ?: error("no PSI file") }

    private fun write(editor: Editor, text: String) = onScreen {
        WriteCommandAction.runWriteCommandAction(project) { editor.document.setText(text) }
        PsiDocumentManager.getInstance(project).commitAllDocuments()
    }

    private fun text(editor: Editor): String = onScreen { editor.document.text }
    private fun onDisk(name: String): String = Files.readString(folder.resolve(name))

    /**
     * Saves with [save] and waits until the file holds what it should. The IDE can
     * still be writing when a save has returned: a look right after it finds the old
     * text now and then, or an empty file. What must [never] stand in the file is
     * looked for all the time, from before the save until the end.
     */
    private fun saved(name: String, want: String, never: String? = null, save: () -> Unit) {
        val done = AtomicBoolean()
        val seen = AtomicBoolean()
        val watch = thread {
            while (!done.get()) if (never != null && never in runCatching { onDisk(name) }.getOrDefault("")) seen.set(true)
        }
        try {
            onScreen(save)
            until("$name holds what was saved", 10) { onDisk(name).takeIf { it == want } }
        } finally {
            done.set(true)
            watch.join()
        }
        check(!seen.get()) { "$name held an original for a moment" }
    }

    /** The plugin's marks: severity, the text that is marked, and what is said about it. */
    private fun marks(editor: Editor): List<Triple<HighlightSeverity, String, HighlightInfo>> = onScreen {
        val text = editor.document.text
        DaemonCodeAnalyzerImpl.getHighlights(editor.document, HighlightSeverity.WEAK_WARNING, project)
            .filter { info -> info.description?.let { "original of" in it || "looks like a secret" in it || "claimtag" in it } == true }
            .sortedBy { it.actualStartOffset } // where it stands now, after what was typed since
            .map { Triple(it.severity, text.substring(it.actualStartOffset, it.actualEndOffset), it) }
    }

    private fun <T> until(what: String, seconds: Int = 30, look: () -> T?): T {
        val end = System.currentTimeMillis() + seconds * 1000
        while (true) {
            look()?.let { return it }
            check(System.currentTimeMillis() < end) { "waited $seconds s for: $what" }
            Thread.sleep(50)
        }
    }

    private fun marked(editor: Editor, vararg want: Pair<HighlightSeverity, String>) {
        var seen: Any? = null
        runCatching {
            until("the marks") {
                val now = marks(editor).map { it.first to it.second }
                seen = now
                if (now == want.toList()) true else null
            }
        }.onFailure { error("in ${psi(editor).name} (${psi(editor).fileType.name}) marked is $seen, and not ${want.toList()}: ${it.message}") }
    }

    /** What Alt+Enter offers at a place, of the plugin's. */
    private fun fixes(editor: Editor, at: Int): List<IntentionAction> {
        val file = psi(editor)
        onScreen { editor.caretModel.moveToOffset(at) }
        val actions = ApplicationManager.getApplication().runReadAction<ShowIntentionsPass.IntentionsInfo> { ShowIntentionsPass.getActionsToShow(editor, file) }
        return (actions.errorFixesToShow + actions.inspectionFixesToShow + actions.intentionsToShow).map { it.action }.filter { it.familyName == "Claimtag" }
    }

    private fun take(editor: Editor, action: IntentionAction) = onScreen {
        ShowIntentionActionsHandler.chooseActionAndInvoke(psi(editor), editor, action, action.text)
    }

    private fun claimtag(vararg args: String, passphrase: Boolean = false): String {
        val command = if (passphrase) listOf("sh", "-c", "exec \"$0\" \"$@\" --passphrase-fd 3 3</tmp/pass", claimtag, *args) else listOf(claimtag, *args)
        val p = ProcessBuilder(command).redirectErrorStream(true).start()
        p.outputStream.close()
        val out = p.inputStream.bufferedReader().readText()
        check(p.waitFor() == 0) { "claimtag ${args.first()}: $out" }
        return out
    }

    private fun maskOf(name: String): String =
        claimtag("list").lines().firstNotNullOf { line -> if (line.startsWith("$name ")) MASK.find(line)?.value else null }

    private fun widget(): String = onScreen {
        val factory = StatusBarWidgetFactory.EP_NAME.extensionList.single { it.id == "io.claimtag.status" }
        (factory.createWidget(project) as StatusBarWidget.TextPresentation).getText()
    }

    /** What the plugin puts above the text of a file. */
    private fun banner(name: String): EditorNotificationPanel? {
        val file = LocalFileSystem.getInstance().findFileByNioFile(folder.resolve(name))!!
        val provider = EditorNotificationProvider.EP_NAME.getExtensions(project).single { it.javaClass.name.startsWith("io.claimtag") }
        val make = ApplicationManager.getApplication().runReadAction<Function<in FileEditor, out JComponent?>?> { provider.collectNotificationData(project, file) }
        return onScreen { make?.apply(FileEditorManager.getInstance(project).getSelectedEditor(file)!!) as EditorNotificationPanel? }
    }

    private fun event(): AnActionEvent {
        val context = SimpleDataContext.builder().add(CommonDataKeys.PROJECT, project).build()
        return AnActionEvent.createEvent(context, null, ActionPlaces.MAIN_MENU, ActionUiKind.NONE, null)
    }

    private val error = HighlightSeverity.ERROR
    private val warning = HighlightSeverity.WARNING

    private val steps: List<Pair<String, () -> Unit>> = listOf(
        "the status bar shows the number of secrets" to {
            until<String>("claimtag: 2, and not ${widget()}") { widget().takeIf { it == "claimtag: 2" } }
        },
        "marks the originals in every kind of file" to {
            onScreen {
                Files.createDirectories(folder.resolve("src"))
                val src = LocalFileSystem.getInstance().refreshAndFindFileByNioFile(folder.resolve("src"))!!
                ModuleRootModificationUtil.updateModel(ModuleManager.getInstance(project).modules.first()) { model ->
                    val content = model.contentEntries.firstOrNull() ?: model.addContentEntry(src.parent)
                    content.addSourceFolder(src, false)
                }
            }
            // In many of these languages the text is full of errors, as it is while somebody types.
            for (name in listOf("a.conf", ".env", "src/Main.java", "page.html", "data.json", "deep/er/x.unknown", "noextension", "notes.md", "a.ts", "a.py", "q.sql", "a.xml", "compose.yaml")) {
                val editor = show(name, "// \"${first.second}\"\n\nx\n")
                marked(editor, error to first.second)
                check(first.first in marks(editor).single().third.description) { "the name is missing" }
            }
        },
        "says above the text what stands in a file that the IDE does not analyse" to {
            // A Java file outside of a source folder, and a build script that it has not loaded.
            for (name in listOf("Outside.java", "build.gradle.kts")) {
                val editor = show(name, "// \"${first.second}\"\nx\n")
                val panel = banner(name) ?: error("$name: there is nothing above the text")
                check(panel.text == "claimtag: in this file there is an original of the vault (line 1). Whoever reads the file has it.") { panel.text }
                write(editor, "// ${second.second}\n// ${first.second}\n")
                val now = banner(name) ?: error("$name: there is nothing above the text any more")
                check("2 originals of the vault (lines 1, 2)" in now.text) { now.text }
                onScreen { UIUtil.findComponentsOfType(now, HyperlinkLabel::class.java).single { it.text == "Put the masks in" }.doClick() }
                check(text(editor) == "// ${maskOf(second.first)}\n// ${maskOf(first.first)}\n") { text(editor) }
                check(banner(name) == null) { "it still says something" }
            }
            // A file of 3 MB is too large for the checks of the IDE.
            show("large.log", "a line without anything in it\n".repeat(100_000) + first.second)
            check(banner("large.log")?.text?.contains("(line 100001)") == true) { "large.log: ${banner("large.log")?.text}" }
            // Where there are marks there is no such line.
            show("a.conf", first.second)
            check(banner("a.conf") == null) { "marks and a line above the text" }
            onScreen { PowerSaveMode.setEnabled(true) }
            check(banner("a.conf") != null) { "nothing is said in Power Save Mode" }
            onScreen { PowerSaveMode.setEnabled(false) }
        },
        "follows what is typed" to {
            val editor = show("typed.conf", "a = 1\n")
            marked(editor)
            write(editor, "a = 1\nb = ${second.second}\n")
            marked(editor, error to second.second)
            write(editor, "a = ${first.second}\nb = ${second.second}\n")
            marked(editor, error to first.second, error to second.second)
            write(editor, "a = 1\n\n\nb = ${second.second}\n")
            marked(editor, error to second.second)
            write(editor, "a = 1\nb = 2\n")
            marked(editor)
        },
        "says when it does not mark all" to {
            val editor = show("many.conf", (first.second + "\n").repeat(510))
            until<Boolean>("500 marks") { if (marks(editor).count { it.second == first.second } == 500) true else null }
            until<Boolean>("the line above the text") {
                if (onScreen { DaemonCodeAnalyzerEx.getInstanceEx(project).hasFileLevelHighlights(Pass.EXTERNAL_TOOLS, psi(editor)) }) true else null
            }
        },
        "puts the mask in with Alt+Enter" to {
            val editor = show("fix.conf", "k = ${first.second}\np = ${second.second}\n")
            marked(editor, error to first.second, error to second.second)
            val offered = fixes(editor, 8)
            check(offered.map { it.text } == listOf("Replace with the mask of ${first.first}", "Replace all 2 originals in this file with their masks")) { "offered: ${offered.map { it.text }}" }
            take(editor, offered[0])
            check(text(editor) == "k = ${maskOf(first.first)}\np = ${second.second}\n") { text(editor) }
            marked(editor, error to second.second)
        },
        "puts all masks in with Alt+Enter" to {
            val editor = show("all.conf", "k = ${first.second}\np = ${second.second}\n")
            marked(editor, error to first.second, error to second.second)
            take(editor, fixes(editor, 8).last())
            check(text(editor) == "k = ${maskOf(first.first)}\np = ${maskOf(second.first)}\n") { text(editor) }
            marked(editor)
        },
        "marks what looks like a secret, and stores it" to {
            val unknown = "ghp_" + "FAKE4f8Kq2ZxW7pLm9Tn3bV5cR1yH6uJ0dSe"
            val editor = show("new.yaml", "token: $unknown\n")
            marked(editor, warning to unknown)
            val offered = fixes(editor, 12)
            check(offered.map { it.text } == listOf("Put it into the vault as GITHUB_TOKEN, and its mask here")) { "offered: ${offered.map { it.text }}" }
            // To be shown what it would do must not do it.
            onScreen { offered[0].generatePreview(project, editor, psi(editor)) }
            check("GITHUB_TOKEN" !in claimtag("list")) { "looking at the fix has stored the value" }
            take(editor, offered[0])
            until("the mask is in the file") { text(editor).takeIf { Regex("token: ${MASK.pattern}\n").matches(it) } }
            check(text(editor) == "token: ${maskOf("GITHUB_TOKEN")}\n") { text(editor) }
            marked(editor)
        },
        "leaves alone what the vault does not know, when it is told to" to {
            val unknown = "npm_" + "FAKEabcdefghijklmnopqrstuvwxyz012345"
            val editor = show("switch.conf", "$unknown ${first.second}\n")
            marked(editor, warning to unknown, error to first.second)
            val action = ActionManager.getInstance().getAction("io.claimtag.MarkUnknown") as ToggleAction
            check(action.isSelected(event())) { "it is not on at first" }
            onScreen { ActionUtil.performAction(action, event()) }
            marked(editor, error to first.second)
            onScreen { ActionUtil.performAction(action, event()) }
            marked(editor, warning to unknown, error to first.second)
        },
        "says what a mask stands for" to {
            val mask = maskOf(first.first)
            val editor = show("hover.conf", "# x\nkey = $mask # y\n")
            fun says(at: Int) = ApplicationManager.getApplication().runReadAction<List<String>> {
                DocumentationTargetProvider.EP_NAME.extensionList.filter { it.javaClass.name.startsWith("io.claimtag") }
                    .flatMap { it.documentationTargets(psi(editor), at) }.map { it.computePresentation().presentableText }
            }
            check(says(20) == listOf("claimtag mask for ${first.first}")) { says(20) }
            check(says(1).isEmpty() && says(6).isEmpty()) { "it says something about other text" }
        },
        "puts the masks in on every save" to {
            val masked = "a = 1\nb = ${maskOf(second.first)}\n"
            val action = ActionManager.getInstance().getAction("io.claimtag.MasksOnSave") as ToggleAction
            // Off at first.
            var editor = show("off.conf", "a = 1\n")
            write(editor, "a = 1\nb = ${second.second}\n")
            // Not changed: nobody has asked for that.
            saved("off.conf", "a = 1\nb = ${second.second}\n") { FileDocumentManager.getInstance().saveDocument(editor.document) }
            onScreen { ActionUtil.performAction(action, event()) }
            check(action.isSelected(event())) { "the menu entry is not ticked" }
            for (k in 0 until 40) {
                editor = show("saved$k.conf", "a = 1\n")
                write(editor, "a = 1\nb = ${second.second}\n")
                saved("saved$k.conf", masked, never = second.second) {
                    if (k % 2 == 0) FileDocumentManager.getInstance().saveDocument(editor.document) else FileDocumentManager.getInstance().saveAllDocuments()
                }
                check(text(editor) == masked) { "in the editor $k: ${text(editor)}" }
            }
            // What only looks like a secret is left alone.
            editor = show("unknown.conf", "a = 1\n")
            val unknown = "npm_" + "FAKEabcdefghijklmnopqrstuvwxyz012345"
            write(editor, "t = $unknown\n")
            saved("unknown.conf", "t = $unknown\n") { FileDocumentManager.getInstance().saveDocument(editor.document) }
            onScreen { ActionUtil.performAction(action, event()) }
            check(!action.isSelected(event())) { "the menu entry is still ticked" }
        },
        "looks again when the vault is locked and opened" to {
            val editor = show("lock.conf", "STRIPE = ${first.second}\nplain ${second.second}\n")
            marked(editor, error to first.second, error to second.second)
            claimtag("lock")
            until("claimtag: locked") { widget().takeIf { it == "claimtag: locked" } }
            // Now only the format of the one tells it apart.
            marked(editor, warning to first.second)
            claimtag("unlock", passphrase = true)
            // The status bar needs a moment. A save must not.
            Settings.masksOnSave = true
            val at = show("at-once.conf", "a = 1\n")
            write(at, "b = ${second.second}\n")
            saved("at-once.conf", "b = ${maskOf(second.first)}\n", never = second.second) { FileDocumentManager.getInstance().saveDocument(at.document) }
            Settings.masksOnSave = false
            show("lock.conf", "STRIPE = ${first.second}\nplain ${second.second}\n")
            until("claimtag: 3") { widget().takeIf { it == "claimtag: 3" } }
            marked(editor, error to first.second, error to second.second)
        },
        "writes the ignore files after a yes" to {
            TestDialogManager.setTestDialog(TestDialog.OK)
            Files.writeString(folder.resolve(".env"), "A=1\n")
            onScreen { ActionUtil.performAction(ActionManager.getInstance().getAction("io.claimtag.IgnoreSync"), event()) }
            until<Path>(".geminiignore") { folder.resolve(".geminiignore").takeIf { Files.exists(it) } }
        },
    )

    private companion object {
        val MASK = Regex("ctag_[a-z2-7]{26}")
    }
}
