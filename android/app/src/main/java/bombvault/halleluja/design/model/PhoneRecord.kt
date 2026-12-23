package bombvault.halleluja.design.model

/** What the phone keeps outside of its apps and hands out with root, with the part the engine calls each. */
enum class PhoneRecord(val engine: String) {
    Messages("sms"), Calls("calls"), Contacts("contacts");

    companion object {
        fun of(names: Collection<String>): Set<PhoneRecord> = entries.filter { it.engine in names }.toSet()
    }
}
