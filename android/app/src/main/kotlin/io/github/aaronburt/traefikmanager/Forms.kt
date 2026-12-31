package io.github.aaronburt.traefikmanager

import org.json.JSONArray
import org.json.JSONObject

data class Setting(val key: String, val label: String, val kind: String)

data class Type(val name: String, val label: String, val settings: List<Setting>)

val TYPES = listOf(
    Type("headers", "Response headers", listOf(Setting("stsSeconds", "Tell browsers to use HTTPS for (seconds)", "num"), Setting("frameDeny", "Block the site from being shown in a frame", "bool"), Setting("contentTypeNosniff", "Stop browsers guessing file types", "bool"))),
    Type("compress", "Compression", emptyList()),
    Type("rateLimit", "Rate limit", listOf(Setting("average", "Requests allowed per second, for each visitor", "num"), Setting("burst", "Extra requests allowed in a burst", "num"))),
    Type("stripPrefix", "Remove path prefix", listOf(Setting("prefixes", "Prefixes to remove, one on each line", "list"))),
    Type("ipAllowList", "Allowed IP addresses", listOf(Setting("sourceRange", "Addresses or CIDR ranges, one on each line", "list"))),
    Type("redirectScheme", "Redirect to HTTPS", listOf(Setting("permanent", "Tell browsers to remember the redirect", "bool"))),
    Type("errors", "Error page", listOf(Setting("status", "Status codes, such as 404, 500-599", "codes"))),
    Type("basicAuth", "Password prompt", listOf(Setting("users", "Users, one on each line as name:password", "list"), Setting("removeHeader", "Hide the password from the service", "bool"))),
)

val STRATEGIES = listOf("wrr" to "Taking turns", "p2c" to "Picking the less busy of two servers", "hrw" to "Keeping each visitor on one server", "leasttime" to "Picking the fastest server")

fun lines(text: String): List<String> = text.split('\n').map { it.trim() }.filter { it.isNotEmpty() }

private fun JSONObject.without(keys: List<String>): JSONObject = copy().also { o -> keys.forEach { o.removeIgnoringCase(it) } }

private fun extraOf(o: JSONObject, keys: List<String>): String = yaml(o.without(keys)).trimEnd()

fun pageOf(c: JSONObject): String =
    Regex("^/error-pages/([A-Za-z0-9][\\w.-]*)/\\{status\\}$").find(c.getIgnoringCase("query")?.toString().orEmpty())?.groupValues?.get(1).orEmpty()

private fun codes(text: String): List<String> = text.split(',', ' ', '\n').filter { it.isNotEmpty() }

fun typeOf(definition: JSONObject): Type? {
    val key = definition.keys().asSequence().toList().singleOrNull() ?: return null
    val type = TYPES.firstOrNull { it.name.equals(key, ignoreCase = true) } ?: return null
    if (type.name == "errors" && pageOf(definition.optJSONObject(key) ?: JSONObject()).isEmpty()) return null
    return type
}

fun label(item: Item): String = typeOf(item.definition)?.label ?: if (item.definition.length() > 0) "Written in code" else "Empty"

data class ServiceForm(
    val name: String,
    val proto: String,
    val isNew: Boolean,
    val servers: List<String> = listOf(""),
    val check: String = "",
    val strategy: String = "wrr",
    val sticky: Boolean = false,
    val extra: String = "",
    val yaml: String? = null,
    private val rest: List<JSONObject> = emptyList(),
    private val checkRest: JSONObject = JSONObject(),
    private val strategySet: Boolean = false,
    private val stickyWas: Any? = null,
) {
    private val urlKey get() = if (proto == "http") "url" else "address"

    fun problem(): String {
        if (yaml != null) return if (yaml.isBlank()) "Enter the settings." else ""
        val good = Regex(if (proto == "http") "^(https?|h2c)://[^\\s/]+.*" else "^\\S+:\\d+$")
        servers.forEach { if (!good.matches(it.trim())) return if (proto == "http") "Enter full addresses, such as http://10.0.0.5:8080." else "Enter a host and port, such as 10.0.0.5:5432." }
        if (check.isNotBlank() && !check.trim().startsWith("/")) return "Start the health check path with a slash."
        return ""
    }

    fun body(): JSONObject {
        if (yaml != null) return JSONObject().put("yaml", yaml)
        val lb = JSONObject()
        lb.put("servers", JSONArray(servers.mapIndexed { i, s -> (rest.getOrNull(i)?.copy() ?: JSONObject()).put(urlKey, s.trim()) }))
        if (proto == "http") {
            if (strategy != "wrr" || strategySet) lb.put("strategy", strategy)
            if (check.isNotBlank()) lb.put("healthCheck", checkRest.copy().put("path", check.trim()))
            if (sticky) lb.put("sticky", stickyWas ?: JSONObject().put("cookie", JSONObject()))
        }
        return JSONObject().put("definition", JSONObject().put("loadBalancer", lb)).put("extra", extra)
    }

    companion object {
        fun of(item: Item): ServiceForm {
            val d = item.definition
            val lb = d.getIgnoringCase("loadBalancer") as? JSONObject
            if (lb == null || d.length() > 1) return ServiceForm(item.name, item.proto, false, yaml = yaml(d).trimEnd())
            val key = if (item.proto == "http") "url" else "address"
            val list = (lb.getIgnoringCase("servers") as? JSONArray)?.objects().orEmpty()
            val hc = lb.getIgnoringCase("healthCheck") as? JSONObject ?: JSONObject()
            val strategy = lb.getIgnoringCase("strategy")?.toString().orEmpty()
            val keys = if (item.proto == "http") listOf("servers", "strategy", "healthCheck", "sticky") else listOf("servers")
            return ServiceForm(
                item.name, item.proto, false,
                list.map { it.getIgnoringCase(key)?.toString().orEmpty() }.ifEmpty { listOf("") },
                hc.getIgnoringCase("path")?.toString().orEmpty(), strategy.ifEmpty { "wrr" }, lb.getIgnoringCase("sticky") != null,
                extraOf(lb, keys), null, list.map { it.without(listOf(key)) }, hc.without(listOf("path")), strategy.isNotEmpty(), lb.getIgnoringCase("sticky"),
            )
        }
    }
}

data class MiddlewareForm(
    val name: String,
    val proto: String,
    val isNew: Boolean,
    val type: String = "headers",
    val values: Map<String, String> = emptyMap(),
    val extra: String = "",
    val yaml: String = "",
    private val scheme: String = "https",
    val html: String? = null,
    val kept: String? = null,
    val page: String = "",
    val service: String = "",
    val query: String = "",
) {
    val typed: Type? get() = if (proto == "http") TYPES.firstOrNull { it.name == type } else null

    fun problem(): String {
        val t = typed ?: return if (yaml.isBlank()) "Enter the settings." else ""
        if (t.name == "errors" && html?.isBlank() == true) return "Write the page."
        t.settings.forEach { s ->
            val y = values[s.key].orEmpty().trim()
            val l = lines(y)
            when {
                s.kind == "num" && y.isNotEmpty() && !y.all { it.isDigit() } -> return "${s.label}: enter a whole number."
                s.kind == "codes" && (y.isEmpty() || codes(y).any { !Regex("^[1-5]\\d\\d(-[1-5]\\d\\d)?$").matches(it) }) -> return "Enter codes or ranges, such as 404, 500-599."
                s.kind == "list" && y.isEmpty() || s.key == "average" && y.isEmpty() -> return "${s.label}: fill this in."
                s.key == "sourceRange" && l.any { !Regex("^[0-9a-fA-F.:]+(/\\d+)?$").matches(it) } -> return "Use IP addresses or ranges, such as 10.0.0.0/8."
                s.key == "prefixes" && l.any { !it.startsWith("/") } -> return "Start each prefix with a slash."
                s.key == "users" && l.any { !Regex("^[^:]+:.+").matches(it) } -> return "Write each user as name:password."
            }
        }
        return ""
    }

    fun definition(): JSONObject {
        val t = typed!!
        val v = JSONObject()
        if (t.name == "redirectScheme") v.put("scheme", scheme)
        t.settings.forEach { s ->
            val y = values[s.key].orEmpty().trim()
            when (s.kind) {
                "list" -> if (lines(y).isNotEmpty()) v.put(s.key, JSONArray(lines(y)))
                "codes" -> if (codes(y).isNotEmpty()) v.put(s.key, JSONArray(codes(y)))
                "num" -> if (y.isNotEmpty()) v.put(s.key, y.toLongOrNull() ?: y)
                else -> if (y == "true") v.put(s.key, true)
            }
        }
        if (t.name == "errors") {
            if (service.isNotEmpty()) v.put("service", service)
            if (query.isNotEmpty()) v.put("query", query)
        }
        return JSONObject().put(t.name, v)
    }

    fun body(): JSONObject =
        if (typed == null) JSONObject().put("yaml", yaml)
        else JSONObject().put("definition", definition()).put("extra", extra)

    fun code(): String {
        val t = typed!!
        val v = definition().getJSONObject(t.name)
        val inner = (if (v.length() > 0) yaml(v) else "") + if (extra.isNotBlank()) extra.trimEnd() + "\n" else ""
        return if (inner.isEmpty()) "${t.name}: {}" else "${t.name}:\n${indent(inner, "  ")}".trimEnd()
    }

    companion object {
        fun of(item: Item): MiddlewareForm {
            val d = item.definition
            val t = if (item.proto == "http") typeOf(d) else null
            if (t == null) return MiddlewareForm(item.name, item.proto, false, "yaml", yaml = yaml(d).trimEnd())
            val c = d.getIgnoringCase(t.name) as? JSONObject ?: JSONObject()
            val values = t.settings.associate { s ->
                val x = c.getIgnoringCase(s.key)
                s.key to when (s.kind) {
                    "bool" -> (x?.toString()?.lowercase() == "true").toString()
                    "list" -> if (x is JSONArray) x.strings().joinToString("\n") else x?.toString().orEmpty()
                    "codes" -> if (x is JSONArray) x.strings().joinToString() else x?.toString().orEmpty()
                    else -> x?.toString().orEmpty()
                }
            }
            return MiddlewareForm(
                item.name, item.proto, false, t.name, values,
                extraOf(c, t.settings.map { it.key } + when (t.name) { "redirectScheme" -> listOf("scheme"); "errors" -> listOf("service", "query"); else -> emptyList() }),
                scheme = c.getIgnoringCase("scheme")?.toString() ?: "https",
                page = if (t.name == "errors") pageOf(c) else "",
                service = if (t.name == "errors") c.getIgnoringCase("service")?.toString().orEmpty() else "",
                query = if (t.name == "errors") c.getIgnoringCase("query")?.toString().orEmpty() else "",
            )
        }
    }
}

data class TlsForm(val name: String, val isNew: Boolean, val unset: Boolean = false, val min: String = "VersionTLS12", val sni: Boolean = false, val extra: String = "") {
    fun body(): JSONObject {
        val d = JSONObject().put("minVersion", min)
        if (sni) d.put("sniStrict", true)
        return JSONObject().put("definition", d).put("extra", extra)
    }

    companion object {
        fun of(item: Item) = TlsForm(
            item.name, false,
            min = item.definition.getIgnoringCase("minVersion")?.toString() ?: "VersionTLS12",
            sni = item.definition.getIgnoringCase("sniStrict")?.toString()?.lowercase() == "true",
            extra = extraOf(item.definition, listOf("minVersion", "sniStrict")),
        )
    }
}

fun tlsName(v: String) = when (v) {
    "VersionTLS10" -> "TLS 1.0"
    "VersionTLS11" -> "TLS 1.1"
    "VersionTLS13" -> "TLS 1.3"
    else -> "TLS 1.2"
}
