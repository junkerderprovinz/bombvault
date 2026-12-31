package bombvault.halleluja.design

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.core.graphics.ColorUtils
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.lifecycle.lifecycleScope
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.model.ImportModel
import bombvault.halleluja.design.model.MakerPage
import bombvault.halleluja.design.model.MemoryValues
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.Storage
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.ui.Access
import bombvault.halleluja.design.ui.AppController
import bombvault.halleluja.design.ui.AppRoot
import bombvault.halleluja.design.ui.Group
import bombvault.halleluja.design.ui.Host
import bombvault.halleluja.design.ui.HostState
import bombvault.halleluja.design.ui.Permission
import bombvault.halleluja.design.ui.PhoneVolume
import kotlinx.coroutines.flow.MutableStateFlow

/** The app's screens over example backups, for pictures that show nobody's phone. The extras name the page and the theme. */
class ExampleActivity : ComponentActivity(), Host {
    private val example = Example(System.currentTimeMillis() / 1000)

    override val state = MutableStateFlow(
        HostState(
            access = Access(engine = EngineState.Running, files = true),
            servers = example.servers,
            group = Group(paired = true, connected = true),
            records = PhoneRecord.entries.toSet(),
            notices = NoticeKind.entries.toSet(),
        ),
    )

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val store = PhoneStore(MemoryValues()).apply {
            welcomed = true
            phoneMode = true
            keyWritten = true
            newsSeen = state.value.version
            storage = Storage("sftp", "BombVault", "r1")
            theme = if (intent.getStringExtra("theme") == "light") Theme.Light else Theme.Dark
        }
        val controller = AppController(this, this, store, EngineApi(example), lifecycleScope)
        intent.getStringExtra("page")?.let(controller::go)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.isNavigationBarContrastEnforced = false
        ViewCompat.setOnApplyWindowInsetsListener(window.decorView) { v, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            WindowInsetsCompat.CONSUMED
        }
        setContent { AppRoot(controller) }
    }

    override fun paintBars(color: Int) {
        window.decorView.setBackgroundColor(color)
        val light = ColorUtils.calculateLuminance(color) > 0.5
        WindowCompat.getInsetsController(window, window.decorView).run {
            isAppearanceLightStatusBars = light
            isAppearanceLightNavigationBars = light
        }
    }

    override suspend fun activity(server: Server) = Answer(200, example.activity(server))
    override suspend fun ask(server: Server, path: String) = Answer(200, if (path.endsWith("/about")) example.about(server) else example.status(server))
    override suspend fun tell(server: Server, path: String, body: String) = Answer(200, """{"ok":true}""")
    override fun permissions(packageName: String) = emptyList<Permission>()
    override fun volumes() = emptyList<PhoneVolume>()
    override val importing = ImportModel({ Result.success("") }, { _, _ -> })
    override fun lookAt(phrase: String): PhraseError? = null
    override fun paste() = ""
    override suspend fun askRecords(records: Set<PhoneRecord>) = records
    override suspend fun askForSms() = true
    override fun openBattery() = true
    override fun openMakerPage(page: MakerPage) = true
    override fun openAppDetails() = true

    override fun switchPhone(on: Boolean) = Unit
    override fun askShizuku() = Unit
    override fun openShizuku(edition: ShizukuEdition) = Unit
    override fun openFilesAccess() = Unit
    override fun askCamera() = Unit
    override suspend fun leaveSms() = Unit
    override fun setLock(on: Boolean) = Unit
    override fun useOled(on: Boolean) = Unit
    override fun useQuiet(on: Boolean) = Unit
    override fun useNotice(kind: NoticeKind, on: Boolean) = Unit
    override fun adopt() = Unit
    override fun cancelJoin() = Unit
    override fun leave() = Unit
    override fun unpair(server: Server) = Unit
    override fun letPlan(server: Server, on: Boolean) = Unit
    override suspend fun visitPlan(server: Server) = Unit
    override fun copy(text: String) = Unit
    override fun saveReport() = Unit
    override fun exportSettings(password: String) = Unit
    override fun pickCopyFolder() = Unit
    override val copies by lazy { exampleCopies(example.servers) }
    override fun pickSettings() = Unit
    override fun openWindow(server: Server) = Unit
    override fun link(url: String) = Unit
}
