package io.claimtag.jetbrains

// A small JSON reader, enough for the vault's answers.
//
// Why not a library: the plugin depends on the platform module only, and a
// reader this small is easier to check than a dependency. It reads objects
// into Map, arrays into List, and strings, numbers, true, false and null.
// It only reads what the local vault service sent.
object Json {
    fun parse(text: String): Any? {
        val reader = Reader(text)
        val value = reader.value()
        reader.skipSpace()
        require(reader.at == text.length) { "text after the JSON value" }
        return value
    }

    private class Reader(val s: String) {
        var at = 0

        fun skipSpace() {
            while (at < s.length && s[at].isWhitespace()) at++
        }

        fun value(): Any? {
            skipSpace()
            require(at < s.length) { "unexpected end" }
            return when (val c = s[at]) {
                '{' -> obj()
                '[' -> arr()
                '"' -> str()
                't' -> word("true", true)
                'f' -> word("false", false)
                'n' -> word("null", null)
                else -> if (c == '-' || c.isDigit()) num() else throw IllegalArgumentException("unexpected character")
            }
        }

        private fun word(w: String, v: Any?): Any? {
            require(s.startsWith(w, at)) { "unexpected word" }
            at += w.length
            return v
        }

        private fun num(): Number {
            val start = at
            while (at < s.length && (s[at].isDigit() || s[at] in "+-.eE")) at++
            val t = s.substring(start, at)
            return t.toLongOrNull() ?: t.toDouble()
        }

        private fun str(): String {
            at++ // the opening quote
            val out = StringBuilder()
            while (true) {
                require(at < s.length) { "string without an end" }
                when (val c = s[at++]) {
                    '"' -> return out.toString()
                    '\\' -> {
                        require(at < s.length) { "string without an end" }
                        when (val e = s[at++]) {
                            'n' -> out.append('\n'); 't' -> out.append('\t'); 'r' -> out.append('\r')
                            'b' -> out.append('\b'); 'f' -> out.append('\u000C')
                            'u' -> {
                                require(at + 4 <= s.length) { "short escape" }
                                out.append(s.substring(at, at + 4).toInt(16).toChar()); at += 4
                            }
                            else -> out.append(e) // \" \\ \/
                        }
                    }
                    else -> out.append(c)
                }
            }
        }

        private fun arr(): List<Any?> {
            at++
            val out = ArrayList<Any?>()
            skipSpace()
            if (at < s.length && s[at] == ']') { at++; return out }
            while (true) {
                out.add(value())
                skipSpace()
                require(at < s.length) { "array without an end" }
                when (s[at++]) { ',' -> {}; ']' -> return out; else -> throw IllegalArgumentException("bad array") }
            }
        }

        private fun obj(): Map<String, Any?> {
            at++
            val out = LinkedHashMap<String, Any?>()
            skipSpace()
            if (at < s.length && s[at] == '}') { at++; return out }
            while (true) {
                skipSpace()
                require(at < s.length && s[at] == '"') { "object key expected" }
                val key = str()
                skipSpace()
                require(at < s.length && s[at++] == ':') { "colon expected" }
                out[key] = value()
                skipSpace()
                require(at < s.length) { "object without an end" }
                when (s[at++]) { ',' -> {}; '}' -> return out; else -> throw IllegalArgumentException("bad object") }
            }
        }
    }
}
