package io.claimtag.jetbrains

import org.junit.AfterClass
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.BeforeClass
import org.junit.Test
import java.io.File
import java.nio.file.Files
import java.nio.file.Path

// Runs the client against a real vault service with fake secrets. The test
// is skipped when the Go programs have not been built.
class VaultClientTest {
    companion object {
        private val bin = File(System.getenv("CLAIMTAG_BIN") ?: "../../bin")
        private var work: Path? = null
        private var daemon: Process? = null
        private lateinit var socket: Path

        // Fake values. None of them opens anything.
        private const val PASSPHRASE = "FAKE-test-passphrase-not-real"
        const val FAKE_KEY = "sk_" + "test_FAKEjetbrainsTEST4f8Kq2ZxW7pLm9Tn3"

        private fun claimtag(vararg args: String, input: String = "", passphrase: Boolean = false) {
            val command = mutableListOf(File(bin, "claimtag").path, *args)
            var passFile: File? = null
            if (passphrase) {
                // The fake passphrase is read from a file opened as standard input's neighbour:
                // the tool takes it from a file descriptor, never from an argument.
                passFile = File(work!!.toFile(), "fake-passphrase").apply { writeText(PASSPHRASE + "\n") }
                command.clear()
                command.addAll(listOf("sh", "-c", "exec \"$0\" \"$@\" --passphrase-fd 3 3<\"${passFile.path}\"", File(bin, "claimtag").path, *args))
            }
            val p = ProcessBuilder(command).redirectErrorStream(true).apply { environment()["CLAIMTAG_HOME"] = work!!.resolve("ct").toString() }.start()
            p.outputStream.use { it.write(input.toByteArray()) }
            val out = p.inputStream.bufferedReader().readText()
            check(p.waitFor() == 0) { "claimtag ${args.first()} failed: $out" }
            passFile?.delete()
        }

        @BeforeClass @JvmStatic fun start() {
            assumeTrue("the Go programs are not built", File(bin, "claimtagd").canExecute())
            val tmp = System.getenv("TMPDIR")?.let { Path.of(it) } ?: Path.of(System.getProperty("java.io.tmpdir"))
            work = Files.createTempDirectory(tmp, "j-")
            val home = Files.createDirectory(work!!.resolve("ct"))
            socket = home.resolve("claimtagd.sock")
            daemon = ProcessBuilder(File(bin, "claimtagd").path, "--broker", "off")
                .redirectErrorStream(true).redirectOutput(ProcessBuilder.Redirect.DISCARD)
                .apply { environment()["CLAIMTAG_HOME"] = home.toString() }.start()
            val until = System.currentTimeMillis() + 10_000
            while (!Files.exists(socket)) {
                check(System.currentTimeMillis() < until) { "claimtagd did not start" }
                Thread.sleep(50)
            }
            claimtag("init", passphrase = true)
            claimtag("add", "STRIPE_KEY", input = FAKE_KEY + "\n")
        }

        @AfterClass @JvmStatic fun stop() {
            daemon?.destroy()
            work?.toFile()?.deleteRecursively()
        }
    }

    @Test fun readsStatusAndList() {
        val client = VaultClient(socket)
        assertEquals(VaultStatus(initialized = true, locked = false, secrets = 1), client.status())
        val list = client.list()!!
        assertEquals(listOf("STRIPE_KEY"), list.map { it.name })
        assertTrue(Logic.MASK.matches(list[0].mask))
        assertFalse(list.toString().contains(FAKE_KEY))
    }

    @Test fun findsAKnownSecretAndGivesTheMask() {
        val client = VaultClient(socket)
        val file = "# config — ünïcode\nSTRIPE=$FAKE_KEY\nDEBUG=1\n"
        val masked = client.maskText(file)!!
        assertEquals(1, masked.hitIds.size)
        val found = Logic.findSecrets(file, masked.text)!!
        assertEquals(1, found.size)
        assertEquals(FAKE_KEY, file.substring(found[0].start, found[0].end))
        assertEquals(client.list()!![0].mask, found[0].replacement)
        assertEquals("STRIPE_KEY", Logic.names(masked.hitIds, client.list()!!))
    }

    @Test fun answersNullWhenNothingListens() {
        assertNull(VaultClient(work!!.resolve("nothing.sock")).status())
    }

    @Test fun findsTheSocketLikeTheGoPrograms() {
        assertEquals(Path.of("/x/claimtagd.sock"), VaultClient.defaultSocket(mapOf("CLAIMTAG_HOME" to "/x")))
        val own = Path.of("/run/u/claimtag/claimtagd.sock")
        val system = Path.of("/run/claimtag/claimtagd.sock")
        val env = mapOf("XDG_RUNTIME_DIR" to "/run/u")
        assertEquals(own, VaultClient.defaultSocket(env) { false })
        assertEquals(system, VaultClient.defaultSocket(env) { it == system })
        assertEquals(own, VaultClient.defaultSocket(env) { true })
        // Each system's own folder. The packaged service's fixed path is tried on Linux only.
        val none = emptyMap<String, String>()
        assertEquals(
            Path.of("/Users/u/Library/Application Support/claimtag/claimtagd.sock"),
            VaultClient.defaultSocket(none, osName = "Mac OS X", home = "/Users/u") { it == system },
        )
        assertEquals(
            Path.of("/c/Users/u/AppData/Local/claimtag/claimtagd.sock"),
            VaultClient.defaultSocket(none, osName = "Windows 11", home = "/c/Users/u") { it == system },
        )
        assertEquals(
            Path.of("/d/local/claimtag/claimtagd.sock"),
            VaultClient.defaultSocket(mapOf("LOCALAPPDATA" to "/d/local"), osName = "Windows 11", home = "/c/Users/u") { false },
        )
    }
}
