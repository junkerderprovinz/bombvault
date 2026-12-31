package bombvault.halleluja.design.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.title

@Composable
fun NoticePage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_look_notices)) {
    Card {
        NoticeKind.entries.forEach { kind ->
            val tip = when (kind) {
                NoticeKind.Failed -> null
                NoticeKind.Overdue -> stringResource(R.string.ui_notice_overdue_tip)
                NoticeKind.Damaged -> stringResource(R.string.ui_notice_damaged_tip)
                NoticeKind.Comeback -> stringResource(R.string.ui_notice_comeback_tip)
                NoticeKind.Changed -> stringResource(R.string.ui_notice_changed_tip)
            }
            SwitchRow(stringResource(kind.title), kind in host.notices, { c.host.useNotice(kind, it) }, tip)
        }
        QuietRow(c, host)
    }
}
