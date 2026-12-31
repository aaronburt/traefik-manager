package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

private class Matcher(val label: String, val hint: String, val keyed: Boolean = false, val list: Boolean = false)

private val MATCHERS = mapOf(
    "Method" to Matcher("Method", "GET, POST", list = true),
    "ClientIP" to Matcher("Visitor IP", "192.168.0.0/16, 10.0.0.5", list = true),
    "ALPN" to Matcher("Protocol (ALPN)", "h2, http/1.1", list = true),
    "Header" to Matcher("Header", "Value", keyed = true),
    "HeaderRegexp" to Matcher("Header, regex", "^v[0-9]+$", keyed = true),
    "Query" to Matcher("Query parameter", "Value", keyed = true),
    "QueryRegexp" to Matcher("Query parameter, regex", "^[0-9]+$", keyed = true),
    "PathPrefix" to Matcher("Path prefix", "/shop"),
    "Path" to Matcher("Path", "/shop"),
    "PathRegexp" to Matcher("Path, regex", "^/item/[0-9]+$"),
    "Host" to Matcher("Domain", "app.example.com"),
    "HostRegexp" to Matcher("Domain, regex", "^.+\\.example\\.com$"),
    "HostSNI" to Matcher("Domain", "db.example.com"),
    "HostSNIRegexp" to Matcher("Domain, regex", "^.+\\.example\\.com$"),
)

fun conditionsFor(proto: String): List<String> =
    if (proto == "tcp") listOf("ClientIP", "ALPN", "HostSNI", "HostSNIRegexp")
    else MATCHERS.keys.filter { it != "ALPN" && !it.startsWith("HostSNI") }

data class Condition(val type: String, val not: Boolean = false, val key: String = "", val value: String = "") {
    private val matcher get() = MATCHERS[type] ?: Matcher(type, "")
    val keyed: Boolean get() = matcher.keyed
    val label: String get() = matcher.label
    val hint: String get() = matcher.hint

    val values: List<String>
        get() = when {
            matcher.list -> value.split(',').map { it.trim() }.filter { it.isNotEmpty() }.map { if (type == "Method") it.uppercase() else it }
            value.isEmpty() -> emptyList()
            else -> listOf(value)
        }

    fun json(): JSONObject {
        val o = JSONObject().put("type", type).put("not", not).put("values", JSONArray(values))
        if (keyed) o.put("key", key.trim())
        return o
    }

    fun text(): String {
        val name = label.removeSuffix(", regex") + if (keyed) " $key" else ""
        val what = values.joinToString(" or ").ifEmpty { "empty" }
        if (type == "PathPrefix") return "Path ${if (not) "doesn't start" else "starts"} with $what"
        val verb = if (label.endsWith("regex")) (if (not) "doesn't match" else "matches") else (if (not) "is not" else "is")
        return "$name $verb $what"
    }
}

fun condition(o: JSONObject) = Condition(o.optString("type"), o.optBoolean("not"), o.optString("key"), o.optJSONArray("values")?.strings()?.joinToString(", ").orEmpty())

private fun call(name: String, vararg values: String) = "$name(${values.joinToString(", ") { "`$it`" }})"

private fun terms(a: Address, proto: String): List<String> {
    val out = mutableListOf<String>()
    val host = a.host.trim()
    if (proto == "tcp") {
        if (host != "*" || a.also.none { !it.not && it.type.startsWith("HostSNI") }) out += call("HostSNI", host)
    } else if (host != "*") {
        out += if (host.startsWith("*.")) call("HostRegexp", "^[^.]+" + host.drop(1).replace(".", "\\.") + "$") else call("Host", host)
    }
    val by = mapOf("prefix" to "PathPrefix", "exact" to "Path", "regex" to "PathRegexp")[a.match]
    if (proto != "tcp" && by != null) out += call(by, a.path.trim())
    for (c in a.also) {
        val each = if (c.keyed) listOf(call(c.type, c.key.trim(), *c.values.toTypedArray())) else c.values.map { call(c.type, it) }
        if (c.not) out += each.map { "!$it" }
        else if (each.isNotEmpty()) out += if (each.size > 1 && out.size + a.also.size > 1) "(${each.joinToString(" || ")})" else each.joinToString(" || ")
    }
    return out.ifEmpty { listOf(call("PathPrefix", "/")) }
}

fun ruleFor(addresses: List<Address>, proto: String): String {
    val used = addresses.filter { it.host.isNotBlank() }.map { terms(it, proto) }
    return used.joinToString(" || ") { if (used.size > 1 && it.size > 1) "(${it.joinToString(" && ")})" else it.joinToString(" && ") }
}

@Composable
fun ConditionFields(proto: String, also: List<Condition>, onChange: (List<Condition>) -> Unit) {
    also.forEachIndexed { i, c ->
        fun set(next: Condition) = onChange(also.toMutableList().also { it[i] = next })
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Choice("Condition ${i + 1}", conditionsFor(proto).map { it to Condition(it).label }, c.type) { set(Condition(it, c.not)) }
            val regex = c.label.endsWith("regex")
            Check(if (regex) "Doesn't match" else "Is not", c.not) { set(c.copy(not = it)) }
            if (c.keyed) Field("Name", c.key, { set(c.copy(key = it)) }, mono = true, hint = if (c.type.startsWith("Header")) "X-Name" else "name")
            Field("Value", c.value, { set(c.copy(value = it)) }, mono = true, hint = c.hint)
            TextButton({ onChange(also.filterIndexed { j, _ -> j != i }) }) { Text("Remove this condition") }
        }
    }
    TextButton({ onChange(also + Condition(conditionsFor(proto).first())) }) { Text("Add a condition") }
}
