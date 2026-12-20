package bombvault.halleluja.design

import android.content.SharedPreferences

/** Gathers the settings file from the app's stores and puts one back in. */
class Backup(
    private val servers: Servers,
    private val pairing: Pairing,
    private val look: SharedPreferences,
) {
    /** The file's text, written by version [app] of the app. The pairing secrets go in only [withCredentials] and when a [password] locks them. */
    fun export(launcher: Map<String, String>, password: CharArray?, withCredentials: Boolean, app: String): String {
        val phone = PHONE_KEYS.associateWith { look.getBoolean(it, false) }
        val backup = SettingsBackup(servers.all(), servers.memberKeys(), phone, pairing.groupInfo(), launcher)
        val secrets = if (withCredentials && password != null) pairing.secrets() else emptyMap()
        return SettingsFile.build(backup, secrets, password, withCredentials, SettingsFile.Origin(System.currentTimeMillis() / 1000, app))
    }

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
