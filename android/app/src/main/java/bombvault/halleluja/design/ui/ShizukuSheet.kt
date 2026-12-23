package bombvault.halleluja.design.ui

import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.ShizukuApps
import bombvault.halleluja.design.ShizukuEdition
import bombvault.halleluja.design.ShizukuState
import io.github.junkerderprovinz.glimstone.GlimGlyphs

internal enum class ShizukuStep { Get, Choose, Open, Connect, Connected }

/** What the row on the access page offers next. */
internal fun shizukuRowStep(apps: ShizukuApps, state: ShizukuState): ShizukuStep = when (state) {
    ShizukuState.Missing -> ShizukuStep.Get
    ShizukuState.Stopped -> if (apps.needsChoice) ShizukuStep.Choose else ShizukuStep.Connect
    ShizukuState.NeedsPermission -> ShizukuStep.Connect
    ShizukuState.Ready -> ShizukuStep.Connected
}

/** What the window offers next for [edition]. */
internal fun editionStep(edition: ShizukuEdition, apps: ShizukuApps, state: ShizukuState): ShizukuStep = when {
    edition !in apps.editions -> ShizukuStep.Get
    edition != apps.current -> ShizukuStep.Open
    state == ShizukuState.Ready -> ShizukuStep.Connected
    state == ShizukuState.NeedsPermission -> ShizukuStep.Connect
    else -> ShizukuStep.Open
}

@Composable
fun ShizukuRow(c: AppController, a: Access) {
    val choose = { c.window = Window.Shizuku }
    val name = editionName(a.shizukuApps.current ?: ShizukuEdition.Original)
    TipRow(
        stringResource(R.string.ui_acc_shizuku),
        when (a.shizuku) {
            ShizukuState.Missing -> stringResource(R.string.ui_acc_shizuku_none)
            ShizukuState.Stopped -> stringResource(R.string.ui_acc_shizuku_off, name)
            ShizukuState.NeedsPermission -> stringResource(R.string.ui_acc_shizuku_ask, name)
            ShizukuState.Ready -> stringResource(R.string.ui_acc_shizuku_on)
        },
        GlimGlyphs.bolt,
        sub = name.takeIf { a.shizukuApps.current != null && a.shizukuApps.current != ShizukuEdition.Original },
        onClick = choose.takeIf { a.shizuku != ShizukuState.Missing },
    ) {
        when (shizukuRowStep(a.shizukuApps, a.shizuku)) {
            ShizukuStep.Get -> Btn(stringResource(R.string.ui_get_shizuku), GlimGlyphs.download, choose)
            ShizukuStep.Choose -> Btn(stringResource(R.string.ui_connect), GlimGlyphs.link, choose)
            ShizukuStep.Connected -> OkBadge(stringResource(R.string.ui_connected))
            else -> Btn(stringResource(R.string.ui_connect), GlimGlyphs.link, c.host::askShizuku)
        }
    }
}

/** The editions of Shizuku to choose from, each with its next step. */
@Composable
fun ShizukuSheet(c: AppController, a: Access, close: () -> Unit) {
    BottomSheet(
        stringResource(R.string.ui_shizuku_pick), close, stringResource(R.string.ui_shizuku_pick_tip),
        actions = { leave -> Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave) },
        list = {
            items(ShizukuEdition.entries) { edition ->
                val blocking = a.shizukuApps.blocking(edition)
                val sub = blocking?.let { stringResource(R.string.ui_shizuku_blocked, it.edition?.let { e -> editionName(e) } ?: it.label) } ?: stringResource(aboutEdition(edition))
                ActRow(editionName(edition), null, sub) {
                    when (editionStep(edition, a.shizukuApps, a.shizuku)) {
                        ShizukuStep.Get -> Btn(stringResource(R.string.ui_get), GlimGlyphs.download, { c.host.link(edition.page) }, Modifier.snug())
                        ShizukuStep.Connect -> Btn(stringResource(R.string.ui_connect), GlimGlyphs.link, c.host::askShizuku, Modifier.snug())
                        ShizukuStep.Connected -> OkBadge(stringResource(R.string.ui_connected))
                        else -> Btn(stringResource(R.string.ui_open), GlimGlyphs.forward, { c.host.openShizuku(edition) }, Modifier.snug())
                    }
                }
            }
        },
    ) {}
}

@Composable
private fun editionName(edition: ShizukuEdition): String = when (edition) {
    ShizukuEdition.Next -> "Shizuku-Next"
    ShizukuEdition.SkyBoy -> stringResource(R.string.ui_shizuku_sky)
    ShizukuEdition.Shevery -> "Shevery"
    ShizukuEdition.Plus -> "Shizuku+"
    ShizukuEdition.Original -> "Shizuku"
}

private fun aboutEdition(edition: ShizukuEdition): Int = when (edition) {
    ShizukuEdition.Next -> R.string.ui_shizuku_next_sub
    ShizukuEdition.SkyBoy -> R.string.ui_shizuku_sky_sub
    ShizukuEdition.Shevery -> R.string.ui_shizuku_shevery_sub
    ShizukuEdition.Plus -> R.string.ui_shizuku_plus_sub
    ShizukuEdition.Original -> R.string.ui_shizuku_original_sub
}
