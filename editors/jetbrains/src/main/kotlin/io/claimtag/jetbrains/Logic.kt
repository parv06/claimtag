package io.claimtag.jetbrains

import com.intellij.openapi.editor.Document
import java.io.File
import java.net.URI

// The parts of the plugin that do not need the IDE, so plain unit tests can
// check them. The IDE classes in the other files call these functions.
object Logic {
    /**
     * Turns places of the server's into offsets of a text. The IDE keeps every
     * text with a plain line feed at the end of each line.
     */
    class Lines(private val text: String) {
        private val starts: IntArray = buildList {
            add(0)
            text.forEachIndexed { i, c -> if (c == '\n') add(i + 1) }
        }.toIntArray()

        fun offset(p: Place): Int {
            if (p.line >= starts.size) return text.length
            val end = if (p.line + 1 < starts.size) starts[p.line + 1] - 1 else text.length
            return (starts[p.line] + p.character).coerceIn(starts[p.line], end)
        }
    }

    /** Makes changes to a document, the last one first, so that the places of the others stay right. */
    fun apply(document: Document, changes: List<Change>) {
        val lines = Lines(document.text)
        for (c in changes.sortedByDescending { lines.offset(it.span.start) }) {
            document.replaceString(lines.offset(c.span.start), lines.offset(c.span.end), c.text)
        }
    }

    /** The fixes for a mark: the one that changes this place, or stores what stands there, and the one for all originals. */
    fun fixesFor(mark: Mark, fixes: List<Fix>): List<Fix> = fixes.filter { fix ->
        val argument = (fix.command?.get("arguments") as? List<*>)?.firstOrNull() as? Map<*, *>
        when {
            argument != null -> LanguageServer.span(argument["range"]) == mark.span
            fix.changes.size > 1 -> mark.isOriginal
            else -> fix.changes.singleOrNull()?.span == mark.span
        }
    }

    /** The changes that put a mask in the place of every original. */
    fun allMasks(fixes: List<Fix>): List<Change> = fixes.map { it.changes }.maxByOrNull { it.size }.orEmpty()

    /** What stands in a file, in a sentence for the line above its text. Null when there is nothing to say. */
    fun summary(marks: List<Mark>): String? {
        fun lines(of: List<Mark>): String {
            val at = of.map { it.span.start.line + 1 }.distinct()
            val shown = at.take(5).joinToString(", ") + if (at.size > 5) " and more" else ""
            return if (at.size == 1) "line $shown" else "lines $shown"
        }
        val (originals, others) = marks.filter { it.hasPlace }.partition { it.isOriginal }
        val parts = listOfNotNull(
            originals.takeIf { it.isNotEmpty() }?.let { "${if (it.size == 1) "an original" else "${it.size} originals"} of the vault (${lines(it)})" },
            others.takeIf { it.isNotEmpty() }?.let { "${if (it.size == 1) "what looks like a secret" else "${it.size} values that look like secrets"} (${lines(it)})" },
        )
        if (parts.isEmpty()) return marks.firstOrNull()?.let { "claimtag: ${it.message}" }
        return "claimtag: in this file there is ${parts.joinToString(", and ")}. Whoever reads the file has it."
    }

    /** The address of a file for the server. A text that is in no file here has its name only. */
    fun address(localPath: String?, name: String): String = when {
        localPath == null -> URI("untitled", name.ifEmpty { "text" }, null).toASCIIString()
        localPath.startsWith("/") -> URI("file", "", localPath, null).toASCIIString()
        else -> URI("file", "", "/$localPath", null).toASCIIString() // C:/Users/...
    }

    /**
     * The claimtag program: looked up on the PATH, and then where the
     * installers put it, because an IDE that was started from a menu may have
     * been given another PATH than a terminal. A folder that is not named in
     * full is left out: it could lie in the project that is open.
     */
    fun findProgram(
        environment: Map<String, String>,
        osName: String = System.getProperty("os.name") ?: "",
        userHome: String = System.getProperty("user.home") ?: "",
        arch: String = System.getProperty("os.arch") ?: "",
        exists: (String) -> Boolean = { File(it).isFile },
    ): File? {
        val windows = osName.lowercase().startsWith("windows")
        // Java does not ask $HOME. The install script, and the vault, do.
        val home = environment["HOME"]?.takeIf { it.startsWith("/") && !windows } ?: userHome
        val separator = if (windows) '\\' else '/'
        val path = (environment["PATH"] ?: environment["Path"] ?: "").split(if (windows) ';' else ':').map { it.trim('"') }
        val usual = if (windows) {
            listOf((environment["LOCALAPPDATA"]?.takeIf { it.isNotEmpty() } ?: "$home\\AppData\\Local") + "\\Programs\\claimtag")
        } else {
            listOf("$home/.local/bin", "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin")
        }
        // On Windows npm puts a script on the PATH, and the program itself in a
        // folder next to it.
        val names = if (windows) {
            listOf("claimtag.exe", "node_modules\\claimtag\\vendor\\win32-${if (arch == "aarch64") "arm64" else "amd64"}\\claimtag.exe")
        } else {
            listOf("claimtag")
        }
        for (dir in path + usual) {
            val full = if (windows) Regex("""[A-Za-z]:[\\/].*|\\\\.*""").matches(dir) else dir.startsWith("/")
            if (!full) continue
            for (name in names) (dir.trimEnd(separator) + separator + name).let { if (exists(it)) return File(it) }
        }
        return null
    }

    /** The hover text, as HTML. Names and hosts come from the vault, so they are escaped. */
    fun hoverHtml(text: String): String =
        text.trim().split("\n\n").joinToString("<br><br>") { esc(it).replace("\n", "<br>") }

    fun esc(s: String): String =
        s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;")

    /** The status bar text and its tooltip. Null: the program was not found, or does not know "claimtag lsp". */
    fun statusText(status: VaultState?): Pair<String, String> = when (status?.state) {
        "open" -> "claimtag: ${status.secrets}" to "The vault is unlocked and holds ${status.secrets} secret(s). Open files are checked for them, and for what looks like one."
        "locked" -> "claimtag: locked" to "The vault is locked. Run \"claimtag unlock\" in a terminal. Until then only what looks like a secret is marked."
        "none" -> "claimtag: no vault" to "No vault yet. Run \"claimtag init\" in a terminal. Until then only what looks like a secret is marked."
        "down" -> "claimtag: not running" to "The vault service (claimtagd) is not running. Only what looks like a secret is marked."
        else -> "claimtag: not found" to "The claimtag program was not found, or is too old to know \"claimtag lsp\". Open files are not checked."
    }
}
