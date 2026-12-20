package bombvault.halleluja.design

import android.content.Context
import android.os.Build
import android.provider.Settings
import android.util.Base64
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.model.ImportModel
import bombvault.halleluja.design.model.MoveModel
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.RecoveryModel
import bombvault.halleluja.design.model.RootModel

/** The name the person gave the phone in its settings, which its backups carry for a later move. */
fun phoneName(context: Context): String = Settings.Global.getString(context.contentResolver, Settings.Global.DEVICE_NAME) ?: Build.MODEL

fun rootModel(context: Context) = RootModel(
    known = { Root.known(context) },
    enabled = { Root.enabled(context) },
    use = { Root.use(context, it) },
    restartEngine = { if (Engine.wanted(context)) EngineService.restart(context) },
)

fun recoveryModel(context: Context, api: EngineApi) = RecoveryModel(api, Phrase(context)) { EngineKey.secrets(context) }

fun moveModel(context: Context, api: EngineApi, store: PhoneStore) =
    MoveModel(api, store, phoneName(context), Phrase(context), { EngineKey.keep(context, it) })

fun importModel(context: Context, apply: (SettingsBackup, secrets: Map<String, String>) -> Unit): ImportModel {
    val phrase = Phrase(context)
    return ImportModel({ words -> phrase.decode(words).map { Base64.encodeToString(it, Base64.NO_WRAP) } }, apply)
}
