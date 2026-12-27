package io.claimtag.jetbrains

import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnAction
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.components.service
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.Project
import com.intellij.openapi.ui.Messages
import java.util.concurrent.TimeUnit

// Tools | Claimtag | Write Ignore Files.
//
// It runs "claimtag ignore sync" for the project. The command-line tool
// first only says what it would write. The files are written after a yes.
class IgnoreSyncAction : AnAction(), DumbAware {
    // Tells the IDE that update() below is cheap enough for a background thread.
    override fun getActionUpdateThread() = ActionUpdateThread.BGT

    override fun update(e: AnActionEvent) {
        e.presentation.isEnabled = e.project?.basePath != null
    }

    override fun actionPerformed(e: AnActionEvent) {
        val project = e.project ?: return
        val folder = project.basePath ?: return
        val app = ApplicationManager.getApplication()
        // Running a program is slow work, so it leaves the window's thread ...
        app.executeOnPooledThread {
            val preview = run(listOf("ignore", "sync", "--project", folder))
            // ... and comes back to it to show a dialog.
            app.invokeLater {
                if (!preview.contains("Nothing was written")) {
                    notify(project, preview)
                    return@invokeLater
                }
                val answer = Messages.showOkCancelDialog(project, preview, "Claimtag: Write the Ignore Files?", "Write", "Cancel", null)
                if (answer == Messages.OK) {
                    app.executeOnPooledThread {
                        val done = run(listOf("ignore", "sync", "--project", folder, "--yes"))
                        notify(project, done.lines().takeLast(6).joinToString("\n"))
                    }
                }
            }
        }
    }

    private fun run(arguments: List<String>): String = try {
        val process = ProcessBuilder(listOf(service<Checker>().program()!!.path) + arguments).redirectErrorStream(true).start()
        process.outputStream.close() // the tool must not wait for an answer on its input
        val out = process.inputStream.bufferedReader().readText()
        if (!process.waitFor(15, TimeUnit.SECONDS)) process.destroy()
        out.trim()
    } catch (ex: Exception) {
        "claimtag could not run. Is the claimtag command installed?"
    }

    private fun notify(project: Project, text: String) {
        NotificationGroupManager.getInstance().getNotificationGroup("Claimtag")
            .createNotification(text.take(800), NotificationType.INFORMATION)
            .notify(project)
    }
}
