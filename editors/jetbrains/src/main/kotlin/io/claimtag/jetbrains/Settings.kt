package io.claimtag.jetbrains

import com.intellij.ide.util.PropertiesComponent
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.actionSystem.ToggleAction
import com.intellij.openapi.components.service
import com.intellij.openapi.project.DumbAware

// Settings are the two switches in the menu Tools | Claimtag. They are kept in
// the settings of the IDE, where a project cannot change them.
object Settings {
    private const val MASKS_ON_SAVE = "io.claimtag.masks-on-save"
    private const val MARK_UNKNOWN = "io.claimtag.mark-unknown"

    /** Whether the masks go in each time a file is written. */
    var masksOnSave: Boolean
        get() = PropertiesComponent.getInstance().getBoolean(MASKS_ON_SAVE)
        set(on) = PropertiesComponent.getInstance().setValue(MASKS_ON_SAVE, on)

    /** Whether what only looks like a secret is marked too. */
    var markUnknown: Boolean
        get() = PropertiesComponent.getInstance().getBoolean(MARK_UNKNOWN, true)
        set(on) = PropertiesComponent.getInstance().setValue(MARK_UNKNOWN, on, true)
}

// A menu entry with a tick when it is on.
abstract class Switch : ToggleAction(), DumbAware {
    override fun getActionUpdateThread() = ActionUpdateThread.BGT
}

class MasksOnSaveSwitch : Switch() {
    override fun isSelected(e: AnActionEvent) = Settings.masksOnSave
    override fun setSelected(e: AnActionEvent, state: Boolean) {
        Settings.masksOnSave = state
    }
}

class MarkUnknownSwitch : Switch() {
    override fun isSelected(e: AnActionEvent) = Settings.markUnknown
    override fun setSelected(e: AnActionEvent, state: Boolean) {
        Settings.markUnknown = state
        service<Checker>().startAgain()
    }
}
