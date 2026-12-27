package io.claimtag.jetbrains

import com.intellij.openapi.editor.impl.DocumentImpl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

private const val ORIGINAL = "claimtag.original"
private const val LOOKS_LIKE = "claimtag.looks-like-a-secret"

class LogicTest {
    private fun span(line: Int, from: Int, to: Int) = Span(Place(line, from), Place(line, to))

    @Test fun placesBecomeOffsets() {
        val text = "ab\n\n😀c\nlast"
        val lines = Logic.Lines(text)
        assertEquals(0, lines.offset(Place(0, 0)))
        assertEquals(3, lines.offset(Place(1, 0)))
        assertEquals(text.indexOf('c'), lines.offset(Place(2, 2))) // 😀 counts as two
        assertEquals(text.length, lines.offset(Place(3, 4)))
        // Past the end of a line, and of the text.
        assertEquals(2, lines.offset(Place(0, 99)))
        assertEquals(3, lines.offset(Place(1, 7)))
        assertEquals(text.length, lines.offset(Place(9, 0)))
        assertEquals(0, Logic.Lines("").offset(Place(0, 1)))
    }

    @Test fun makesChangesFromTheEnd() {
        val document = DocumentImpl("a FAKEone b FAKEtwo\nFAKE\nthree c", true) // true: used outside of an IDE
        Logic.apply(document, listOf(Change(span(0, 2, 9), "M1"), Change(Span(Place(1, 0), Place(2, 5)), "M3"), Change(span(0, 12, 19), "M2-longer-than-before")))
        assertEquals("a M1 b M2-longer-than-before\nM3 c", document.text)
    }

    @Test fun findsTheFixesOfAMark() {
        val one = Fix("one", listOf(Change(span(0, 2, 9), "M")), null)
        val other = Fix("other", listOf(Change(span(3, 0, 4), "M")), null)
        val all = Fix("all", one.changes + other.changes, null)
        val store = Fix("store", emptyList(), mapOf("command" to "claimtag.store", "arguments" to listOf(
            Json.parse("""{"uri":"file:///a","range":{"start":{"line":5,"character":1},"end":{"line":5,"character":8}},"name":"KEY"}"""))))
        val fixes = listOf(one, other, store, all)
        assertEquals(listOf(one, all), Logic.fixesFor(Mark(span(0, 2, 9), 1, ORIGINAL, ""), fixes))
        assertEquals(listOf(store), Logic.fixesFor(Mark(span(5, 1, 8), 2, LOOKS_LIKE, ""), fixes))
        assertEquals(emptyList<Fix>(), Logic.fixesFor(Mark(span(7, 0, 3), 2, LOOKS_LIKE, ""), fixes))
    }

    @Test fun sumsUpWhatStandsInAFile() {
        val original = Mark(span(2, 4, 9), 1, ORIGINAL, "m")
        val other = Mark(span(8, 0, 5), 2, LOOKS_LIKE, "m")
        assertNull(Logic.summary(emptyList()))
        assertEquals("claimtag: in this file there is an original of the vault (line 3). Whoever reads the file has it.", Logic.summary(listOf(original)))
        assertEquals("claimtag: in this file there is what looks like a secret (line 9). Whoever reads the file has it.", Logic.summary(listOf(other)))
        assertEquals(
            "claimtag: in this file there is 7 originals of the vault (lines 3, 4, 5, 6, 7 and more), and 2 values that look like secrets (line 9). Whoever reads the file has it.",
            Logic.summary((2..8).map { Mark(span(it, 0, 3), 1, ORIGINAL, "m") } + other + other),
        )
        assertEquals("claimtag: too large", Logic.summary(listOf(Mark(span(0, 0, 1), 3, "claimtag.too-large", "too large"))))
        val one = Fix("one", listOf(Change(span(0, 2, 9), "M")), null)
        assertEquals(one.changes, Logic.allMasks(listOf(one, Fix("store", emptyList(), emptyMap<String, Any>()))))
        assertEquals(emptyList<Change>(), Logic.allMasks(emptyList()))
    }

    @Test fun writesAddresses() {
        assertEquals("file:///home/dev/a%20b/c%23%3F.env", Logic.address("/home/dev/a b/c#?.env", "c#?.env"))
        assertEquals("file:///C:/Users/dev/%C3%BC.env", Logic.address("C:/Users/dev/ü.env", "ü.env"))
        assertEquals("untitled:scratch.txt", Logic.address(null, "scratch.txt"))
        assertEquals("untitled:text", Logic.address(null, ""))
    }

    @Test fun findsTheProgram() {
        fun find(env: Map<String, String>, os: String, vararg there: String) =
            Logic.findProgram(env, os, userHome = if (os == "Windows 11") "C:\\Users\\dev" else "/home/dev", arch = "amd64") { it in there }?.path
        assertEquals("/opt/x/claimtag", find(mapOf("PATH" to "/usr/bin:/opt/x"), "Linux", "/opt/x/claimtag", "/home/dev/.local/bin/claimtag"))
        assertEquals("/home/dev/.local/bin/claimtag", find(mapOf("PATH" to "/usr/bin"), "Linux", "/home/dev/.local/bin/claimtag"))
        assertEquals("/else/.local/bin/claimtag", find(mapOf("HOME" to "/else"), "Linux", "/else/.local/bin/claimtag", "/home/dev/.local/bin/claimtag"))
        assertEquals("/opt/homebrew/bin/claimtag", find(emptyMap(), "Mac OS X", "/opt/homebrew/bin/claimtag"))
        assertNull(find(mapOf("PATH" to "/usr/bin"), "Linux"))
        // Not from a folder that depends on where the IDE was started.
        assertNull(find(mapOf("PATH" to ":.:bin"), "Linux", "claimtag", "./claimtag", "bin/claimtag", "/claimtag"))
        // Windows: a program, and never a script, which would need a shell.
        val npm = "C:\\Users\\dev\\AppData\\Roaming\\npm"
        val inside = "$npm\\node_modules\\claimtag\\vendor\\win32-amd64\\claimtag.exe"
        assertEquals(inside, find(mapOf("Path" to "C:\\Windows;$npm"), "Windows 11", "$npm\\claimtag.cmd", inside))
        assertNull(find(mapOf("Path" to npm), "Windows 11", "$npm\\claimtag.cmd"))
        assertEquals("D:\\L\\Programs\\claimtag\\claimtag.exe", find(mapOf("LOCALAPPDATA" to "D:\\L"), "Windows 11", "D:\\L\\Programs\\claimtag\\claimtag.exe"))
        assertNull(find(mapOf("Path" to "tools;\\tools"), "Windows 11", "tools\\claimtag.exe", "\\tools\\claimtag.exe"))
    }

    @Test fun theHoverIsPlainText() {
        assertEquals("a<br><br>&lt;img src=x&gt; &amp; b<br>c", Logic.hoverHtml("a\n\n<img src=x> & b\nc\n"))
    }

    @Test fun theStatusBarTellsTheStatesApart() {
        val texts = listOf(null, VaultState("none", 0), VaultState("locked", 0), VaultState("down", 0), VaultState("open", 3)).map { Logic.statusText(it).first }
        assertEquals(listOf("claimtag: not found", "claimtag: no vault", "claimtag: locked", "claimtag: not running", "claimtag: 3"), texts)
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

    @Test fun writesJson() {
        val value = mapOf("s" to "a\"b\\c\nd\u0001 é 😀", "n" to 12L, "f" to 1.5, "t" to true, "nothing" to null, "list" to listOf(1L, emptyMap<String, Any>(), "x"))
        val text = Json.write(value)
        assertEquals(value, Json.parse(text))
        assertFalse(text.contains('\n'))
        // Half of a pair is no character. It must come through all the same.
        assertEquals("\"\\ud83d\"", Json.write("😀".take(1)))
        assertTrue(runCatching { Json.write(File("x")) }.isFailure)
    }
}
