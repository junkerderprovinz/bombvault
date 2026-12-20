package bombvault.halleluja.design

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Settings
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.model.BatteryModel
import bombvault.halleluja.design.model.MoveModel
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.RecoveryModel
import bombvault.halleluja.design.model.RootModel

/** The name the person gave the phone in its settings, which its backups carry for a later move. */
fun phoneName(context: Context): String = Settings.Global.getString(context.contentResolver, Settings.Global.DEVICE_NAME) ?: Build.MODEL

fun batteryModel(context: Context) = BatteryModel(
    exempt = { PhoneAccess.battery(context) },
    // Some phones leave the question out and have only the list of apps.
    openRequest = {
        context.opens(PhoneAccess.batteryIntent(context)) ||
            context.opens(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))
    },
)

private fun Context.opens(intent: Intent): Boolean = try {
    startActivity(intent)
    true
} catch (_: ActivityNotFoundException) {
    false
}

fun rootModel(context: Context) = RootModel(
    known = { Root.known(context) },
    enabled = { Root.enabled(context) },
    use = { Root.use(context, it) },
    restartEngine = { if (Engine.wanted(context)) EngineService.restart(context) },
)

fun recoveryModel(context: Context, api: EngineApi) = RecoveryModel(api, Phrase(context)) { EngineKey.secrets(context) }

fun moveModel(context: Context, api: EngineApi, store: PhoneStore) =
    MoveModel(api, store, phoneName(context), Phrase(context), { EngineKey.keep(context, it) })
