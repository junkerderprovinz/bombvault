package bombvault.halleluja.design

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Brings the engine back after a reboot or an update when the person left it on. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (!bringsEngineBack(intent.action)) return
        if (Engine.wanted(context) && Engine.supported(context)) EngineService.start(context)
    }
}

// An update stops the running engine, and Android lets an app start its
// foreground service from this broadcast just as from the boot one.
internal fun bringsEngineBack(action: String?): Boolean =
    action == "android.intent.action.BOOT_COMPLETED" || action == "android.intent.action.MY_PACKAGE_REPLACED"

/** Whether opening the app has to start an engine the switch says is on. */
internal fun needsStart(wanted: Boolean, supported: Boolean, state: EngineState): Boolean =
    wanted && supported && (state == EngineState.Off || state == EngineState.Failed)
