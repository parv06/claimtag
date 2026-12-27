package io.claimtag.jetbrains

import com.intellij.codeInsight.daemon.DaemonCodeAnalyzer
import com.intellij.ide.PowerSaveMode
import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.Disposable
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.command.WriteCommandAction
import com.intellij.openapi.components.Service
import com.intellij.openapi.editor.Document
import com.intellij.openapi.editor.EditorFactory
import com.intellij.openapi.editor.event.DocumentEvent
import com.intellij.openapi.editor.event.DocumentListener
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.progress.ProgressManager
import com.intellij.openapi.project.Project
import com.intellij.openapi.project.ProjectManager
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.ui.EditorNotifications
import com.intellij.util.Alarm
import com.intellij.util.EnvironmentUtil
import com.intellij.util.concurrency.AppExecutorUtil
import java.io.File
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

// Checker keeps "claimtag lsp" running and asks it about texts.
//
// "@Service" makes the IDE create one of these for the whole application the
// first time some code asks for it. It keeps no text and no secret.
@Service(Service.Level.APP)
class Checker : Disposable {
    // "@Volatile": written by the timer's thread, read by the editor's threads.
    @Volatile var status: VaultState? = null
        private set
    @Volatile private var server: LanguageServer? = null

    // Every 15 seconds: is the program there, and how is the vault? Only this
    // starts the program, so nothing in the editor waits for that.
    private val timer: ScheduledFuture<*> =
        AppExecutorUtil.getAppScheduledExecutorService().scheduleWithFixedDelay({ runCatching { refresh() } }, 0, 15, TimeUnit.SECONDS)

    /** Ends the program and starts it with the settings as they are now. */
    fun startAgain() {
        ApplicationManager.getApplication().executeOnPooledThread {
            server?.close()
            refresh()
        }
    }

    fun program(): File? = Logic.findProgram(EnvironmentUtil.getEnvironmentMap())

    private fun start(): LanguageServer? {
        val environment = EnvironmentUtil.getEnvironmentMap() + if (Settings.markUnknown) emptyMap() else mapOf("CLAIMTAG_HIDE_UNKNOWN" to "off")
        return program()?.let { runCatching { LanguageServer(it, environment, ::say) }.getOrNull() }
    }

    @Synchronized
    private fun refresh() {
        val started = server?.alive != true
        if (started) server = start()
        val now = server?.status()
        val changed = now != status || started && now != null
        status = now
        if (!changed) return
        // What is marked depends on the vault, so the open files are checked again.
        for (project in projects()) {
            DaemonCodeAnalyzer.getInstance(project).restart("claimtag: the vault changed")
            EditorNotifications.getInstance(project).updateAllNotifications()
        }
    }

    // The IDE asks for the marks again after each change of a text, but not for
    // the line above it.
    private val rest = Alarm(Alarm.ThreadToUse.POOLED_THREAD, this)
    private fun changed(document: Document) {
        val file = FileDocumentManager.getInstance().getFile(document) ?: return
        rest.cancelAllRequests()
        rest.addRequest({ projects().forEach { EditorNotifications.getInstance(it).updateNotifications(file) } }, 500)
    }

    init {
        EditorFactory.getInstance().eventMulticaster.addDocumentListener(object : DocumentListener {
            override fun documentChanged(event: DocumentEvent) = changed(event.document)
        }, this)
        ApplicationManager.getApplication().messageBus.connect(this).subscribe(PowerSaveMode.TOPIC, PowerSaveMode.Listener {
            projects().forEach { EditorNotifications.getInstance(it).updateAllNotifications() }
        })
    }

    private fun projects() = ProjectManager.getInstance().openProjects.filter { !it.isDisposed }

    // While these two wait, the IDE may be unable to change any text.
    // checkCanceled ends the waiting when somebody wants to type, by an
    // exception that the IDE knows.

    /** Null when nobody could look. */
    fun look(address: String, text: String): Looked? = server?.look(address, text, ProgressManager::checkCanceled)

    fun hover(address: String, text: String, at: Place): String? = server?.hover(address, text, at, ProgressManager::checkCanceled)

    /** The changes that put the masks in. Null when there was no answer in time. */
    fun masks(address: String, text: String): List<Change>? {
        val running = server?.takeIf { it.alive } ?: return emptyList() // the status bar says that it is not there
        return running.masks(address, text)
    }

    /** Has a value stored in the vault, and its mask put into the document. */
    fun store(project: Project, document: Document, address: String, text: String, command: Map<*, *>) {
        ApplicationManager.getApplication().executeOnPooledThread {
            server?.run(address, text, command) { changes ->
                var made = false
                // The document belongs to the window's thread, and must still
                // be the one that was looked at.
                ApplicationManager.getApplication().invokeAndWait {
                    if (project.isDisposed || document.text != text || !document.isWritable) return@invokeAndWait
                    WriteCommandAction.runWriteCommandAction(project, "Put the Mask in", "Claimtag", { Logic.apply(document, changes) })
                    made = true
                }
                made
            }
        }
    }

    fun say(warning: Boolean, text: String) {
        NotificationGroupManager.getInstance().getNotificationGroup("Claimtag")
            .createNotification("claimtag: $text", if (warning) NotificationType.WARNING else NotificationType.INFORMATION)
            .notify(null)
    }

    // The IDE calls this when it shuts down or the plugin is unloaded.
    override fun dispose() {
        timer.cancel(false)
        server?.close()
    }

    companion object {
        /** The address under which the server is told about a file. */
        fun addressOf(file: VirtualFile): String = Logic.address(file.path.takeIf { file.isInLocalFileSystem }, file.name)
    }
}
