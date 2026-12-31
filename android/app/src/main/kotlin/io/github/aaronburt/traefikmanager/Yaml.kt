package io.github.aaronburt.traefikmanager

import org.json.JSONArray
import org.json.JSONObject

private val PLAIN = Regex("^[A-Za-z_/][\\w./-]*$")
private val WORDS = Regex("^(true|false|null|yes|no|on|off|y|n)$", RegexOption.IGNORE_CASE)

private fun scalar(v: Any?): String = when {
    v == null || v == JSONObject.NULL -> "null"
    v is String -> if (PLAIN.matches(v) && !WORDS.matches(v)) v else JSONObject.quote(v).replace("\\/", "/")
    else -> v.toString()
}

private fun empty(v: Any?) = v is JSONObject && v.length() == 0 || v is JSONArray && v.length() == 0

fun yaml(v: Any?, pad: String = ""): String = when (v) {
    is JSONArray -> (0 until v.length()).joinToString("") { i ->
        val x = v.get(i)
        when {
            x !is JSONObject && x !is JSONArray -> "$pad- ${scalar(x)}\n"
            empty(x) -> "$pad- ${if (x is JSONArray) "[]" else "{}"}\n"
            else -> "$pad- " + yaml(x, "$pad  ").substring(pad.length + 2)
        }
    }
    is JSONObject -> v.keys().asSequence().joinToString("") { k ->
        val x = v.get(k)
        val key = pad + scalar(k) + ":"
        when {
            x !is JSONObject && x !is JSONArray -> "$key ${scalar(x)}\n"
            empty(x) -> "$key ${if (x is JSONArray) "[]" else "{}"}\n"
            else -> "$key\n${yaml(x, "$pad  ")}"
        }
    }
    else -> ""
}

fun indent(text: String, pad: String): String = text.trimEnd().split('\n').joinToString("\n") { if (it.isEmpty()) it else pad + it } + "\n"
