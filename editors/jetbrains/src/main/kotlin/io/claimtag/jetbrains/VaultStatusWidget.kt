package io.claimtag.jetbrains

import com.intellij.openapi.components.service
import com.intellij.openapi.project.Project
import com.intellij.openapi.wm.StatusBar
import com.intellij.openapi.wm.StatusBarWidget
import com.intellij.openapi.wm.StatusBarWidgetFactory
import com.intellij.util.concurrency.AppExecutorUtil
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

// The small text in the status bar at the bottom of the window: unlocked
// (with the number of secrets), locked, or not running.
//
// The IDE asks the factory for one widget per project window.
class VaultStatusWidgetFactory : StatusBarWidgetFactory {
    override fun getId() = ID
    override fun getDisplayName() = "Claimtag Vault"
    override fun createWidget(project: Project): StatusBarWidget = VaultStatusWidget()

    companion object {
        const val ID = "io.claimtag.status"
    }
}

class VaultStatusWidget : StatusBarWidget, StatusBarWidget.TextPresentation {
    private var timer: ScheduledFuture<*>? = null

    override fun ID() = VaultStatusWidgetFactory.ID

    // The widget shows text and nothing else, so it is its own presentation.
    override fun getPresentation(): StatusBarWidget.WidgetPresentation = this

    override fun getText() = Logic.statusText(service<VaultCache>().status).first
    override fun getTooltipText() = Logic.statusText(service<VaultCache>().status).second
    override fun getAlignment() = 0f

    // Called once the widget is in the status bar. The cache refreshes itself;
    // here we only ask the bar to draw the text again every few seconds.
    override fun install(statusBar: StatusBar) {
        timer = AppExecutorUtil.getAppScheduledExecutorService()
            .scheduleWithFixedDelay({ statusBar.updateWidget(ID()) }, 2, 5, TimeUnit.SECONDS)
    }

    override fun dispose() {
        timer?.cancel(false)
    }
}
