package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi

/** Keeps the phone's schedule as the one template the engine runs on time. */
class ScheduleModel(private val api: EngineApi, private val store: PhoneStore) {
    suspend fun save() {
        val cadence = if (store.scheduleOn) cadenceOf(store.repeat, store.scheduleMinutes) else "off"
        val existing = api.templates().firstOrNull { it.id == store.templateId } ?: api.templates().firstOrNull { it.name == NAME && !it.builtin }
        api.saveTemplate(
            id = existing?.id ?: "",
            name = NAME,
            cadence = cadence,
            parts = BackupModel.ROOT_PARTS,
            charging = store.onlyCharging,
            unmeteredWifi = store.onlyWifi,
            repo = store.storage?.repo ?: "",
        )
        api.templates().firstOrNull { it.name == NAME && !it.builtin }?.let { store.templateId = it.id }
    }

    companion object {
        const val NAME = "BombVault Handy"
    }
}
