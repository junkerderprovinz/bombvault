package bombvault.halleluja.design.model

/**
 * Asks for what Android wants before the [wanted] records can come back, and returns those that can. The messages are asked for last and
 * on their own, since the app has to stand in for the SMS app to write them.
 */
suspend fun recordsToBringBack(
    wanted: Set<PhoneRecord>,
    root: Boolean,
    ask: suspend (Set<PhoneRecord>) -> Set<PhoneRecord>,
    askForSms: suspend () -> Boolean,
): Set<PhoneRecord> {
    if (root) return wanted
    val others = wanted - PhoneRecord.Messages
    val allowed = if (others.isEmpty()) emptySet() else ask(others)
    return if (PhoneRecord.Messages in wanted && askForSms()) allowed + PhoneRecord.Messages else allowed
}
