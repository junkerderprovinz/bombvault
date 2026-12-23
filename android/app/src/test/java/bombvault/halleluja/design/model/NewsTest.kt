package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NewsTest {
    private val notes = listOf("v10.9.4.md", "v10.10.0.md", "v10.9.3.md", "v9.9.0.md", "readme.txt")

    @Test
    fun everyReleaseSinceTheOneSeenIsShownNewestFirst() {
        assertEquals(listOf("10.10.0", "10.9.4"), releasesToShow(notes, seen = "10.9.3", running = "10.10.0"))
    }

    @Test
    fun withNothingNewTheRunningReleaseIsShown() {
        assertEquals(listOf("10.9.4"), releasesToShow(notes, seen = "10.9.4", running = "10.9.4"))
    }

    @Test
    fun aBuildWithoutNotesOfItsOwnShowsTheNewestBeforeIt() {
        assertEquals(listOf("10.10.0"), releasesToShow(notes, seen = "10.10.1", running = "10.10.1"))
        assertEquals(listOf("10.9.4"), releasesToShow(notes, seen = "", running = "10.9.9"))
    }

    @Test
    fun aNewInstallHasSeenItsOwnReleaseAndAnUpdateBringsTheDot() {
        val store = PhoneStore(MemoryValues())
        store.beginNews("10.9.4")
        assertFalse(store.newsWaits("10.9.4"))
        store.welcomed = true
        store.beginNews("10.10.0")
        assertTrue(store.newsWaits("10.10.0"))
        store.newsSeen = "10.10.0"
        assertFalse(store.newsWaits("10.10.0"))
    }

    @Test
    fun notesAreReadAsHeadingsPointsAndParagraphs() {
        val text = "Intro with **weight**.\r\n\r\n## Added\n- **One.** See [the page](https://example.org).\n---\n### Small\n* two"
        assertEquals(
            listOf(
                NoteBlock.Text(listOf(NoteSpan("Intro with "), NoteSpan("weight", strong = true), NoteSpan("."))),
                NoteBlock.Heading(listOf(NoteSpan("Added")), large = true),
                NoteBlock.Point(listOf(NoteSpan("One.", strong = true), NoteSpan(" See "), NoteSpan("the page", link = "https://example.org"), NoteSpan("."))),
                NoteBlock.Rule,
                NoteBlock.Heading(listOf(NoteSpan("Small")), large = false),
                NoteBlock.Point(listOf(NoteSpan("two"))),
            ),
            noteBlocks(text),
        )
    }

    @Test
    fun anythingButAWebAddressStaysText() {
        assertEquals(listOf(NoteBlock.Text(listOf(NoteSpan("here")))), noteBlocks("[here](javascript:alert)"))
    }

    @Test
    fun textBetweenBackticksIsCodeAlsoInsideBold() {
        val text = "Under `/config`.\n**Set `KEY` as the [guide](https://example.org) says.** Skips `**/cache/**`."
        assertEquals(
            listOf(
                NoteBlock.Text(listOf(NoteSpan("Under "), NoteSpan("/config", code = true), NoteSpan("."))),
                NoteBlock.Text(
                    listOf(
                        NoteSpan("Set ", strong = true),
                        NoteSpan("KEY", strong = true, code = true),
                        NoteSpan(" as the ", strong = true),
                        NoteSpan("guide", strong = true, link = "https://example.org"),
                        NoteSpan(" says.", strong = true),
                        NoteSpan(" Skips "),
                        NoteSpan("**/cache/**", code = true),
                        NoteSpan("."),
                    ),
                ),
            ),
            noteBlocks(text),
        )
    }
}
