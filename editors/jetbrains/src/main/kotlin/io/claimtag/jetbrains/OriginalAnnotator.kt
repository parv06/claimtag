package io.claimtag.jetbrains

import com.intellij.codeInsight.intention.IntentionAction
import com.intellij.lang.annotation.AnnotationHolder
import com.intellij.lang.annotation.ExternalAnnotator
import com.intellij.lang.annotation.HighlightSeverity
import com.intellij.openapi.components.service
import com.intellij.openapi.editor.Editor
import com.intellij.openapi.project.Project
import com.intellij.openapi.util.TextRange
import com.intellij.psi.PsiFile

// OriginalAnnotator puts a warning where a secret the vault knows is written
// in clear in an open file.
//
// An "external annotator" works in three steps, and the IDE calls each one
// on the right thread:
//   1. collectInformation: quick, on the editor's side. We only copy the text.
//   2. doAnnotate: slow work, in the background. We ask the vault.
//   3. apply: back on the editor's side. We place the warnings.
//
// The two type names in the angle brackets are what step 1 hands to step 2
// (the file's text) and what step 2 hands to step 3 (the result).
class OriginalAnnotator : ExternalAnnotator<String, OriginalAnnotator.Result>() {

    /** What the vault found: the places, or wholeFile when a secret spans lines. */
    class Result(val findings: List<Finding>, val wholeFile: Boolean, val names: String)

    override fun collectInformation(file: PsiFile): String? {
        val cache = service<VaultCache>()
        // Nothing to do while the vault is locked, and large files are not sent.
        if (!cache.unlocked || file.textLength > MAX_CHECK) return null
        return file.text
    }

    override fun doAnnotate(text: String?): Result? {
        if (text == null) return null
        val cache = service<VaultCache>()
        val masked = cache.client.maskText(text) ?: return null
        if (masked.hitIds.isEmpty()) return null
        val names = Logic.names(masked.hitIds, cache.secrets)
        val findings = Logic.findSecrets(text, masked.text)
        return if (findings == null) Result(emptyList(), true, names) else Result(findings, false, names)
    }

    override fun apply(file: PsiFile, result: Result?, holder: AnnotationHolder) {
        if (result == null) return
        if (result.wholeFile) {
            holder.newAnnotation(HighlightSeverity.WARNING, "This file holds a secret the vault knows (${result.names}). Run \"claimtag mask-file\" on it.")
                .fileLevel()
                .create()
            return
        }
        for (f in result.findings) {
            // The file may have changed since step 1; skip a place that no longer exists.
            if (f.end > file.textLength || f.start >= f.end) continue
            holder.newAnnotation(
                HighlightSeverity.WARNING,
                "A secret the vault knows is written here in clear (in this file: ${result.names}). AI tools that read this file will see it.",
            )
                .range(TextRange(f.start, f.end))
                .withFix(ReplaceWithMaskFix(f))
                .create()
        }
    }

    companion object {
        const val MAX_CHECK = 1 shl 20 // 1 MiB
    }
}

// ReplaceWithMaskFix is the quick fix on the warning (Alt+Enter): it puts
// the mask where the secret was.
class ReplaceWithMaskFix(private val finding: Finding) : IntentionAction {
    override fun getText() = "Replace with mask"
    override fun getFamilyName() = "Claimtag"
    override fun isAvailable(project: Project, editor: Editor?, file: PsiFile?) = true

    // true: the IDE runs invoke() inside a write action, which a change to a document needs.
    override fun startInWriteAction() = true

    override fun invoke(project: Project, editor: Editor?, file: PsiFile?) {
        val document = editor?.document ?: return
        if (finding.end > document.textLength) return
        document.replaceString(finding.start, finding.end, finding.replacement)
    }
}
