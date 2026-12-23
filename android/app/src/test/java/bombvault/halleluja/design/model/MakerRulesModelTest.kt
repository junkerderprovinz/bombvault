package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MakerRulesModelTest {
    @Test
    fun everyBrandBelongsToItsMaker() {
        val makers = mapOf(
            "Xiaomi" to PhoneMaker.Xiaomi, "Redmi" to PhoneMaker.Xiaomi, "POCO" to PhoneMaker.Xiaomi,
            "OnePlus" to PhoneMaker.OnePlus,
            "OPPO" to PhoneMaker.Oppo, "realme" to PhoneMaker.Oppo,
            "vivo" to PhoneMaker.Vivo, "iQOO" to PhoneMaker.Vivo,
            "HUAWEI" to PhoneMaker.Huawei, "HONOR" to PhoneMaker.Huawei,
            "samsung" to PhoneMaker.Samsung,
            "asus" to PhoneMaker.Asus,
        )
        assertEquals(makers, makers.keys.associateWith(PhoneMaker::of))
        assertEquals(PhoneMaker.entries.toSet(), makers.values.toSet())
    }

    @Test
    fun theRowIsShownOnlyOnPhonesWithRulesOfTheirOwn() {
        assertTrue(rules("samsung").shown)
        for (other in listOf("Google", "Fairphone", "motorola", "")) assertFalse(other, rules(other).shown)
    }

    @Test
    fun theFirstPageThePhoneHasOpens() {
        val pages = PhoneMaker.Xiaomi.pages
        val tried = mutableListOf<MakerPage>()
        var details = 0

        assertTrue(rules("Xiaomi", { tried += it; it == pages.first() }, { details++; true }).open())
        assertEquals(pages.take(1), tried)

        tried.clear()
        assertTrue(rules("Xiaomi", { tried += it; it == pages.last() }, { details++; true }).open())
        assertEquals(pages, tried)
        assertEquals(0, details)
    }

    @Test
    fun theAppDetailsOpenWhenThePhoneHasNoneOfThePages() {
        var details = 0
        assertTrue(rules("asus", { false }, { details++; true }).open())
        assertEquals(1, details)
        assertFalse(rules("asus", { false }, { false }).open())
    }

    private fun rules(manufacturer: String, page: (MakerPage) -> Boolean = { true }, details: () -> Boolean = { true }) =
        MakerRulesModel(manufacturer, page, details)
}
