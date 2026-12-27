package io.claimtag.jetbrains

import java.io.BufferedInputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

// LanguageServer is the client for "claimtag lsp", a program of claimtag's own.
// That program looks at a text, asks the vault, and answers in the Language
// Server Protocol on standard input and output: header lines, an empty line,
// and one JSON message.
//
// What comes back are names, places and masks. No message holds a secret.

/** A place in a text: line and character, both from 0. A character is a UTF-16 unit, as in a Kotlin string. */
data class Place(val line: Int, val character: Int)

data class Span(val start: Place, val end: Place)

/** Something that is marked in a text. Severity 1 is an error, 2 a warning, 3 a remark. */
data class Mark(val span: Span, val severity: Int, val code: String, val message: String) {
    val isOriginal get() = code == "claimtag.original"

    /** False when it is about the file as a whole. */
    val hasPlace get() = isOriginal || code == "claimtag.looks-like-a-secret"
}

data class Change(val span: Span, val text: String)

/** A way to put things right: either the changes themselves, or a command that the server runs. */
data class Fix(val title: String, val changes: List<Change>, val command: Map<*, *>?)

class Looked(val marks: List<Mark>, val fixes: List<Fix>)

/** How the vault is: "open", "locked", "none" (no vault yet) or "down" (its service does not run). */
data class VaultState(val state: String, val secrets: Int)

class LanguageServer(
    program: File,
    environment: Map<String, String>,
    private val say: (warning: Boolean, text: String) -> Unit,
) : AutoCloseable {
    private val process: Process = ProcessBuilder(program.path, "lsp")
        .redirectError(ProcessBuilder.Redirect.DISCARD)
        .apply { environment().clear(); environment().putAll(environment) }
        .start()
    private val output = process.outputStream
    private val waiting = ConcurrentHashMap<Long, CompletableFuture<Any?>>() // questions, by their number
    private val marks = ConcurrentHashMap<String, List<Mark>>()              // by the address of the text
    private val changing = ConcurrentHashMap<String, (List<Change>) -> Boolean>()
    private val said = LinkedBlockingQueue<String>()
    private val number = AtomicLong()
    private val closed = AtomicBoolean()

    /** False when the program has ended, or is one that does not know the command. */
    val alive: Boolean get() = !closed.get() && process.isAlive

    init {
        Thread({ read(BufferedInputStream(process.inputStream)) }, "claimtag lsp").apply { isDaemon = true }.start()
        val hello = ask(
            "initialize",
            mapOf(
                "processId" to ProcessHandle.current().pid(),
                "rootUri" to null,
                "initializationOptions" to mapOf("showsStatus" to true),
                "capabilities" to mapOf(
                    "workspace" to mapOf("applyEdit" to true, "workspaceEdit" to mapOf("documentChanges" to true)),
                    "textDocument" to mapOf(
                        "codeAction" to mapOf("codeActionLiteralSupport" to mapOf("codeActionKind" to mapOf("valueSet" to listOf("quickfix", FIX_ALL)))),
                        "hover" to mapOf("contentFormat" to listOf("plaintext")),
                    ),
                ),
            ),
            10,
        )
        if (hello == null) close() else tell("initialized", emptyMap<String, Any>())
    }

    /**
     * What is marked in a text, and what can be done about it. Null when there
     * is no answer. "meanwhile" is called again and again until there is one. It
     * can end the waiting with an exception.
     */
    fun look(address: String, text: String, meanwhile: () -> Unit = {}): Looked? = opened(address, text) { uri ->
        // Asking for the fixes makes the server look at once, and it sends the
        // marks before it answers.
        fixes(uri, text, emptyList(), 10, meanwhile)?.let { Looked(marks[uri].orEmpty(), it) }
    }

    /** The changes that put a mask in the place of every original in a text. Null when there is no answer. */
    fun masks(address: String, text: String): List<Change>? = opened(address, text) { uri ->
        fixes(uri, text, listOf(FIX_ALL), 2)?.flatMap { it.changes }
    }

    /** What the mask at a place of a text stands for, or null when there is none. */
    fun hover(address: String, text: String, at: Place, meanwhile: () -> Unit = {}): String? = opened(address, text) { uri ->
        val answer = ask("textDocument/hover", mapOf("textDocument" to mapOf("uri" to uri), "position" to json(at)), 2, meanwhile) as? Map<*, *>
        (answer?.get("contents") as? Map<*, *>)?.get("value") as? String
    }

    /**
     * Has the server do what the command of a fix stands for: it puts a value
     * into the vault, and then asks for the change that puts its mask in.
     */
    @Synchronized
    fun run(address: String, text: String, command: Map<*, *>, change: (List<Change>) -> Boolean) = opened(address, text) { uri ->
        val argument = (command["arguments"] as? List<*>)?.firstOrNull() as? Map<*, *>
        val here = mapOf("uri" to uri, "range" to argument?.get("range"), "name" to argument?.get("name"))
        said.clear()
        changing[uri] = change
        ask("workspace/executeCommand", mapOf("command" to command["command"], "arguments" to listOf(here)), 10)
        // It asks for the change, and says how it went, after it has answered.
        said.poll(10, TimeUnit.SECONDS)
        changing.remove(uri)
    }

    fun status(): VaultState? {
        val answer = ask("claimtag/status", emptyMap<String, Any>(), 10) as? Map<*, *> ?: return null
        return VaultState(answer["state"] as? String ?: "down", (answer["secrets"] as? Number)?.toInt() ?: 0)
    }

    override fun close() {
        if (!closed.compareAndSet(false, true)) return
        waiting.values.forEach { it.complete(null) }
        runCatching { output.close() } // the program ends when its input does
    }

    // Every question opens the text anew, at an address of its own: the server
    // pays no attention to what stands behind a "#". So it never holds a text
    // that the IDE has changed since, and no question waits for another one.
    private fun <T> opened(address: String, text: String, ask: (String) -> T): T {
        val uri = "$address#${number.incrementAndGet()}"
        tell("textDocument/didOpen", mapOf("textDocument" to mapOf("uri" to uri, "languageId" to "text", "version" to 1, "text" to text)))
        try {
            return ask(uri)
        } finally {
            tell("textDocument/didClose", mapOf("textDocument" to mapOf("uri" to uri)))
        }
    }

    private fun fixes(uri: String, text: String, only: List<String>, seconds: Long, meanwhile: () -> Unit = {}): List<Fix>? {
        val whole = Span(Place(0, 0), Place(text.count { it == '\n' } + 1, 0))
        val context = mapOf("diagnostics" to emptyList<Any>()) + if (only.isEmpty()) emptyMap() else mapOf("only" to only)
        val answer = ask("textDocument/codeAction", mapOf("textDocument" to mapOf("uri" to uri), "range" to json(whole), "context" to context), seconds, meanwhile)
        return (answer as? List<*>)?.filterIsInstance<Map<*, *>>()?.map { Fix(it["title"] as? String ?: "", changes(it["edit"]), it["command"] as? Map<*, *>) }
    }

    private fun tell(method: String, params: Any?) = send(mapOf("jsonrpc" to "2.0", "method" to method, "params" to params))

    // ask returns null when there is no answer in time, whatever the reason.
    private fun ask(method: String, params: Any?, seconds: Long, meanwhile: () -> Unit = {}): Any? {
        val id = number.incrementAndGet()
        val answer = CompletableFuture<Any?>()
        waiting[id] = answer
        try {
            if (closed.get()) return null // else close() finds the question and answers it
            send(mapOf("jsonrpc" to "2.0", "id" to id, "method" to method, "params" to params))
            val end = System.nanoTime() + TimeUnit.SECONDS.toNanos(seconds)
            while (System.nanoTime() < end) {
                try {
                    return answer.get(10, TimeUnit.MILLISECONDS)
                } catch (e: TimeoutException) {
                    meanwhile()
                }
            }
            return null
        } finally {
            waiting.remove(id)
        }
    }

    private fun send(message: Map<String, Any?>) {
        val body = Json.write(message).toByteArray(Charsets.UTF_8)
        try {
            synchronized(output) {
                output.write("Content-Length: ${body.size}\r\n\r\n".toByteArray(Charsets.US_ASCII))
                output.write(body)
                output.flush()
            }
        } catch (e: IOException) {
            close() // the program has ended
        }
    }

    private fun read(input: InputStream) {
        try {
            while (true) {
                val length = header(input) ?: break
                (Json.parse(String(input.readNBytes(length), Charsets.UTF_8)) as? Map<*, *>)?.let(::handle)
            }
        } catch (e: Exception) {
            process.destroy() // this is not the protocol, or it was cut off
        }
        close()
    }

    // header reads the lines before a message and returns its length, or null
    // at the end of the stream.
    private fun header(input: InputStream): Int? {
        var length: Int? = null
        val line = StringBuilder()
        while (true) {
            val c = input.read()
            if (c < 0) return null
            if (c != '\n'.code) {
                require(line.length < 1000) { "no header" }
                line.append(c.toChar())
                continue
            }
            val text = line.trim().toString()
            line.clear()
            if (text.isEmpty()) return requireNotNull(length) { "no length" }
            if (text.startsWith("Content-Length:", ignoreCase = true)) {
                length = text.substringAfter(':').trim().toInt().also { require(it in 0..LIMIT) { "too long" } }
            }
        }
    }

    private fun handle(message: Map<*, *>) {
        val params = message["params"] as? Map<*, *>
        when (message["method"]) {
            null -> (message["id"] as? Long)?.let { waiting[it]?.complete(message["result"]) }
            "textDocument/publishDiagnostics" -> {
                val uri = params?.get("uri") as? String ?: return
                val list = (params["diagnostics"] as? List<*>).orEmpty().filterIsInstance<Map<*, *>>().map {
                    Mark(span(it["range"]), (it["severity"] as? Number)?.toInt() ?: 2, it["code"] as? String ?: "", it["message"] as? String ?: "")
                }
                if (list.isEmpty()) marks.remove(uri) else marks[uri] = list
            }
            "window/showMessage" -> {
                val text = params?.get("message") as? String ?: return
                say((params["type"] as? Number)?.toInt() != 3, text)
                said.add(text)
            }
            // The change is made on a thread of the IDE's, which can take a
            // moment. Reading must go on meanwhile.
            "workspace/applyEdit" -> Thread({
                val edit = params?.get("edit")
                val made = runCatching { changing[addressOf(edit)]?.invoke(changes(edit)) }.getOrNull() == true
                send(mapOf("jsonrpc" to "2.0", "id" to message["id"], "result" to mapOf("applied" to made)))
            }, "claimtag change").apply { isDaemon = true }.start()
        }
    }

    companion object {
        private const val LIMIT = 64 shl 20 // bytes of one message
        private const val FIX_ALL = "source.fixAll.claimtag"

        private fun json(p: Place) = mapOf("line" to p.line, "character" to p.character)
        private fun json(s: Span) = mapOf("start" to json(s.start), "end" to json(s.end))
        private fun place(p: Any?): Place = (p as Map<*, *>).let { Place((it["line"] as Number).toInt(), (it["character"] as Number).toInt()) }
        internal fun span(r: Any?): Span = (r as Map<*, *>).let { Span(place(it["start"]), place(it["end"])) }

        // Every edit is one of a single text.
        private fun edited(edit: Any?) = ((edit as? Map<*, *>)?.get("documentChanges") as? List<*>)?.singleOrNull() as? Map<*, *>
        private fun addressOf(edit: Any?) = (edited(edit)?.get("textDocument") as? Map<*, *>)?.get("uri") as? String ?: ""
        private fun changes(edit: Any?): List<Change> =
            (edited(edit)?.get("edits") as? List<*>).orEmpty().filterIsInstance<Map<*, *>>().map { Change(span(it["range"]), it["newText"] as String) }
    }
}
