package io.claimtag.jetbrains

import com.intellij.openapi.editor.impl.DocumentImpl
import org.junit.AfterClass
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.BeforeClass
import org.junit.Test
import java.io.File
import java.nio.file.Files
import java.nio.file.Path
import java.util.concurrent.ConcurrentLinkedQueue
import kotlin.concurrent.thread

// Runs the client against the real "claimtag lsp" and a real vault with fake
// secrets. It is skipped when the Go programs have not been built.
class LanguageServerTest {
    companion object {
        private val bin = File(System.getenv("CLAIMTAG_BIN") ?: "../../bin").absoluteFile
        private var work: Path? = null
        private var daemon: Process? = null
        private lateinit var environment: Map<String, String>

        // Fake values. None of them opens anything.
        private const val PASSPHRASE = "FAKE-test-passphrase-not-real"
        private const val STRIPE = "sk_" + "test_FAKEjetbrainsTEST4f8Kq2ZxW7pLm9Tn3"
        private const val DATABASE = "FAKE-database-Pw-81kfZq0Lx"

        private fun claimtag(vararg args: String, input: String = "", passphrase: Boolean = false): String {
            val program = File(bin, "claimtag").path
            var file: File? = null
            val command = if (passphrase) {
                // The passphrase is read from an open file, never from an argument.
                file = File(work!!.toFile(), "fake-passphrase").apply { writeText(PASSPHRASE + "\n") }
                listOf("sh", "-c", "exec \"$0\" \"$@\" --passphrase-fd 3 3<\"${file.path}\"", program, *args)
            } else {
                listOf(program, *args)
            }
            val p = ProcessBuilder(command).redirectErrorStream(true).apply { environment().clear(); environment().putAll(environment) }.start()
            p.outputStream.use { it.write(input.toByteArray()) }
            val out = p.inputStream.bufferedReader().readText()
            check(p.waitFor() == 0) { "claimtag ${args.first()} failed: $out" }
            file?.delete()
            return out
        }

        @BeforeClass @JvmStatic fun start() {
            assumeTrue("the Go programs are not built", File(bin, "claimtagd").canExecute())
            val tmp = System.getenv("TMPDIR")?.let { Path.of(it) } ?: Path.of(System.getProperty("java.io.tmpdir"))
            work = Files.createTempDirectory(tmp, "j-")
            val home = Files.createDirectory(work!!.resolve("ct"))
            environment = System.getenv() + mapOf("HOME" to work.toString(), "CLAIMTAG_HOME" to home.toString())
            daemon = ProcessBuilder(File(bin, "claimtagd").path, "--broker", "off", "--agent-callers", "allow")
                .redirectErrorStream(true).redirectOutput(ProcessBuilder.Redirect.DISCARD)
                .apply { environment().clear(); environment().putAll(environment) }.start()
            val until = System.currentTimeMillis() + 10_000
            while (!Files.exists(home.resolve("claimtagd.sock"))) {
                check(System.currentTimeMillis() < until) { "claimtagd did not start" }
                Thread.sleep(50)
            }
            claimtag("init", passphrase = true)
            claimtag("add", "STRIPE_KEY", input = STRIPE + "\n")
            claimtag("add", "DB_PASSWORD", input = DATABASE + "\n")
        }

        @AfterClass @JvmStatic fun stop() {
            daemon?.destroy()
            work?.toFile()?.deleteRecursively()
        }
    }

    private val said = ConcurrentLinkedQueue<String>()

    private fun server(env: Map<String, String> = environment, use: (LanguageServer) -> Unit) =
        LanguageServer(File(bin, "claimtag"), env) { _, text -> said.add(text) }.use(use)

    // "true": a document that is used outside of an IDE.
    private fun document(text: String) = DocumentImpl(text, true)

    private fun Mark.of(text: String) = Logic.Lines(text).let { text.substring(it.offset(span.start), it.offset(span.end)) }

    private val mask = Regex("ctag_[a-z2-7]{26}")

    @Test fun marksOriginalsAndPutsTheMasksIn() = server { s ->
        val text = "# config: ünïcode 😀\nSTRIPE=$STRIPE\nDEBUG=1\n😀 \"$DATABASE\" $STRIPE\n"
        val looked = s.look("file:///project/a.conf", text)!!
        assertEquals(listOf(STRIPE, DATABASE, STRIPE), looked.marks.map { it.of(text) })
        assertTrue(looked.marks.all { it.severity == 1 && it.isOriginal && it.hasPlace && !it.message.contains("FAKE") })
        assertTrue(looked.marks[1].message.contains("DB_PASSWORD"))
        for (mark in looked.marks) {
            val (one, all) = Logic.fixesFor(mark, looked.fixes)
            val document = document(text)
            Logic.apply(document, one.changes)
            assertEquals(2, listOf(STRIPE, DATABASE).sumOf { Regex.fromLiteral(it).findAll(document.text).count() })
            assertEquals(3, all.changes.size)
        }
        val document = document(text)
        Logic.apply(document, s.masks("file:///project/a.conf", text)!!)
        assertFalse(document.text.contains("FAKE"))
        assertEquals(3, mask.findAll(document.text).count())
        assertEquals(emptyList<Mark>(), s.look("file:///project/a.conf", document.text)!!.marks)
        assertEquals(emptyList<Change>(), s.masks("file:///project/a.conf", document.text)!!)
    }

    @Test fun marksWhatLooksLikeASecretAndStoresIt() = server { s ->
        val unknown = "ghp_" + "FAKE4f8Kq2ZxW7pLm9Tn3bV5cR1yH6uJ0dSe"
        val text = "x = 1\ntoken: $unknown\n"
        val looked = s.look("file:///project/new.yaml", text)!!
        val mark = looked.marks.single()
        assertEquals(unknown, mark.of(text))
        assertTrue(mark.severity == 2 && !mark.isOriginal && mark.hasPlace)
        // What only looks like one is not changed on a save.
        assertEquals(emptyList<Change>(), s.masks("file:///project/new.yaml", text)!!)
        val fix = Logic.fixesFor(mark, looked.fixes).single()
        assertFalse(fix.toString().contains(unknown))

        val document = document(text)
        s.run("file:///project/new.yaml", document.text, fix.command!!) { changes -> Logic.apply(document, changes); true }
        assertTrue(document.text, Regex("x = 1\ntoken: ${mask.pattern}\n").matches(document.text))
        assertTrue(said.single(), said.single().contains("is in the vault, and its mask is in the file"))
        assertEquals(VaultState("open", 3), s.status())

        // A text that has changed since: nothing is stored.
        said.clear()
        s.run("file:///project/new.yaml", "something else\n", fix.command) { error("no change was asked for") }
        assertTrue(said.single(), said.single().contains("Nothing was put into the vault"))

        // The change that could not be made.
        said.clear()
        val other = "glpat-" + "FAKEq7Wm3Zx9Lp2Vb6N"
        val again = s.look("file:///project/b.yaml", "token: $other\n")!!
        s.run("file:///project/b.yaml", "token: $other\n", again.fixes.single().command!!) { false }
        assertTrue(said.single(), said.single().contains("The original still stands there"))
        for (name in listOf("GITHUB_TOKEN", "token")) claimtag("remove", name)
    }

    @Test fun saysWhatAMaskStandsFor() = server { s ->
        val masked = document("KEY=$STRIPE x")
        Logic.apply(masked, s.masks("untitled:line", masked.text)!!)
        val says = s.hover("untitled:line", masked.text, Place(0, 9))!!
        assertTrue(says, says.contains("claimtag mask for STRIPE_KEY"))
        assertNull(s.hover("untitled:line", masked.text, Place(0, 1)))
        assertNull(s.hover("untitled:line", "", Place(0, 0)))
    }

    @Test fun manyQuestionsAtOnce() = server { s ->
        val wrong = ConcurrentLinkedQueue<String>()
        (1..8).map { t ->
            thread {
                repeat(25) { i ->
                    // The same file each time, with another text in it.
                    val text = "\n".repeat(t) + (if (i % 2 == 0) "a=$STRIPE\n" else "nothing\n")
                    val marks = s.look("file:///project/a.conf", text)?.marks
                    if (marks?.map { it.span.start.line } != if (i % 2 == 0) listOf(t) else emptyList<Int>()) wrong.add("$t/$i: $marks")
                }
            }
        }.forEach { it.join() }
        assertEquals(emptyList<String>(), wrong.toList())
    }

    @Test fun aLargeText() = server { s ->
        val text = "line of text without anything in it\n".repeat(100_000) + "last=$STRIPE"
        assertEquals(100_000, s.look("file:///project/large.txt", text)!!.marks.single().span.start.line)
    }

    @Test fun theWaitingCanBeEnded() = server { s ->
        val text = "line of text without anything in it\n".repeat(150_000)
        var asked = 0
        val began = System.currentTimeMillis()
        val problem = runCatching { s.look("file:///project/large.txt", text) { if (++asked == 3) error("somebody types") } }.exceptionOrNull()
        assertEquals("somebody types", problem?.message)
        assertTrue("${System.currentTimeMillis() - began} ms", System.currentTimeMillis() - began < 1000)
        // The next question is answered all the same.
        assertEquals(1, s.look("file:///project/a.conf", "a=$STRIPE\n")!!.marks.size)
    }

    @Test fun withoutAVault() {
        val nothing = Files.createDirectory(work!!.resolve("nothing"))
        server(environment + ("CLAIMTAG_HOME" to nothing.toString())) { s ->
            assertEquals("down", s.status()?.state)
            // Only the vault knows this one, and it is not asked for its opinion of "a".
            assertEquals(emptyList<Mark>(), s.look("untitled:a", "a $DATABASE b")!!.marks)
            assertFalse(s.look("file:///project/a.conf", "STRIPE=$STRIPE\n")!!.marks.single().isOriginal)
            assertEquals(emptyList<Change>(), s.masks("file:///project/a.conf", "STRIPE=$STRIPE\n")!!)
        }
    }

    @Test fun aProgramThatEndsOrIsNoServer() {
        for (script in listOf("exit 2", "echo 'claimtag: unknown command'", "printf 'Content-Length: 99999999999\\r\\n\\r\\n'; sleep 20", "yes | tr -d '\\n'")) {
            val file = Files.createTempFile(work!!, "not-a-server", "").toFile()
            file.writeText("#!/bin/sh\n$script\n")
            file.setExecutable(true)
            val began = System.currentTimeMillis()
            LanguageServer(file, environment) { _, _ -> }.use { s ->
                assertFalse(script, s.alive)
                assertNull(s.status())
                assertNull(s.look("untitled:a", "a"))
            }
            assertTrue("$script: ${System.currentTimeMillis() - began} ms", System.currentTimeMillis() - began < 5000)
        }
        assertNotNull(runCatching { LanguageServer(File("/nothing/here"), environment) { _, _ -> } }.exceptionOrNull())
    }
}
