package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.CheckJob
import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** The check of the chosen place, which goes on in the engine while nobody looks. */
class CheckModel(private val api: EngineApi, private val store: PhoneStore, private val pollMs: Long = 1500) {
    private val ui = MutableStateFlow(CheckJob())
    val state: StateFlow<CheckJob> = ui

    private val repo get() = store.storage?.repo ?: ""

    suspend fun start() {
        api.startCheck(repo)
        ui.value = CheckJob(running = true, repo = repo)
        follow()
    }

    /** Shows a check that runs or ran last, and returns once it has ended. */
    suspend fun follow() {
        while (true) {
            val job = api.check()
            ui.value = if (job.repo == repo) job else CheckJob()
            if (!job.running) return
            delay(pollMs)
        }
    }
}
