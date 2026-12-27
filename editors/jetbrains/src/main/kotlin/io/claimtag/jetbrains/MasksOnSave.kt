package io.claimtag.jetbrains

import com.intellij.openapi.command.CommandProcessor
import com.intellij.openapi.components.service
import com.intellij.openapi.editor.Document
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.fileEditor.FileDocumentManagerListener

// MasksOnSave puts the masks in just before a file is written, when the owner
// has switched that on. These IDEs save by themselves all the time: when their
// window loses the focus, before a program runs, when nobody types.
class MasksOnSave : FileDocumentManagerListener {
    // Called for every file that is about to be written. What is changed in the
    // document here goes into the file.
    override fun beforeDocumentSaving(document: Document) {
        if (!Settings.masksOnSave || !document.isWritable) return
        val file = FileDocumentManager.getInstance().getFile(document) ?: return
        val checker = service<Checker>()
        val changes = checker.masks(Checker.addressOf(file), document.text)
            ?: return checker.say(true, "there was no answer in time. ${file.name} was saved without looking for originals.")
        if (changes.isNotEmpty()) CommandProcessor.getInstance().runUndoTransparentAction { Logic.apply(document, changes) }
    }
}
