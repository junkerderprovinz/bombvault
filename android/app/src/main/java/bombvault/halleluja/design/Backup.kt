package bombvault.halleluja.design

import android.content.SharedPreferences

/** Gathers the settings file from the app's stores and puts one back in. */
class Backup(
    private val servers: Servers,
    private val pairing: Pairing,
    private val look: SharedPreferences,
) {
    /** What the file holds besides the pairing's secrets, with the app's own choices in [launcher]. */
    fun settings(launcher: Map<String, String>): SettingsBackup {
        val phone = PHONE_KEYS.associateWith { look.getBoolean(it, false) }
        return SettingsBackup(servers.all(), servers.memberKeys(), phone, pairing.groupInfo(), launcher)
    }

    fun secrets(): Map<String, String> = pairing.secrets()

    /** Merges the servers and the group of [backup] in, with the secrets that open the group. */
    fun merge(backup: SettingsBackup, secrets: Map<String, String>) {
        servers.merge(backup.servers, backup.memberKeys)
        backup.group?.let { pairing.restore(it, secrets) }
    }

    companion object {
        /** The phone's own switches in the look preferences. */
        val PHONE_KEYS = listOf("oled", "quiet", "lock")
    }
}
