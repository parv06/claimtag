package io.claimtag.jetbrains

import com.intellij.model.Pointer
import com.intellij.openapi.components.service
import com.intellij.platform.backend.documentation.DocumentationResult
import com.intellij.platform.backend.documentation.DocumentationTarget
import com.intellij.platform.backend.documentation.DocumentationTargetProvider
import com.intellij.platform.backend.presentation.TargetPresentation
import com.intellij.psi.PsiFile

// MaskDocumentationProvider shows a hover over a mask: which secret it
// stands for and where the vault may send the original.
//
// The IDE asks every provider "is there something to document at this
// place?". We answer only when the pointer is on a mask the vault knows.
class MaskDocumentationProvider : DocumentationTargetProvider {
    override fun documentationTargets(file: PsiFile, offset: Int): List<DocumentationTarget> {
        val secrets = service<VaultCache>().secrets
        if (secrets.isEmpty()) return emptyList()
        val (secret, _) = Logic.maskAt(file.text, offset, secrets) ?: return emptyList()
        return listOf(MaskTarget(secret))
    }
}

// MaskTarget is the thing being documented. It holds only names and masks.
class MaskTarget(private val secret: Secret) : DocumentationTarget {
    // A pointer lets the IDE find the target again later. Ours never goes
    // stale, so a pointer that simply holds it is enough.
    override fun createPointer(): Pointer<out DocumentationTarget> = Pointer.hardPointer(this)

    override fun computePresentation(): TargetPresentation =
        TargetPresentation.builder("claimtag mask for ${secret.name}").presentation()

    override fun computeDocumentation(): DocumentationResult = DocumentationResult.documentation(Logic.hoverHtml(secret))
}
