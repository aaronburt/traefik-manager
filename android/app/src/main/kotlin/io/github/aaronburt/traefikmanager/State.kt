package io.github.aaronburt.traefikmanager

import org.json.JSONArray
import org.json.JSONObject

fun JSONArray.objects(): List<JSONObject> = (0 until length()).mapNotNull { optJSONObject(it) }
fun JSONArray.strings(): List<String> = (0 until length()).map { get(it).toString() }
fun JSONArray.ints(): List<Int> = (0 until length()).map { optInt(it) }

fun JSONObject.copy(): JSONObject = JSONObject(toString())

fun JSONObject.getIgnoringCase(key: String): Any? =
    opt(key) ?: keys().asSequence().firstOrNull { it.equals(key, ignoreCase = true) }?.let { opt(it) }

fun JSONObject.removeIgnoringCase(key: String) {
    keys().asSequence().filter { it.equals(key, ignoreCase = true) }.toList().forEach { remove(it) }
}

fun merge(state: JSONObject, patch: JSONObject): JSONObject {
    val out = JSONObject()
    state.keys().forEach { out.put(it, state.get(it)) }
    patch.optJSONObject("set")?.let { set -> set.keys().forEach { out.put(it, set.get(it)) } }
    val items = patch.optJSONObject("items") ?: return out
    for (part in items.keys()) {
        val kinds = items.getJSONObject(part)
        val before = out.getJSONObject(part)
        val after = JSONObject()
        before.keys().forEach { after.put(it, before.get(it)) }
        for (kind in kinds.keys()) {
            val change = kinds.getJSONObject(kind)
            val all = change.optJSONArray("all")
            if (all != null) {
                after.put(kind, all)
                continue
            }
            val list = LinkedHashMap<String, JSONObject>()
            after.optJSONArray(kind)?.objects()?.forEach { list[it.getString("name")] = it }
            change.optJSONArray("remove")?.strings()?.forEach { list.remove(it) }
            change.optJSONArray("set")?.objects()?.forEach { list[it.getString("name")] = it }
            after.put(kind, JSONArray(list.values.sortedBy { it.getString("name") }))
        }
        out.put(part, after)
    }
    return out
}

val PERIODS = listOf("1h", "24h", "72h", "7d", "30d")
val PROTOS = listOf("http", "tcp", "udp")

data class Item(val json: JSONObject) {
    val kind: String get() = json.getString("kind")
    val proto: String get() = kind.substringBefore('/')
    val name: String get() = json.getString("name")
    val level: String get() = json.optJSONObject("status")?.optString("level").orEmpty()
    val statusText: String get() = json.optJSONObject("status")?.optString("text").orEmpty()
    val details: List<String> get() = json.optJSONObject("status")?.optJSONArray("details")?.strings().orEmpty()
    val definition: JSONObject get() = json.optJSONObject("definition") ?: JSONObject()
    val yaml: String get() = json.optString("yaml")
    val readOnly: String get() = json.optString("readOnly")
    val change: String get() = json.optString("change")
    val addresses: List<Address> get() = (json.optJSONArray("addresses") ?: json.optJSONArray("matches"))?.objects()?.map(::address).orEmpty()
    val breaks: List<Pair<String, String>> get() = json.optJSONArray("breaks")?.objects()?.map { it.optString("policy") to it.optString("message") }.orEmpty()
    val service: String get() = bare(definition.getIgnoringCase("service")?.toString().orEmpty())
    val middlewares: List<String> get() = (definition.getIgnoringCase("middlewares") as? JSONArray)?.strings()?.map(::bare).orEmpty()
    val entryPoints: List<String> get() = (definition.getIgnoringCase("entryPoints") as? JSONArray)?.strings().orEmpty()
    val serverStatus: Map<String, String>
        get() = json.optJSONObject("serverStatus")?.let { o -> o.keys().asSequence().associateWith { o.getString(it) } }.orEmpty()

    val servers: List<String>
        get() {
            val lb = definition.getIgnoringCase("loadBalancer") as? JSONObject ?: return emptyList()
            val list = lb.getIgnoringCase("servers") as? JSONArray ?: return emptyList()
            return list.objects().map { (it.getIgnoringCase("url") ?: it.getIgnoringCase("address") ?: "").toString() }
        }

    val shown: String
        get() {
            val first = addresses.firstOrNull()
            if (first != null) return first.shown(proto) + if (addresses.size > 1) " and ${addresses.size - 1} more" else ""
            return definition.getIgnoringCase("rule")?.toString() ?: if (proto == "udp") "All UDP traffic" else ""
        }
}

data class Address(val host: String, val match: String = "all", val path: String = "", val also: List<Condition> = emptyList()) {
    fun shown(proto: String): String {
        val at = if (proto == "tcp" || match == "all" || match.isEmpty()) "" else path + when (match) {
            "prefix" -> "*"
            "regex" -> " (regex)"
            else -> ""
        }
        val more = also.map { it.text() }
        val main = if (host != "*" || proto == "tcp") host + at else if (at.isNotEmpty()) "Any domain, $at" else if (more.isEmpty()) "Any domain" else ""
        return (listOf(main) + more).filter { it.isNotEmpty() }.joinToString(", ")
    }

    fun json(): JSONObject {
        val o = JSONObject().put("host", host).put("match", match).put("path", path)
        if (also.isNotEmpty()) o.put("also", JSONArray(also.map { it.json() }))
        return o
    }
}

fun address(o: JSONObject) = Address(
    o.optString("host"), o.optString("match", "all").ifEmpty { "all" }, o.optString("path"),
    o.optJSONArray("also")?.objects()?.map(::condition).orEmpty(),
)

fun bare(name: String) = name.removeSuffix("@file")

class Panel(val json: JSONObject) {
    private val me = json.optJSONObject("me")
    val name: String = me?.optString("name").orEmpty()
    val isAdmin: Boolean = me?.optString("role") == "admin"

    fun items(what: String, set: String = "draft"): List<Item> = PROTOS.flatMap { p ->
        json.optJSONObject(set)?.optJSONArray("$p/$what")?.objects()?.map(::Item).orEmpty()
    }

    fun find(what: String, proto: String, name: String): Item? =
        json.optJSONObject("draft")?.optJSONArray("$proto/$what")?.objects()?.map(::Item)?.firstOrNull { it.name == bare(name) }

    val routes: List<Item> get() = items("routers").sortedBy { rank(it.level) }
    val liveRoutes: List<Item> get() = items("routers", "live")
    val attention: List<Item> get() = liveRoutes.filter { it.level == "bad" || it.level == "warn" }.sortedBy { rank(it.level) }
    val policiesOn: Boolean get() = json.optJSONObject("policies")?.optBoolean("on") == true
    val policies: List<PolicyForm> get() = json.optJSONObject("policies")?.optJSONArray("rules")?.objects()?.map(PolicyForm::of).orEmpty()
    val changes: List<JSONObject> get() = json.optJSONArray("changes")?.objects().orEmpty()
    val notifications: List<JSONObject> get() = json.optJSONArray("notifications")?.objects().orEmpty()
    val lastApplied: JSONObject? get() = json.optJSONObject("lastApplied")
    val resolvers: List<String>
        get() = json.optJSONObject("overview")?.optJSONArray("resolvers")?.objects()?.map { it.getString("name") }.orEmpty()
    val entryPoints: List<String>
        get() = json.optJSONObject("overview")?.optJSONArray("entryPoints")?.objects()?.map { it.getString("name") }.orEmpty()
    val ports: List<JSONObject>
        get() = json.optJSONObject("overview")?.optJSONArray("entryPoints")?.objects().orEmpty()

    fun portsFor(proto: String): List<JSONObject> =
        ports.filter { (it.optString("protocol") == "udp") == (proto == "udp") && it.optString("name") != "traefik" }

    fun newRoute(): RouteForm {
        val all = portsFor("http")
        val port = all.firstOrNull { it.optInt("port") == 443 } ?: all.firstOrNull { it.optBoolean("tls") }
            ?: all.firstOrNull { it.optString("redirectsTo").isEmpty() } ?: all.firstOrNull()
        val found = json.optJSONObject("overview")?.optJSONArray("resolvers")?.objects().orEmpty()
        val resolver = found.firstOrNull { it.optString("challenge") == "dns" } ?: found.firstOrNull()
        val https = when {
            port?.optBoolean("tls") == true -> "off"
            resolver != null -> "r:" + resolver.getString("name")
            port?.optInt("port") == 443 -> "file"
            else -> "off"
        }
        return RouteForm.new().copy(https = https, ports = listOfNotNull(port?.getString("name")))
    }

    private val counts = json.optJSONObject("counts")
    val counting: Boolean get() = counts?.optString("state") == "on"

    fun hits(route: Item, period: Int): Int? {
        if (!counting || route.proto != "http" || route.change == "added") return null
        return counts?.optJSONObject("routes")?.optJSONArray(route.name)?.optInt(period) ?: 0
    }

    fun series(period: Int): List<Int> = counts?.optJSONArray("series")?.optJSONArray(period)?.ints().orEmpty()
    fun errorShare(period: Int): Double = counts?.optJSONArray("errors")?.optDouble(period, 0.0) ?: 0.0
    fun millis(period: Int): Int = counts?.optJSONArray("ms")?.optInt(period, -1) ?: -1

    fun busiest(period: Int, limit: Int = 8): List<Pair<Item, Int>> =
        liveRoutes.mapNotNull { r -> hits(r, period)?.let { r to it } }.filter { it.second > 0 }.sortedByDescending { it.second }.take(limit)
}

fun rank(level: String) = when (level) {
    "bad" -> 0
    "warn" -> 1
    "wait" -> 2
    else -> 3
}

fun short(n: Int): String = when {
    n >= 1_000_000 -> String.format(java.util.Locale.US, "%.1fM", n / 1e6)
    n >= 10_000 -> "${Math.round(n / 1000.0)}k"
    else -> String.format(java.util.Locale.US, "%,d", n)
}

fun share(x: Double): String = when {
    x <= 0 -> "0%"
    x < 0.001 -> "<0.1%"
    else -> String.format(java.util.Locale.US, "%.1f%%", x * 100)
}

data class RouteForm(
    val name: String,
    val proto: String,
    val isNew: Boolean,
    val addresses: List<Address>,
    val rule: String?,
    val service: String,
    val middlewares: List<String>,
    val https: String,
    private val original: JSONObject,
    val ports: List<String> = emptyList(),
    val options: String = "default",
    val priority: String = "",
    val extra: String = "",
) {
    fun body(): JSONObject {
        val d = original.copy()
        val written = (original.getIgnoringCase("middlewares") as? JSONArray)?.strings().orEmpty() +
            listOfNotNull(original.getIgnoringCase("service")?.toString())
        val rules = (original.getIgnoringCase("tls") as? JSONObject)?.getIgnoringCase("options")?.toString()
        fun asWritten(n: String) = written.firstOrNull { bare(it) == n } ?: n
        listOf("rule", "service", "middlewares", "entryPoints", "priority").forEach { d.removeIgnoringCase(it) }
        if (ports.isNotEmpty()) d.put("entryPoints", JSONArray(ports))
        priority.trim().toLongOrNull()?.let { d.put("priority", it) }
        if (service.isNotEmpty()) d.put("service", asWritten(service))
        if (middlewares.isNotEmpty()) d.put("middlewares", JSONArray(middlewares.map(::asWritten)))
        if (proto != "udp") {
            val tls = (d.getIgnoringCase("tls") as? JSONObject) ?: JSONObject()
            d.removeIgnoringCase("tls")
            if (https != "off") {
                tls.removeIgnoringCase("certResolver")
                if (https.startsWith("r:")) tls.put("certResolver", https.removePrefix("r:"))
                tls.removeIgnoringCase("options")
                if (options != "default") tls.put("options", rules?.takeIf { bare(it) == options } ?: options)
                d.put("tls", tls)
            }
        }
        val body = JSONObject().put("definition", d)
        if (extra.isNotBlank()) body.put("extra", extra)
        if (proto != "udp") {
            if (rule != null) d.put("rule", rule)
            else body.put("addresses", JSONArray(addresses.map { it.copy(host = it.host.trim(), path = it.path.trim()).json() }))
        }
        return body
    }

    companion object {
        fun new() = RouteForm("", "http", true, listOf(Address("")), null, "", emptyList(), "off", JSONObject())

        fun of(item: Item): RouteForm {
            val d = item.definition
            val tls = d.getIgnoringCase("tls") as? JSONObject
            val resolver = tls?.getIgnoringCase("certResolver")?.toString().orEmpty()
            val byHand = item.addresses.isEmpty() && item.proto != "udp"
            return RouteForm(
                item.name, item.proto, false, item.addresses,
                if (byHand) d.getIgnoringCase("rule")?.toString().orEmpty() else null,
                item.service, item.middlewares,
                when {
                    tls == null -> "off"
                    resolver.isNotEmpty() -> "r:$resolver"
                    else -> "file"
                },
                d, item.entryPoints,
                bare(tls?.getIgnoringCase("options")?.toString().orEmpty()).ifEmpty { "default" },
                d.getIgnoringCase("priority")?.toString().orEmpty().takeIf { it != "0" }.orEmpty(),
            )
        }
    }
}

data class Line(val mark: Char, val text: String)

fun diff(before: String, after: String): List<Line> {
    val a = before.trimEnd().let { if (it.isEmpty()) emptyList() else it.split('\n') }
    val b = after.trimEnd().let { if (it.isEmpty()) emptyList() else it.split('\n') }
    var head = 0
    while (head < a.size && head < b.size && a[head] == b[head]) head++
    var tail = 0
    while (tail < a.size - head && tail < b.size - head && a[a.size - 1 - tail] == b[b.size - 1 - tail]) tail++
    val x = a.subList(head, a.size - tail)
    val y = b.subList(head, b.size - tail)
    val out = a.subList(0, head).map { Line(' ', it) }.toMutableList()
    if (x.size.toLong() * y.size > 1_000_000) {
        x.forEach { out += Line('-', it) }
        y.forEach { out += Line('+', it) }
    } else {
        val t = Array(x.size + 1) { IntArray(y.size + 1) }
        for (i in x.indices.reversed()) for (j in y.indices.reversed()) {
            t[i][j] = if (x[i] == y[j]) 1 + t[i + 1][j + 1] else maxOf(t[i + 1][j], t[i][j + 1])
        }
        var i = 0
        var j = 0
        while (i < x.size || j < y.size) {
            if (i < x.size && j < y.size && x[i] == y[j]) {
                out += Line(' ', x[i]); i++; j++
            } else if (i < x.size && (j >= y.size || t[i + 1][j] >= t[i][j + 1])) {
                out += Line('-', x[i++])
            } else {
                out += Line('+', y[j++])
            }
        }
    }
    a.subList(a.size - tail, a.size).forEach { out += Line(' ', it) }
    return out
}

private val APPS = listOf(
    "forgejo-runner|act_runner" to "Forgejo or Gitea runner", "^git/" to "git", "netbird" to "NetBird",
    "immich.*android" to "Immich on Android", "immich.*ios" to "Immich on iOS", "^curl/" to "curl", "^wget" to "Wget",
    "^grpc-go" to "gRPC client", "^go-http-client" to "Go program", "^python" to "Python script", "bot|crawler|spider" to "Bot",
).map { Regex(it.first, RegexOption.IGNORE_CASE) to it.second }
private val BROWSERS = listOf("Edg(e|A|iOS)?/" to "Edge", "OPR/" to "Opera", "Vivaldi/" to "Vivaldi", "(Firefox|FxiOS)/" to "Firefox", "(Chrome|CriOS)/" to "Chrome", "Safari/" to "Safari")
    .map { Regex(it.first) to it.second }
private val SYSTEMS = listOf("Android" to "Android", "iPhone|iPad" to "iOS", "Windows" to "Windows", "Mac OS X" to "macOS", "Linux" to "Linux")
    .map { Regex(it.first) to it.second }

fun appName(agent: String): String {
    if (agent.isEmpty()) return "No app name"
    if (agent.startsWith("Mozilla/") && !Regex("bot|crawler|spider", RegexOption.IGNORE_CASE).containsMatchIn(agent)) {
        val browser = BROWSERS.firstOrNull { it.first.containsMatchIn(agent) }
        val system = SYSTEMS.firstOrNull { it.first.containsMatchIn(agent) }
        if (browser != null) return browser.second + (system?.let { " on " + it.second } ?: "")
    }
    return APPS.firstOrNull { it.first.containsMatchIn(agent) }?.second ?: agent.split('/', ' ')[0]
}
