package bombvault.halleluja.design

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Brings the engine back after a reboot when the person left it on. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        if (Engine.wanted(context) && Engine.supported(context)) EngineService.start(context)
    }
}
