package bombvault.halleluja.design.model

/** How long the app may stay in the background before it locks. [count] and [hours] matter for a time of the person's own alone. */
data class LockAfter(val choice: String = "1", val count: Int = 10, val hours: Boolean = false) {
    val millis: Long get() = (if (choice == CUSTOM) count * (if (hours) 60L else 1L) else choice.toLong()) * 60_000

    companion object {
        const val CUSTOM = "custom"
        val CHOICES = listOf("0", "1", "5", "15", CUSTOM)
    }
}
