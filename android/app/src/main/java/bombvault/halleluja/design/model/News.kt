package bombvault.halleluja.design.model

private val NOTES = Regex("v(\\d+\\.\\d+\\.\\d+)\\.md")

private val ByRelease = Comparator<String> { a, b ->
    val (x, y) = listOf(a, b).map { it.split('.').map(String::toInt) }
    x.zip(y).map { (m, n) -> m.compareTo(n) }.firstOrNull { it != 0 } ?: 0
}

/** The releases among the note files [names] that came after [seen], the newest first, or the [running] one when nothing is new. */
fun releasesToShow(names: List<String>, seen: String, running: String): List<String> {
    val known = names.mapNotNull { NOTES.matchEntire(it)?.groupValues?.get(1) }
        .filter { ByRelease.compare(it, running) <= 0 }
        .sortedWith(ByRelease.reversed())
    val new = if (seen.isEmpty()) emptyList() else known.filter { ByRelease.compare(it, seen) > 0 }
    return new.ifEmpty { known.take(1) }
}

data class NoteSpan(val text: String, val strong: Boolean = false, val link: String? = null, val code: Boolean = false)

/** One block of a release's notes, which use a small part of Markdown. */
sealed interface NoteBlock {
    data class Heading(val spans: List<NoteSpan>, val large: Boolean) : NoteBlock
    data class Point(val spans: List<NoteSpan>) : NoteBlock
    data class Text(val spans: List<NoteSpan>) : NoteBlock
    data object Rule : NoteBlock
}

private val RULE = Regex("([-*_])\\1{2,}")
private val HEADING = Regex("(#{1,6})\\s+(.*)")
private val POINT = Regex("[-*]\\s+(.*)")
private val INLINE = Regex("`([^`]+)`|\\[([^]]+)]\\(([^)]+)\\)|\\*\\*((?:`[^`]+`|[^*`])+)\\*\\*")

fun noteBlocks(text: String): List<NoteBlock> = text.lines().map { it.trim() }.filter { it.isNotEmpty() }.map { line ->
    val heading = HEADING.matchEntire(line)
    val point = POINT.matchEntire(line)
    when {
        RULE.matches(line) -> NoteBlock.Rule
        heading != null -> NoteBlock.Heading(spans(heading.groupValues[2]), heading.groupValues[1].length <= 2)
        point != null -> NoteBlock.Point(spans(point.groupValues[1]))
        else -> NoteBlock.Text(spans(line))
    }
}

private fun spans(line: String, strong: Boolean = false): List<NoteSpan> = buildList {
    var at = 0
    for (m in INLINE.findAll(line)) {
        if (m.range.first > at) add(NoteSpan(line.substring(at, m.range.first), strong))
        val (code, label, address, bold) = m.destructured
        when {
            code.isNotEmpty() -> add(NoteSpan(code, strong, code = true))
            bold.isNotEmpty() -> addAll(spans(bold, strong = true))
            else -> add(NoteSpan(label, strong, link = address.takeIf { it.startsWith("https://") || it.startsWith("http://") }))
        }
        at = m.range.last + 1
    }
    if (at < line.length) add(NoteSpan(line.substring(at), strong))
}
