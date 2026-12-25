package io.claimtag.jetbrains

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LogicTest {
    private val mask = "ctag_" + "abcdefghijklmnopqrstuvwx27"
    private val secret = Secret(
        "1", "STRIPE_KEY", mask, "sk_" + "test_SHAPEshapeSHAPEshape0000",
        Binding("stripe", "https", "api.stripe.com", listOf("GET", "POST"), "/v1/", "Authorization"),
    )

    @Test fun equalTextsHaveNoFindings() = assertEquals(emptyList<Finding>(), Logic.findSecrets("a\nb", "a\nb"))

    @Test fun findsTheChangedPartOfEachLine() {
        val original = "A=1\nKEY=FAKEoriginal # note\nB=2\nlast FAKEtwo"
        val masked = "A=1\nKEY=$mask # note\nB=2\nlast $mask"
        val found = Logic.findSecrets(original, masked)!!
        assertEquals(2, found.size)
        assertEquals("FAKEoriginal", original.substring(found[0].start, found[0].end))
        assertEquals("FAKEtwo", original.substring(found[1].start, found[1].end))
        assertEquals(mask, found[0].replacement)
    }

    @Test fun applyingTheFindingsGivesTheMaskedText() {
        val original = "a FAKEaaa\nb\nFAKEbbb c FAKEccc"
        val masked = "a $mask\nb\n$mask c $mask"
        var text = original
        // Last finding first, so that earlier offsets stay valid.
        for (f in Logic.findSecrets(original, masked)!!.reversed()) text = text.replaceRange(f.start, f.end, f.replacement)
        assertEquals(masked, text)
    }

    @Test fun aSecretThatSpansLinesMeansTheWholeFile() = assertNull(Logic.findSecrets("-----BEGIN\nFAKE\n-----END", mask))

    @Test fun findsTheMaskUnderThePointer() {
        val text = "first line\nKEY=$mask OTHER=${secret.shapeMask}\nlast"
        val at = text.indexOf(mask) + 6
        val (found, range) = Logic.maskAt(text, at, listOf(secret))!!
        assertEquals("STRIPE_KEY", found.name)
        assertEquals(mask, text.substring(range.first, range.last + 1))
        val shapeAt = text.indexOf(secret.shapeMask!!) + 3
        assertEquals(secret.shapeMask, Logic.maskAt(text, shapeAt, listOf(secret))!!.second.let { text.substring(it.first, it.last + 1) })
        assertNull(Logic.maskAt(text, 2, listOf(secret)))
        assertNull(Logic.maskAt(text, at, emptyList()))
        assertNull(Logic.maskAt("", 0, listOf(secret)))
    }

    @Test fun theHoverNamesTheSecretAndItsBinding() {
        val html = Logic.hoverHtml(secret)
        assertTrue(html.contains("<code>STRIPE_KEY</code>"))
        assertTrue(html.contains("https://api.stripe.com/v1/"))
        assertTrue(Logic.hoverHtml(secret.copy(binding = null)).contains("Not bound"))
    }

    @Test fun aNameCannotInjectHtml() {
        val html = Logic.hoverHtml(secret.copy(name = "<img src=x onerror=alert(1)>"))
        assertFalse(html.contains("<img"))
        assertTrue(html.contains("&lt;img"))
    }

    @Test fun theStatusBarTellsTheFourStatesApart() {
        assertTrue(Logic.statusText(null).first.contains("not running"))
        assertTrue(Logic.statusText(VaultStatus(false, true, 0)).first.contains("no vault"))
        assertTrue(Logic.statusText(VaultStatus(true, true, 0)).first.contains("locked"))
        assertEquals("claimtag: 3", Logic.statusText(VaultStatus(true, false, 3)).first)
    }

    @Test fun readsJson() {
        val v = Json.parse("""{"ok":true,"n":-12,"f":1.5,"s":"a\"b\\c\u00e9\n","list":[1,{"x":null}],"e":{}}""") as Map<*, *>
        assertEquals(true, v["ok"])
        assertEquals(-12L, v["n"])
        assertEquals(1.5, v["f"])
        assertEquals("a\"b\\cé\n", v["s"])
        assertEquals(listOf(1L, mapOf("x" to null)), v["list"])
        assertEquals(emptyMap<String, Any?>(), v["e"])
        for (bad in listOf("", "{", "[1,", "{\"a\"}", "tru", "{} x", "\"abc")) {
            assertTrue("accepted: $bad", runCatching { Json.parse(bad) }.isFailure)
        }
    }
}
