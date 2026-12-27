package io.claimtag.jetbrains

import com.intellij.codeInsight.daemon.ProblemHighlightFilter
import com.intellij.codeInsight.daemon.impl.analysis.HighlightingLevelManager
import com.intellij.ide.PowerSaveMode
import com.intellij.openapi.command.WriteCommandAction
import com.intellij.openapi.components.service
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.fileEditor.FileEditor
import com.intellij.openapi.fileEditor.OpenFileDescriptor
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.Project
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.psi.PsiManager
import com.intellij.ui.EditorNotificationPanel
import com.intellij.ui.EditorNotificationProvider
import java.util.function.Function
import javax.swing.JComponent

// Banner says above the text what stands in a file when the IDE marks nothing in
// it: a Java file outside of a source folder, a build script that it has not
// loaded yet, a very large file, one for which somebody has turned the checks
// down, any file in Power Save Mode. Passwords stand in those just as well.
class Banner : EditorNotificationProvider, DumbAware {
    // The IDE calls this in the background, and what it returns in the window.
    override fun collectNotificationData(project: Project, file: VirtualFile): Function<in FileEditor, out JComponent?>? {
        val document = FileDocumentManager.getInstance().getDocument(file) ?: return null // a picture, for one
        val psi = PsiManager.getInstance(project).findFile(file) ?: return null
        val marked = ProblemHighlightFilter.shouldHighlightFile(psi) && HighlightingLevelManager.getInstance(project).shouldInspect(psi)
        if (marked && !PowerSaveMode.isEnabled()) return null // OriginalAnnotator is asked
        val text = document.text
        val looked = service<Checker>().look(Checker.addressOf(file), text) ?: return null
        val says = Logic.summary(looked.marks) ?: return null
        val masks = Logic.allMasks(looked.fixes)
        return Function { editor ->
            val status = if (masks.isEmpty()) EditorNotificationPanel.Status.Warning else EditorNotificationPanel.Status.Error
            EditorNotificationPanel(editor, status).apply {
                this.text = says
                looked.marks.firstOrNull { it.hasPlace }?.let { first ->
                    createActionLabel("Show the first") { OpenFileDescriptor(project, file, first.span.start.line, first.span.start.character).navigate(true) }
                }
                if (masks.isNotEmpty()) {
                    createActionLabel("Put the masks in") {
                        WriteCommandAction.runWriteCommandAction(project, "Put the Masks in", "Claimtag", { if (document.text == text) Logic.apply(document, masks) })
                    }
                }
            }
        }
    }
}
