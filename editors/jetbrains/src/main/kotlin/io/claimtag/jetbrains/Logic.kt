package io.claimtag.jetbrains

// The parts of the plugin that do not need the IDE, so plain unit tests can
// check them. The IDE classes in the other files call these functions.

/** Where a secret stands in a text: character offsets from the start. */
data class Finding(val start: Int, val end: Int, val replacement: String)

object Logic {
    /** A claimtag mask: the prefix and 26 characters of base32. */
    val MASK = Regex("ctag_[a-z2-7]{26}")

    /**
     * Compares a text with its masked version, line by line, and returns
     * where they differ. A line with two secrets gives one finding that
     * covers both. Returns null when a secret spans lines: its place cannot
     * be worked out, so the caller reports the whole file.
     */
    fun findSecrets(original: String, masked: String): List<Finding>? {
        if (original == masked) return emptyList()
        val a = original.split('\n')
        val b = masked.split('\n')
        if (a.size != b.size) return null
        val out = ArrayList<Finding>()
        var lineStart = 0 // offset of the current line in the original text
        for (i in a.indices) {
            val x = a[i]
            val y = b[i]
            if (x != y) {
                // p: how many characters the two lines share at the start.
                var p = 0
                while (p < x.length && p < y.length && x[p] == y[p]) p++
                // s: how many they share at the end, without overlapping p.
                var s = 0
                while (s < x.length - p && s < y.length - p && x[x.length - 1 - s] == y[y.length - 1 - s]) s++
                out.add(Finding(lineStart + p, lineStart + x.length - s, y.substring(p, y.length - s)))
            }
            lineStart += x.length + 1 // + 1 for the line break
        }
        return out
    }

    /** The mask at an offset of a text, with the secret it stands for; null when there is none. */
    fun maskAt(text: String, offset: Int, secrets: List<Secret>): Pair<Secret, IntRange>? {
        // Only the line around the offset is searched.
        val lineStart = text.lastIndexOf('\n', (offset - 1).coerceAtLeast(0)).let { if (it < 0 || offset == 0) 0 else it + 1 }
        val lineEnd = text.indexOf('\n', offset).let { if (it < 0) text.length else it }
        if (lineStart > lineEnd) return null
        val line = text.substring(lineStart, lineEnd)
        val column = offset - lineStart
        for (m in MASK.findAll(line)) {
            if (column < m.range.first || column > m.range.last + 1) continue
            val secret = secrets.firstOrNull { it.mask == m.value } ?: return null
            return secret to (lineStart + m.range.first..lineStart + m.range.last)
        }
        // Same-shape masks have no prefix, so they are looked up one by one.
        for (secret in secrets) {
            val shape = secret.shapeMask ?: continue
            var at = line.indexOf(shape)
            while (at >= 0) {
                if (column >= at && column <= at + shape.length) return secret to (lineStart + at until lineStart + at + shape.length)
                at = line.indexOf(shape, at + 1)
            }
        }
        return null
    }

    /** The hover text, as HTML. Names and hosts come from the vault, so they are escaped. */
    fun hoverHtml(secret: Secret): String {
        val b = secret.binding
        val where = if (b == null) {
            "Not bound to an address yet: <code>claimtag bind</code> sets where the original may go."
        } else {
            "Bound to <code>${esc(b.scheme)}://${esc(b.host)}${esc(b.pathPrefix)}</code><br>" +
                "Methods: <code>${esc(b.methods.joinToString(", "))}</code> · header: <code>${esc(b.header)}</code> · alias: <code>${esc(b.alias)}</code><br>" +
                "The vault puts the original in only for a request to that address."
        }
        return "<b>claimtag mask</b> for <code>${esc(secret.name)}</code><br>" +
            "This is not the secret. It opens nothing by itself.<br><br>$where"
    }

    fun esc(s: String): String =
        s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;")

    /** The status bar text and its tooltip. */
    fun statusText(status: VaultStatus?): Pair<String, String> = when {
        status == null -> "claimtag: not running" to "The vault service (claimtagd) is not running. Open files are not checked."
        !status.initialized -> "claimtag: no vault" to "No vault yet. Run \"claimtag init\" in a terminal."
        status.locked -> "claimtag: locked" to "The vault is locked. Run \"claimtag unlock\" in a terminal. Open files are not checked."
        else -> "claimtag: ${status.secrets}" to "The vault is unlocked and holds ${status.secrets} secret(s). Open files are checked for them."
    }

    /** The names of the secrets that were found, each once. */
    fun names(hitIds: List<String>, secrets: List<Secret>): String =
        hitIds.distinct().map { id -> secrets.firstOrNull { it.id == id }?.name ?: "a secret" }.distinct().joinToString(", ")
}
