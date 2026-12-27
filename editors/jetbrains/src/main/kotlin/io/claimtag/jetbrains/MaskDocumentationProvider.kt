package io.claimtag.jetbrains

import com.intellij.model.Pointer
import com.intellij.openapi.components.service
import com.intellij.platform.backend.documentation.DocumentationResult
import com.intellij.platform.backend.documentation.DocumentationTarget
import com.intellij.platform.backend.documentation.DocumentationTargetProvider
import com.intellij.platform.backend.presentation.TargetPresentation
import com.intellij.openapi.project.DumbAware
import com.intellij.psi.PsiFile

// MaskDocumentationProvider shows a hover over a mask: which secret it
// stands for and where the vault may send the original.
//
// The IDE asks every provider "is there something to document at this
// place?". We answer only when the pointer is on a mask.
class MaskDocumentationProvider : DocumentationTargetProvider, DumbAware {
    override fun documentationTargets(file: PsiFile, offset: Int): List<DocumentationTarget> {
        // Only the line is sent. A mask has no space in it and is as long as a
        // key, so most places need no question at all.
        val text = file.text
        if (offset > text.length) return emptyList()
        val start = text.lastIndexOf('\n', offset - 1) + 1
        val line = text.substring(start, text.indexOf('\n', offset).let { if (it < 0) text.length else it })
        val column = offset - start
        val word = line.take(column).takeLastWhile(::inMask).length + line.drop(column).takeWhile(::inMask).length
        if (word < 16) return emptyList()
        val says = service<Checker>().hover("untitled:line", line, Place(0, column)) ?: return emptyList()
        return listOf(MaskTarget(says))
    }

    private fun inMask(c: Char) = c.isLetterOrDigit() || c in "_-.+/=:"
}

// MaskTarget is the thing being documented. It holds what is said about a mask.
class MaskTarget(private val says: String) : DocumentationTarget {
    // A pointer lets the IDE find the target again later. Ours never goes
    // stale, so a pointer that simply holds it is enough.
    override fun createPointer(): Pointer<out DocumentationTarget> = Pointer.hardPointer(this)

    override fun computePresentation(): TargetPresentation =
        TargetPresentation.builder(says.lineSequence().first()).presentation()

    override fun computeDocumentation(): DocumentationResult = DocumentationResult.documentation(Logic.hoverHtml(says))
}
