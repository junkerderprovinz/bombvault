package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi

/** A plan of the person's own beside the main one. [timing] is null for a cadence this app did not write. */
data class Plan(val id: String, val name: String, val timing: Timing?, val lastRun: Long)

/** Keeps the plans as the templates the engine runs on time, the main one and the person's own. */
class ScheduleModel(private val api: EngineApi, private val store: PhoneStore) {
    suspend fun save() {
        val cadence = if (store.scheduleOn) store.timing.cadence else "off"
        val templates = api.templates()
        val existing = templates.firstOrNull { it.id == store.templateId } ?: templates.firstOrNull { it.name == NAME && !it.builtin }
        put(existing?.id ?: "", NAME, cadence)
        api.templates().firstOrNull { it.name == NAME && !it.builtin }?.let { store.templateId = it.id }
        api.scheduleFiles(cadence)
    }

    suspend fun plans(): List<Plan> = api.templates().filter { !it.builtin && it.name != NAME && it.cadence.isNotEmpty() }
        .map { Plan(it.id, it.name, Timing.of(it.cadence), it.lastRunAt) }

    suspend fun add(name: String, timing: Timing) = put("", name, timing.cadence)

    suspend fun delete(id: String) = api.deleteTemplate(id)

    private suspend fun put(id: String, name: String, cadence: String) = api.saveTemplate(
        id = id,
        name = name,
        cadence = cadence,
        parts = BackupModel.ROOT_PARTS,
        excluded = store.excluded,
        charging = store.onlyCharging,
        unmeteredWifi = store.onlyWifi,
        repo = store.storage?.repo ?: "",
    )

    companion object {
        const val NAME = "BombVault Handy"
    }
}
