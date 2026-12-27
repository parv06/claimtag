package io.claimtag.jetbrains

import com.intellij.codeInsight.intention.IntentionAction
import com.intellij.codeInsight.intention.preview.IntentionPreviewInfo
import com.intellij.lang.annotation.AnnotationHolder
import com.intellij.lang.annotation.ExternalAnnotator
import com.intellij.lang.annotation.HighlightSeverity
import com.intellij.openapi.components.service
import com.intellij.openapi.editor.Editor
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.Project
import com.intellij.openapi.util.TextRange
import com.intellij.psi.PsiFile

// OriginalAnnotator marks the vault's originals in an open file, and what looks
// like a secret.
//
// An "external annotator" works in three steps, and the IDE calls each one
// on the right thread:
//   1. collectInformation: quick, on the editor's side. We only copy the text.
//   2. doAnnotate: slow work, in the background. We ask "claimtag lsp".
//   3. apply: back on the editor's side. We place the marks.
//
// "DumbAware" says that it needs no index of the project, so the IDE does not
// wait for one before it calls it.
class OriginalAnnotator : ExternalAnnotator<OriginalAnnotator.Question, OriginalAnnotator.Result>(), DumbAware {
    /** The text that is looked at, and where the server is told that it is from. */
    class Question(val address: String, val text: String)

    class Result(val question: Question, val looked: Looked)

    override fun collectInformation(file: PsiFile): Question? {
        // A file in two languages (a page with a program in it) is there once for
        // each of them. Once is enough.
        val whole = file.viewProvider
        if (file != whole.getPsi(whole.baseLanguage)) return null
        return Question(Checker.addressOf(whole.virtualFile), file.text)
    }

    // Without this the IDE would leave out every file with an error in it, and
    // while somebody types nearly every file has one.
    override fun collectInformation(file: PsiFile, editor: Editor, hasErrors: Boolean): Question? = collectInformation(file)

    override fun doAnnotate(question: Question?): Result? =
        question?.let { q -> service<Checker>().look(q.address, q.text)?.let { Result(q, it) } }

    override fun apply(file: PsiFile, result: Result?, holder: AnnotationHolder) {
        val question = result?.question ?: return
        val lines = Logic.Lines(question.text)
        for (mark in result.looked.marks) {
            val severity = when (mark.severity) {
                1 -> HighlightSeverity.ERROR
                2 -> HighlightSeverity.WARNING
                else -> HighlightSeverity.WEAK_WARNING
            }
            var note = holder.newAnnotation(severity, mark.message)
            if (!mark.hasPlace) {
                note.fileLevel().create() // a line above the text
                continue
            }
            val start = lines.offset(mark.span.start)
            val end = lines.offset(mark.span.end)
            // The file may have changed since step 1; skip a place that no longer exists.
            if (end > file.textLength || start >= end) continue
            note = note.range(TextRange(start, end))
            for (fix in Logic.fixesFor(mark, result.looked.fixes)) {
                note = note.withFix(if (fix.command != null) StoreFix(fix, question) else MaskFix(fix, question))
            }
            note.create()
        }
    }
}

// MaskFix is the quick fix on an original (Alt+Enter): it puts the mask where
// the secret was.
class MaskFix(private val fix: Fix, private val question: OriginalAnnotator.Question) : IntentionAction, DumbAware {
    override fun getText() = fix.title
    override fun getFamilyName() = "Claimtag"

    // The places are those of the text that was looked at. When the text has
    // changed, the IDE is about to ask for new ones.
    override fun isAvailable(project: Project, editor: Editor?, file: PsiFile?) = editor?.document?.text == question.text

    // true: the IDE runs invoke() inside a write action, which a change to a document needs.
    override fun startInWriteAction() = true

    override fun invoke(project: Project, editor: Editor?, file: PsiFile?) {
        val document = editor?.document ?: return
        if (document.text == question.text) Logic.apply(document, fix.changes)
    }
}

// StoreFix is the quick fix on a value that the vault does not know: the server
// puts it into the vault, and then its mask into the file.
class StoreFix(private val fix: Fix, private val question: OriginalAnnotator.Question) : IntentionAction, DumbAware {
    override fun getText() = fix.title
    override fun getFamilyName() = "Claimtag"
    override fun isAvailable(project: Project, editor: Editor?, file: PsiFile?) = editor?.document?.text == question.text
    override fun startInWriteAction() = false

    // To show beforehand what a fix does, the IDE tries it out on a copy. This
    // one must not be tried out: it changes the vault.
    override fun generatePreview(project: Project, editor: Editor, file: PsiFile): IntentionPreviewInfo = IntentionPreviewInfo.EMPTY

    override fun invoke(project: Project, editor: Editor?, file: PsiFile?) {
        service<Checker>().store(project, editor?.document ?: return, question.address, question.text, fix.command ?: return)
    }
}
