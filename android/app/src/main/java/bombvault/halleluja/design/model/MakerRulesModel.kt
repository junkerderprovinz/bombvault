package bombvault.halleluja.design.model

/** A page in a maker's own settings app. */
data class MakerPage(val app: String, val activity: String)

/** The makers whose phones close apps in the background by rules of their own, after dontkillmyapp.com. The newest page comes first. */
enum class PhoneMaker(private val brands: Set<String>, val pages: List<MakerPage>) {
    Xiaomi(
        setOf("xiaomi", "redmi", "poco"),
        listOf(
            MakerPage("com.miui.securitycenter", "com.miui.permcenter.autostart.AutoStartManagementActivity"),
            MakerPage("com.miui.powerkeeper", "com.miui.powerkeeper.ui.HiddenAppsConfigActivity"),
        ),
    ),
    OnePlus(
        setOf("oneplus"),
        listOf(
            MakerPage("com.oneplus.security", "com.oneplus.security.chainlaunch.view.ChainLaunchAppListActivity"),
            MakerPage("com.coloros.safecenter", "com.coloros.safecenter.startupapp.StartupAppListActivity"),
        ),
    ),
    Oppo(
        setOf("oppo", "realme"),
        listOf(
            MakerPage("com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity"),
            MakerPage("com.coloros.safecenter", "com.coloros.safecenter.startupapp.StartupAppListActivity"),
            MakerPage("com.oppo.safe", "com.oppo.safe.permission.startup.StartupAppListActivity"),
        ),
    ),
    Vivo(
        setOf("vivo", "iqoo"),
        listOf(
            MakerPage("com.vivo.permissionmanager", "com.vivo.permissionmanager.activity.BgStartUpManagerActivity"),
            MakerPage("com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.BgStartUpManager"),
        ),
    ),
    Huawei(
        setOf("huawei", "honor"),
        listOf(
            MakerPage("com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity"),
            MakerPage("com.huawei.systemmanager", "com.huawei.systemmanager.optimize.process.ProtectActivity"),
        ),
    ),
    Samsung(
        setOf("samsung"),
        listOf(
            MakerPage("com.samsung.android.lool", "com.samsung.android.sm.battery.ui.BatteryActivity"),
            MakerPage("com.samsung.android.lool", "com.samsung.android.sm.ui.battery.BatteryActivity"),
        ),
    ),
    Asus(setOf("asus"), listOf(MakerPage("com.asus.mobilemanager", "com.asus.mobilemanager.entry.FunctionActivity"))),
    ;

    companion object {
        fun of(manufacturer: String): PhoneMaker? = manufacturer.lowercase().let { m -> entries.firstOrNull { m in it.brands } }
    }
}

/** Leads to the maker's own background rules. Android does not tell whether they let the app run, so there is no state to show. */
class MakerRulesModel(manufacturer: String, private val openPage: (MakerPage) -> Boolean, private val openDetails: () -> Boolean) {
    private val maker = PhoneMaker.of(manufacturer)

    /** False on a phone that follows Android's rules alone. */
    val shown = maker != null

    /** Opens the first of the maker's pages this phone has, or the app's details. Returns false when it has none of them. */
    fun open(): Boolean = maker?.pages.orEmpty().any(openPage) || openDetails()
}
