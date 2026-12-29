package bombvault.halleluja.design

import org.json.JSONArray
import org.json.JSONObject

internal const val NAME_ROW = "vnd.android.cursor.item/name"
internal const val PHONE_ROW = "vnd.android.cursor.item/phone_v2"
internal const val MAIL_ROW = "vnd.android.cursor.item/email_v2"
internal const val PHOTO_ROW = "vnd.android.cursor.item/photo"
internal const val GROUP_ROW = "vnd.android.cursor.item/group_membership"

/** The type Android gives the calendars that belong to no account. */
internal const val LOCAL_ACCOUNT = "LOCAL"

internal val JSONArray.objects: List<JSONObject> get() = (0 until length()).map { getJSONObject(it) }

/** The [saved] records whose [key] none of [there] has, each once. */
internal fun missingRecords(saved: List<JSONObject>, there: List<JSONObject>, key: (JSONObject) -> List<String>): List<JSONObject> {
    val known = there.mapTo(HashSet(), key)
    return saved.filter { known.add(key(it)) }
}

/** Tells the records of a table apart by [columns]. */
internal fun keyOf(columns: List<String>): (JSONObject) -> List<String> = { row -> columns.map { row.optString(it) } }

/** Tells contacts apart by name, numbers and addresses, or by all they hold when they have none of these. */
internal fun contactKey(contact: JSONObject): List<String> {
    val rows = contact.getJSONArray("data").objects.filter { it.optString("mimetype") != PHOTO_ROW }
    val telling = rows.filter { it.optString("mimetype") in setOf(NAME_ROW, PHONE_ROW, MAIL_ROW) }
    return telling.ifEmpty { rows }.map { row ->
        val type = row.optString("mimetype")
        val value = row.optString("data1")
        type + "=" + if (type == PHONE_ROW) bareNumber(value) else value.trim().lowercase()
    }.distinct().sorted()
}

private fun bareNumber(number: String) = number.filterNot { it in " -()/." }

/**
 * Tells multimedia messages apart by the ID the network gave them, or by date, addresses and text without one. What people send to
 * themselves carries the same ID in both boxes.
 */
internal fun mmsKey(record: JSONObject): List<String> {
    val message = record.getJSONObject("message")
    val box = message.optString("msg_box")
    val id = message.optString("m_id")
    if (id.isNotEmpty()) return listOf(box, id)
    val addresses = record.getJSONArray("addresses").objects.map { it.optString("type") + "=" + bareNumber(it.optString("address")) }.sorted()
    return listOf(box, message.optString("date")) + addresses + record.getJSONArray("parts").objects.map { it.optString("text") }
}

/** Tells events apart by their calendar, title, start, rule and length. */
internal fun eventKey(record: JSONObject): List<String> {
    val event = record.getJSONObject("event")
    val told = listOf("title", "dtstart", "rrule").map { event.optString(it) }
    return listOf(record.getJSONObject("calendar").optString("calendar_displayName")) + told + event.optString("duration").ifEmpty { event.optString("dtend") }
}

/** Whether what the account [name] of [type] holds lives on the phone alone, so that no sync brings it back. */
internal fun onThePhone(name: String?, type: String?, synced: (String, String) -> Boolean): Boolean =
    name == null || type == null || type == LOCAL_ACCOUNT || !synced(name, type)
