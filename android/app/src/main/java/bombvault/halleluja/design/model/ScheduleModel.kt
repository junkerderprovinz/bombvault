package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AndroidStatus
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Template
import java.time.DayOfWeek

enum class PlanPart { Apps, Folders, Phone }

/** A plan of the person's own beside the main one. [timing] is null for a cadence this app did not write. */
data class Plan(
    val id: String,
    val name: String,
    val timing: Timing?,
    val lastRun: Long,
    /** What it backs up, empty for a clean-up. */
    val parts: Set<PlanPart> = emptySet(),
    /** Whether it deletes the backups of removed apps. */
    val cleanup: Boolean = false,
    /** Spares younger backups in a clean-up, and 0 spares none. */
    val olderThanDays: Int = 0,
    /** When it runs next if its conditions hold, or 0 when that is unknown. */
    val nextRun: Long = 0,
)

/** The first run of the [main] plan and [plans], or null when none is due. */
fun soonest(main: Long?, plans: List<Plan>): Long? = (plans.map { it.nextRun }.filter { it > 0 } + listOfNotNull(main)).minOrNull()

/** The rhythms a plan can take, with the [own] one of a plan that runs at other times. Their time of day says nothing. */
fun rhythmsFor(own: Timing?): List<Timing> = (USUAL_RHYTHMS + listOfNotNull(own?.copy(minutes = Timing().minutes))).distinct()

private val USUAL_RHYTHMS = listOf(Timing(), Timing(Rhythm.Every, 2, Span.Days), Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.MONDAY)))

/** Keeps the plans as the templates the engine runs on time, the main one and the person's own. */
class ScheduleModel(private val api: EngineApi, private val store: PhoneStore) {
    /** Writes the main plan, and the place, the conditions and what stays out into the others. */
    suspend fun save() {
        val cadence = if (store.scheduleOn) store.timing.cadence else "off"
        val templates = api.templates()
        val existing = main(templates)
        val status = api.status()
        put(template(NAME, cadence, PlanPart.entries.toSet()).copy(id = existing?.id ?: "", phone = store.wifi))
        own(templates).forEach {
            put(
                it.copy(
                    charging = store.onlyCharging, unmeteredWifi = store.onlyWifi, minBattery = store.minBattery, keep = store.keep,
                ).withRecords(it.phone, status),
            )
        }
        main(api.templates())?.let { store.templateId = it.id }
        // The main plan takes the folders along, and a schedule of their own would not know its conditions.
        api.scheduleFiles("off")
    }

    /** Writes the plans again that name other records than the phone hands out, as after root came or went. */
    suspend fun followRecords() {
        val templates = api.templates()
        val status = api.status()
        (listOfNotNull(main(templates)) + own(templates).filter { it.phone })
            .map { it to it.withRecords(true, status) }
            .filter { (old, new) -> old.records.toSet() != new.records.toSet() }
            .forEach { (_, new) -> put(new) }
    }

    suspend fun plans(): List<Plan> = own(api.templates()).map {
        val parts = setOfNotNull(
            PlanPart.Apps.takeIf { _ -> it.parts.isNotEmpty() },
            PlanPart.Folders.takeIf { _ -> it.folders },
            PlanPart.Phone.takeIf { _ -> it.phone },
        )
        Plan(it.id, it.name, Timing.of(it.cadence), it.lastRunAt, parts, it.cleanup, it.olderThanDays, it.nextRunAt)
    }

    /** When the main plan runs next if its conditions hold, or null while it is off. */
    suspend fun nextRun(): Long? = main(api.templates())?.nextRunAt?.takeIf { it > 0 }

    suspend fun add(name: String, timing: Timing, parts: Set<PlanPart> = setOf(PlanPart.Apps)) = put(template(free(name), timing.cadence, parts))

    /** Adds a plan that deletes the backups of removed apps that are older than [olderThanDays], or all of them for 0. */
    suspend fun addCleanup(name: String, timing: Timing, olderThanDays: Int = 0) =
        put(template(free(name), timing.cadence, emptySet()).copy(cleanup = true, olderThanDays = olderThanDays))

    /** Changes the plan [id], which cleans up when [parts] is empty. Without a [timing] it keeps the cadence it has. */
    suspend fun change(id: String, name: String, timing: Timing?, parts: Set<PlanPart>, olderThanDays: Int = 0) {
        val old = api.templates().firstOrNull { it.id == id } ?: throw EngineRefused("the plan is gone")
        val new = template(if (name == old.name) name else free(name), timing?.cadence ?: old.cadence, parts)
        put(
            old.copy(
                name = new.name, cadence = new.cadence, parts = new.parts, folders = new.folders, phone = new.phone, records = new.records,
                cleanup = parts.isEmpty(), olderThanDays = if (parts.isEmpty()) olderThanDays else 0,
            ),
        )
    }

    suspend fun delete(id: String) = api.deleteTemplate(id)

    // The engine refuses a second plan of a name.
    private suspend fun free(name: String): String {
        val taken = api.templates().map { it.name }.toSet()
        return generateSequence(2) { it + 1 }.map { "$name $it" }.let { sequenceOf(name) + it }.first { it !in taken }
    }

    private fun main(templates: List<Template>) =
        templates.firstOrNull { it.id == store.templateId } ?: templates.firstOrNull { it.name == NAME && !it.builtin }

    private fun own(templates: List<Template>) = templates.filter { !it.builtin && it.name != NAME && it.cadence.isNotEmpty() }

    private suspend fun template(name: String, cadence: String, parts: Set<PlanPart>) = Template(
        id = "",
        name = name,
        cadence = cadence,
        charging = store.onlyCharging,
        unmeteredWifi = store.onlyWifi,
        builtin = false,
        parts = if (PlanPart.Apps in parts) BackupModel.ROOT_PARTS else emptyList(),
        folders = PlanPart.Folders in parts,
        phone = PlanPart.Phone in parts,
        keep = store.keep,
        minBattery = store.minBattery,
    ).withRecords(PlanPart.Phone in parts, api.status())

    /** Names the records an engine that says [status] takes along when they [goAlong], or none. */
    private fun Template.withRecords(goAlong: Boolean, status: AndroidStatus) = copy(
        records = if (goAlong) store.recordsFor(status).map { it.engine } else emptyList(),
        accounts = if (goAlong) store.accountsFor(status).map { it.engine } else emptyList(),
    )

    private suspend fun put(t: Template) = api.saveTemplate(t, store.excluded, store.withoutPermissions, store.storage?.repo ?: "")

    companion object {
        const val NAME = "BombVault Handy"
    }
}
