package io.claimtag.jetbrains

import com.intellij.openapi.Disposable
import com.intellij.openapi.components.Service
import com.intellij.util.concurrency.AppExecutorUtil
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

// VaultCache remembers what the vault last said, so that the editor never
// waits for the vault while it draws.
//
// "@Service" makes the IDE create one of these for the whole application the
// first time some code asks for it. It asks the vault again every 15 seconds
// on a background thread. It keeps names and masks. It never holds a secret,
// because the vault never sends one.
@Service(Service.Level.APP)
class VaultCache : Disposable {
    val client = VaultClient()

    // "@Volatile": written by the background thread, read by the editor's threads.
    @Volatile var status: VaultStatus? = null
        private set
    @Volatile var secrets: List<Secret> = emptyList()
        private set

    private val timer: ScheduledFuture<*> =
        AppExecutorUtil.getAppScheduledExecutorService().scheduleWithFixedDelay({ refresh() }, 0, 15, TimeUnit.SECONDS)

    /** True when open files can be checked. */
    val unlocked: Boolean
        get() = status?.let { it.initialized && !it.locked } == true

    fun refresh() {
        val now = client.status()
        status = now
        secrets = if (now != null && now.initialized && !now.locked) client.list() ?: emptyList() else emptyList()
    }

    // The IDE calls this when it shuts down or the plugin is unloaded.
    override fun dispose() {
        timer.cancel(false)
    }
}
