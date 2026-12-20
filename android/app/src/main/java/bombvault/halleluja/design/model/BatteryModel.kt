package bombvault.halleluja.design.model

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** Whether Android may put the app to sleep in the middle of a backup. */
enum class BatteryState { Unknown, Optimised, Exempt }

/** Keeps the battery exemption as the system last told it. Call [refresh] on every return to the app. */
class BatteryModel(private val exempt: () -> Boolean, private val openRequest: () -> Boolean) {
    private val ui = MutableStateFlow(BatteryState.Unknown)
    val state: StateFlow<BatteryState> = ui

    fun refresh() {
        ui.value = if (exempt()) BatteryState.Exempt else BatteryState.Optimised
    }

    /** Opens the system's request unless the app is exempt already. Returns false when this phone has no page for it. */
    fun ask(): Boolean {
        refresh()
        return ui.value == BatteryState.Exempt || openRequest()
    }
}
