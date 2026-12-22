package bombvault.halleluja.design.model

import bombvault.halleluja.design.RootState
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

enum class RootStep { NotAsked, Waiting, Allowed, Refused, NotFound }

/** [on] is whether the engine uses root, which needs both the permission and the person's wish. */
data class RootUi(val step: RootStep = RootStep.NotAsked, val on: Boolean = false) {
    /** NotFound counts too: APatch and KernelSU hide su from an app until the person allows it. */
    val askable: Boolean get() = step != RootStep.Waiting
}

/**
 * Root as the setup shows it. Nothing asks su before [turnOn], because that
 * makes the root manager show its prompt.
 */
class RootModel(
    private val known: () -> RootState?,
    private val enabled: () -> Boolean,
    private val use: (Boolean) -> Unit,
    /** Starts a running engine over, since it reads its environment once. */
    private val restartEngine: () -> Unit,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    private val ui = MutableStateFlow(read())
    val state: StateFlow<RootUi> = ui

    fun refresh() {
        if (ui.value.step != RootStep.Waiting) ui.value = read()
    }

    /** Asks the root manager and waits for the person to answer it. */
    suspend fun turnOn() {
        if (ui.value.step == RootStep.Waiting) return
        ui.value = RootUi(RootStep.Waiting)
        switch(true)
    }

    suspend fun turnOff() {
        if (ui.value.step != RootStep.Waiting) switch(false)
    }

    private suspend fun switch(on: Boolean) {
        val before = enabled()
        withContext(io) { use(on) }
        ui.value = read()
        if (ui.value.on != before) restartEngine()
    }

    private fun read() = RootUi(
        step = when (known()) {
            null -> RootStep.NotAsked
            RootState.Granted -> RootStep.Allowed
            RootState.Denied -> RootStep.Refused
            RootState.Absent -> RootStep.NotFound
        },
        on = enabled(),
    )
}
