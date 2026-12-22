package bombvault.halleluja.design.model

/** What decides whether an app runs here: the Android version as its SDK level and the processor types the phone takes. */
data class ThisPhone(val sdk: Int, val abis: List<String>) {
    /** Whether an app runs here that needs [minSdk] and brings code for [abis]. An app without code of its own names none and runs on any processor. */
    fun runs(minSdk: Int, abis: List<String>): Boolean = minSdk <= sdk && (abis.isEmpty() || abis.any { it in this.abis })
}
