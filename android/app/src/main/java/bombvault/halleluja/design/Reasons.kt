package bombvault.halleluja.design

import android.content.Context
import androidx.annotation.StringRes
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.RestoreUi
import bombvault.halleluja.design.model.sizeText
import bombvault.halleluja.design.ui.label

private const val PHONE_FULL = "phone-full"

/** What the app says for a [code] of the engine, or null for one it has no words for. */
@StringRes
internal fun reasonText(code: String): Int? = when (code) {
    "dns-failed", "network-failed", "timeout" -> R.string.why_unreachable
    EngineApi.SIGNED_OUT, "storage-access", "ssh-auth", "cloud-sign-in" -> R.string.why_sign_in
    "disk-full", "nearly-full" -> R.string.why_full
    "permission-denied" -> R.string.why_denied
    "set-path-missing", "source-unreachable" -> R.string.why_folder
    "wrong-password" -> R.string.why_key
    "no-root" -> R.string.why_root
    EngineApi.CARD_MISSING, "storage-gone" -> R.string.ui_need_card
    "run-going", "domain-busy" -> R.string.ui_busy
    "cancelled", "interrupted" -> R.string.why_interrupted
    "repo-locked" -> R.string.why_locked
    "repo-missing", "bucket-missing" -> R.string.why_no_backups
    "snapshot-damaged", "repo-damaged" -> R.string.notice_damaged
    "certificate", "ssh-host-key" -> R.string.why_unknown_place
    "attachments-missing" -> R.string.why_attachments
    PHONE_FULL -> R.string.why_phone_full
    else -> null
}

/** Why something failed, in the language of the app, or in the engine's own words where the app has none. */
fun Context.reason(failure: Failure): String {
    val count: Any = if (failure.code == PHONE_FULL) sizeText(failure.count, resources.configuration.locales[0]) else failure.count
    val words = getString(reasonText(failure.code) ?: return failure.sentence, count)
    return if (failure.item.isEmpty()) words else nameOf(failure.item) + ": " + words
}

/** The name of what a run was about, where the engine calls a part of the phone by its key. */
fun Context.nameOf(subject: String): String =
    if (subject == RestoreUi.WIFI) getString(R.string.ui_wifi_name) else PhoneRecord.of(listOf(subject)).firstOrNull()?.let { getString(it.label) } ?: subject
