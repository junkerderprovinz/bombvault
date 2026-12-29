package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LastCheck

/** Watches the checks from the background and says once when one found damaged backups. */
class DamageWatch(
    private val api: EngineApi,
    private val store: PhoneStore,
    /** Shows the check that found damage, or takes it back with null once the backups are whole. */
    private val say: (LastCheck?) -> Unit,
) {
    suspend fun check() {
        val repo = store.storage?.repo
        if (!store.phoneMode || repo == null) return
        val found = api.check(repo).last?.takeIf { it.damaged }
        val key = found?.let { "$repo ${it.at}" }.orEmpty()
        if (key == store.damageTold) return
        say(found)
        store.damageTold = key
    }
}
