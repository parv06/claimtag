package io.claimtag.jetbrains

import java.net.StandardProtocolFamily
import java.net.UnixDomainSocketAddress
import java.nio.ByteBuffer
import java.nio.channels.SocketChannel
import java.nio.file.Path
import java.util.Base64

// VaultClient talks to the local vault service (claimtagd).
//
// How the conversation works: the client opens the service's Unix socket,
// sends one request and reads one answer. A message is a 4-byte length
// (most significant byte first) followed by one JSON object.
//
// The plugin only ever sends three requests: "status", "list" and
// "mask-text". It never sends "reveal", so it never receives a secret.

/** A secret as the vault lists it: its name and masks, never its value. */
data class Secret(
    val id: String,
    val name: String,
    val mask: String,
    val shapeMask: String?, // a mask that looks like the original key; null when there is none
    val binding: Binding?,  // where the vault may send the original; null when not set
)

/** The one address a secret may be sent to. */
data class Binding(
    val alias: String,
    val scheme: String,
    val host: String,
    val methods: List<String>,
    val pathPrefix: String,
    val header: String,
)

/** What the service says about itself. */
data class VaultStatus(val initialized: Boolean, val locked: Boolean, val secrets: Int)

/** The answer to "mask-text": the text with masks in place, and the ids of the secrets found. */
data class Masked(val text: String, val hitIds: List<String>)

class VaultClient(private val socket: Path = defaultSocket(System.getenv())) {

    /** Returns null when the service is not running. */
    fun status(): VaultStatus? {
        val answer = call("""{"op":"status",${claimed("status")}}""") ?: return null
        val status = answer["status"] as? Map<*, *> ?: return null
        return VaultStatus(
            initialized = status["initialized"] == true,
            locked = status["locked"] == true,
            secrets = (status["secrets"] as? Number)?.toInt() ?: 0,
        )
    }

    /** Returns names, masks and bindings, or null when the vault is locked or not running. */
    fun list(): List<Secret>? {
        val answer = call("""{"op":"list",${claimed("hover")}}""") ?: return null
        if (answer["ok"] != true) return null
        val secrets = answer["secrets"] as? List<*> ?: return emptyList()
        return secrets.filterIsInstance<Map<*, *>>().map { s ->
            val b = s["binding"] as? Map<*, *>
            Secret(
                id = s["id"] as? String ?: "",
                name = s["name"] as? String ?: "",
                mask = s["mask"] as? String ?: "",
                shapeMask = s["shape_mask"] as? String,
                binding = b?.let {
                    Binding(
                        alias = it["alias"] as? String ?: "",
                        scheme = it["scheme"] as? String ?: "",
                        host = it["host"] as? String ?: "",
                        methods = (it["methods"] as? List<*>)?.filterIsInstance<String>() ?: emptyList(),
                        pathPrefix = it["path_prefix"] as? String ?: "",
                        header = it["header"] as? String ?: "",
                    )
                },
            )
        }
    }

    /** Returns the text with every known secret replaced, or null when the vault is locked or not running. */
    fun maskText(text: String): Masked? {
        // The service takes and returns text as base64, so any bytes survive the JSON.
        val encoded = Base64.getEncoder().encodeToString(text.toByteArray(Charsets.UTF_8))
        val answer = call("""{"op":"mask-text","text":"$encoded",${claimed("check open file")}}""") ?: return null
        if (answer["ok"] != true) return null
        val masked = String(Base64.getDecoder().decode(answer["text"] as? String ?: ""), Charsets.UTF_8)
        val hits = (answer["hits"] as? List<*>)?.filterIsInstance<Map<*, *>>()?.mapNotNull { it["id"] as? String }
        return Masked(masked, hits ?: emptyList())
    }

    // "claimed" tells the service who says it is asking. The service writes it
    // to its log as a claim; what it trusts is the caller the kernel reports.
    private fun claimed(event: String) = """"claimed":{"agent":"jetbrains","event":"$event"}"""

    private fun call(request: String): Map<String, Any?>? {
        return try {
            SocketChannel.open(StandardProtocolFamily.UNIX).use { channel ->
                channel.connect(UnixDomainSocketAddress.of(socket))
                val body = request.toByteArray(Charsets.UTF_8)
                val out = ByteBuffer.allocate(4 + body.size).putInt(body.size).put(body).flip()
                while (out.hasRemaining()) channel.write(out)

                val head = ByteBuffer.allocate(4)
                if (!readFully(channel, head)) return null
                val length = head.flip().getInt()
                if (length < 0 || length > MAX_MESSAGE) return null
                val answer = ByteBuffer.allocate(length)
                if (!readFully(channel, answer)) return null
                // The reader only ever makes maps with text keys, so this cast is safe.
                @Suppress("UNCHECKED_CAST")
                (Json.parse(String(answer.array(), Charsets.UTF_8)) as? Map<String, Any?>)
            }
        } catch (e: Exception) {
            null // not running, or the answer was not what we expect: treat both as "no vault"
        }
    }

    private fun readFully(channel: SocketChannel, buffer: ByteBuffer): Boolean {
        while (buffer.hasRemaining()) {
            if (channel.read(buffer) < 0) return false
        }
        return true
    }

    companion object {
        private const val MAX_MESSAGE = 16 shl 20 // 16 MiB, the service's own limit

        /** Where the packaged service listens. */
        private val SYSTEM_SOCKET: Path = Path.of("/run/claimtag/claimtagd.sock")

        /**
         * The socket's place, by the same rules the Go programs use.
         * Linux: the user's own service if it is there, otherwise the
         * packaged service. macOS: ~/Library/Application Support/claimtag.
         * Windows: %LOCALAPPDATA%\claimtag. The packaged service's fixed
         * path is tried on Linux only.
         * "exists" is a parameter so that a test can stand in for the disk.
         */
        fun defaultSocket(
            env: Map<String, String>,
            osName: String = System.getProperty("os.name") ?: "",
            home: String = System.getProperty("user.home") ?: "",
            exists: (Path) -> Boolean = { java.nio.file.Files.exists(it) },
        ): Path {
            env["CLAIMTAG_HOME"]?.takeIf { it.isNotEmpty() }?.let { return Path.of(it, "claimtagd.sock") }
            val os = osName.lowercase()
            if (os.contains("mac") || os.contains("darwin")) {
                return Path.of(home, "Library", "Application Support", "claimtag", "claimtagd.sock")
            }
            if (os.contains("win")) {
                val local = env["LOCALAPPDATA"]?.takeIf { it.isNotEmpty() } ?: Path.of(home, "AppData", "Local").toString()
                return Path.of(local, "claimtag", "claimtagd.sock")
            }
            val runtime = env["XDG_RUNTIME_DIR"]?.takeIf { it.isNotEmpty() }
                ?: "/run/user/${uid()}"
            val own = Path.of(runtime, "claimtag", "claimtagd.sock")
            return if (!exists(own) && exists(SYSTEM_SOCKET)) SYSTEM_SOCKET else own
        }

        private fun uid(): String = try {
            java.nio.file.Files.getAttribute(Path.of("/proc/self"), "unix:uid").toString()
        } catch (e: Exception) {
            "0"
        }
    }
}
