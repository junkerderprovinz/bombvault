package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.CheckJob
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.PlaceCheck
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** The check of the chosen place, which goes on in the engine while nobody looks. */
class CheckModel(private val api: EngineApi, private val store: PhoneStore, private val pollMs: Long = 1500) {
    private val ui = MutableStateFlow(PlaceCheck())
    val state: StateFlow<PlaceCheck> = ui

    private val repo get() = store.storage?.repo ?: ""

    suspend fun start() {
        api.startCheck(repo)
        ui.value = ui.value.copy(job = CheckJob(running = true, repo = repo))
        follow()
    }

    /** Shows a check that runs or ran last, and returns once it has ended. */
    suspend fun follow() {
        while (true) {
            val check = api.check(repo)
            ui.value = if (check.job.repo == repo) check else check.copy(job = CheckJob())
            if (!check.job.running) return
            delay(pollMs)
        }
    }

    suspend fun setAuto(on: Boolean) {
        api.setAutoCheck(on)
        ui.value = ui.value.copy(auto = on)
    }
}
