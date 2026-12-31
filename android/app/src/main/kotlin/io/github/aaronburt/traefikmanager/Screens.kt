package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import android.content.Intent
import android.net.Uri
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

@Composable
fun ConnectScreen(
    server: String, onServer: (String) -> Unit, email: String, onEmail: (String) -> Unit,
    password: String, onPassword: (String) -> Unit, code: String, onCode: (String) -> Unit,
    askCode: Boolean, busy: Boolean, error: String, onContinue: () -> Unit, onScan: () -> Unit, onBack: () -> Unit,
    onPasskey: () -> Unit = {}, setupLink: String = "", onSetupLink: (String) -> Unit = {}, onSetup: () -> Unit = {},
) {
    var hasLink by rememberSaveable { mutableStateOf(false) }
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp, Alignment.CenterVertically),
    ) {
        Text("Traefik Manager", fontSize = 28.sp, fontWeight = FontWeight.Bold)
        Problem(error)
        if (askCode) {
            Field("Code from your authenticator app", code, onCode, mono = true, keyboard = KeyboardType.NumberPassword)
            Primary("Sign in", Modifier.fillMaxWidth(), !busy && code.isNotBlank(), onContinue)
            Secondary("Back", Modifier.fillMaxWidth(), onClick = onBack)
        } else {
            Field("Server address", server, onServer, mono = true, keyboard = KeyboardType.Uri)
            if (server.trim().startsWith("http://")) {
                Text("Not encrypted. Anyone on the network can read your password.", color = Warn, fontSize = 14.sp)
            }
            Field("Email", email, onEmail, keyboard = KeyboardType.Email)
            Field("Password", password, onPassword, password = true)
            Primary("Continue", Modifier.fillMaxWidth(), !busy && server.isNotBlank() && email.isNotBlank() && password.isNotEmpty(), onContinue)
            Secondary("Sign in with a passkey", Modifier.fillMaxWidth(), !busy && server.isNotBlank(), onClick = onPasskey)
            Secondary("Scan a QR code from the web panel", Modifier.fillMaxWidth(), !busy, onClick = onScan)
            if (hasLink) {
                Field("Setup link", setupLink, onSetupLink, mono = true, keyboard = KeyboardType.Uri)
                Primary("Open the link", Modifier.fillMaxWidth(), !busy && setupLink.contains("#setup-"), onSetup)
            } else {
                TextButton({ hasLink = true }) { Text("I have a setup link") }
            }
        }
    }
}

@Composable
fun LockScreen(server: String, onUnlock: () -> Unit, onSignOut: () -> Unit) {
    Column(
        Modifier.fillMaxSize().padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(22.dp, Alignment.CenterVertically),
    ) {
        Text("Traefik Manager", fontSize = 26.sp, fontWeight = FontWeight.Bold)
        Box(
            Modifier.size(104.dp).clip(CircleShape).background(Panel1).border(2.dp, Key, CircleShape)
                .clickable(role = Role.Button, onClick = onUnlock).semantics { contentDescription = "Unlock" },
            contentAlignment = Alignment.Center,
        ) { Icon(Icons.finger, null, Modifier.size(54.dp), Key) }
        Text(server.substringAfter("://"), color = Soft)
        TextButton(onSignOut) { Text("Sign out") }
    }
}

@Composable
fun RouteRow(route: Item, sub: String, value: String, onClick: () -> Unit) {
    Column(Modifier.fillMaxWidth().background(levelBg(route.level)).clickable(onClick = onClick)) {
        Row(Modifier.fillMaxWidth().heightIn(min = 56.dp).padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f).padding(end = 12.dp)) {
                Text(route.name, fontWeight = FontWeight.Bold)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                    if (route.level == "bad" || route.level == "warn") {
                        Icon(if (route.level == "bad") Icons.bad else Icons.warn, route.statusText, Modifier.size(14.dp), levelColor(route.level))
                    }
                    Text(sub, color = levelColor(route.level), fontSize = 13.sp)
                }
            }
            if (route.change.isNotEmpty()) Text("Pending", Modifier.padding(end = 10.dp), color = Key, fontSize = 12.sp)
            Text(value, fontWeight = FontWeight.Bold, fontSize = 15.sp)
        }
        HorizontalDivider(color = Rule)
    }
}

@Composable
fun OverviewScreen(panel: Panel, period: Int, onPeriod: (Int) -> Unit, onRoute: (Item) -> Unit, onCounts: () -> Unit = {}) {
    LazyColumn(Modifier.fillMaxSize()) {
        item { Header("Overview") }
        items(panel.attention) { r -> RouteRow(r, r.statusText, "") { onRoute(r) } }
        if (!panel.counting) {
            item {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("Request counts are off.", color = Soft)
                    if (panel.isAdmin) Secondary("Turn on", onClick = onCounts)
                }
            }
            item { EntryPoints(panel) }
            return@LazyColumn
        }
        val series = panel.series(period)
        item {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Segments(PERIODS, period, onPeriod)
                Stat("Requests", String.format("%,d", series.sumOf { maxOf(0, it) }), size = 30)
                Row {
                    Stat("Server errors", share(panel.errorShare(period)), Modifier.weight(1f))
                    Stat("Average response", panel.millis(period).let { if (it < 0) "No data" else "$it ms" }, Modifier.weight(1f))
                }
                Chart(series, listOf("1 hour", "24 hours", "72 hours", "7 days", "30 days")[period])
            }
        }
        val busiest = panel.busiest(period)
        val most = busiest.firstOrNull()?.second ?: 1
        items(busiest) { (route, n) ->
            Column(Modifier.clickable { onRoute(route) }.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row {
                    Text(route.name, Modifier.weight(1f), fontWeight = FontWeight.Bold)
                    Text(short(n), fontWeight = FontWeight.Bold)
                }
                Meter(n.toFloat() / most)
            }
        }
        item { EntryPoints(panel) }
    }
}

fun portText(p: JSONObject): String {
    val notes = listOfNotNull(
        "UDP".takeIf { p.optString("protocol") == "udp" },
        "HTTPS".takeIf { p.optBoolean("tls") },
        p.optString("redirectsTo").takeIf { it.isNotEmpty() }?.let { "redirects to $it" },
    )
    return (listOf("port ${p.optInt("port")}") + notes).joinToString(", ")
}

@Composable
private fun EntryPoints(panel: Panel) {
    val ports = panel.ports.filter { it.optString("name") != "traefik" }
    if (ports.isEmpty()) return
    Column(Modifier.padding(16.dp)) {
        Heading("Entry points")
        ports.forEach { Entry(it.optString("name"), portText(it)) }
    }
}

@Composable
fun Chart(series: List<Int>, period: String) {
    val top = maxOf(1, series.maxOrNull() ?: 1)
    Column {
        HorizontalDivider(color = Rule)
        Row(
            Modifier.fillMaxWidth().height(90.dp).semantics { contentDescription = "Requests over the last $period, at most $top in one bar" },
            horizontalArrangement = Arrangement.spacedBy(2.dp), verticalAlignment = Alignment.Bottom,
        ) {
            series.forEach { n ->
                val h = if (n <= 0) 0.dp else maxOf(2f, n * 80f / top).dp
                Box(Modifier.weight(1f).height(h).clip(RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)).background(Key))
            }
        }
        Row(Modifier.fillMaxWidth()) {
            Text("$period ago", Modifier.weight(1f), color = Soft, fontSize = 12.sp)
            Text("now", color = Soft, fontSize = 12.sp)
        }
    }
}

@Composable
fun RoutesScreen(panel: Panel, query: String, onQuery: (String) -> Unit, period: Int, onRoute: (Item) -> Unit, onAdd: () -> Unit, onPeriod: (Int) -> Unit = {}) {
    var filter by rememberSaveable { mutableStateOf("all") }
    var sort by rememberSaveable { mutableStateOf("status") }
    val found = panel.routes.filter { "${it.name} ${it.shown} ${it.service}".contains(query.trim(), ignoreCase = true) }
        .filter {
            when (filter) {
                "attention" -> it.level == "bad" || it.level == "warn"
                "pending" -> it.change.isNotEmpty()
                else -> true
            }
        }
    val shown = when (sort) {
        "name" -> found.sortedBy { it.name.lowercase() }
        "requests" -> found.sortedByDescending { panel.hits(it, period) ?: -1 }
        else -> found
    }
    Column(Modifier.fillMaxSize()) {
        Header("Routes") { if (panel.isAdmin) Secondary("Add", onClick = onAdd) }
        Field("", query, onQuery, Modifier.padding(horizontal = 16.dp), hint = "Search routes")
        Spacer(Modifier.height(12.dp))
        LazyColumn(Modifier.weight(1f)) {
            item {
                Column(Modifier.padding(horizontal = 16.dp).padding(bottom = 12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Box(Modifier.weight(1f)) { Choice("Show", listOf("all" to "All routes", "attention" to "Need attention", "pending" to "Pending"), filter) { filter = it } }
                        Box(Modifier.weight(1f)) { Choice("Sort by", listOfNotNull("status" to "Status", "name" to "Name", ("requests" to "Requests").takeIf { panel.counting }), sort) { sort = it } }
                    }
                    if (panel.counting) Segments(PERIODS, period, onPeriod)
                }
                HorizontalDivider(color = Rule)
            }
            items(shown, key = { it.proto + "/" + it.name }) { r ->
                RouteRow(r, r.shown, panel.hits(r, period)?.let(::short).orEmpty()) { onRoute(r) }
            }
            if (shown.isEmpty()) item { Text("No routes match.", Modifier.padding(16.dp), color = Soft) }
        }
    }
}

private fun securedBy(panel: Panel, route: Item): String {
    val tls = route.definition.getIgnoringCase("tls") as? JSONObject
    if (tls == null) {
        val web = panel.portsFor("http")
        val named = if (route.entryPoints.isNotEmpty()) web.filter { it.optString("name") in route.entryPoints }
        else web.filter { it.optBoolean("asDefault") }.ifEmpty { web }
        val from = named.firstOrNull { it.optBoolean("tls") } ?: return "No HTTPS"
        return "From entry point ${from.optString("name")}"
    }
    val resolver = tls.getIgnoringCase("certResolver")?.toString().orEmpty()
    val rules = tls.getIgnoringCase("options")?.toString()?.let(::bare).orEmpty()
    val kind = if (resolver.isNotEmpty()) "Automatic, $resolver" else "Uploaded certificate"
    return kind + if (rules.isNotEmpty()) " · TLS rules $rules" else ""
}

@Composable
private fun Fact(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(label, color = Soft)
        Text(value, Modifier.weight(1f), textAlign = TextAlign.End)
    }
}

@Composable
fun RouteScreen(
    m: Model, panel: Panel, route: Item, screen: Screen.Route, onEdit: () -> Unit, onYaml: () -> Unit,
    onService: (Item) -> Unit, onMiddleware: (Item) -> Unit,
) {
    Page(route.name, m) {
        val service = panel.find("services", route.proto, route.service)
        val down = service?.serverStatus?.filterValues { it != "UP" }?.keys.orEmpty()
        val sick = if (route.level == "bad" || route.level == "warn") route.level else service?.level?.takeIf { it == "bad" || it == "warn" }
        if (sick != null) {
            Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(levelBg(sick)).padding(14.dp)) {
                Text(if (sick == route.level) route.statusText else service?.statusText.orEmpty(), color = levelColor(sick), fontWeight = FontWeight.Bold)
                route.details.forEach { Text(it, fontSize = 14.sp) }
                down.forEach { Text(it, fontFamily = Mono, fontSize = 14.sp) }
            }
        }
        route.breaks.forEach { (policy, message) ->
            Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(WarnBg).padding(14.dp)) {
                Text(message, color = Warn)
                val found = panel.policies.firstOrNull { it.id == policy }
                if (panel.isAdmin && found != null) TextButton({ m.open(Screen.Policy(found)) }) { Text("See policy") }
            }
        }
        if (route.addresses.isEmpty()) Text(route.shown, fontFamily = Mono)
        else route.addresses.forEach { Text(it.shown(route.proto), fontFamily = Mono) }
        Fact("Arrives on", if (route.entryPoints.isEmpty()) "Any entry point" else route.entryPoints.joinToString { name ->
            panel.ports.firstOrNull { it.optString("name") == name }?.let { "$name, port ${it.optInt("port")}" } ?: name
        })
        if (route.proto != "udp") Fact("Secured by", securedBy(panel, route))
        route.definition.getIgnoringCase("priority")?.toString()?.takeIf { it != "0" }?.let { Fact("Priority", it) }
        if (route.service.isNotEmpty()) Linked("Service", route.service, service?.let { { onService(it) } })
        route.middlewares.forEach { name ->
            val found = panel.find("middlewares", route.proto, name)
            Linked("Middleware", name, found?.let { { onMiddleware(it) } })
        }
        if (panel.counting && route.proto == "http") {
            Heading("Requests")
            Row { PERIODS.forEachIndexed { i, p -> Stat(p, panel.hits(route, i)?.let(::short) ?: "–", Modifier.weight(1f), 16) } }
        }
        if (route.proto == "http") TestAddress(m, route)
        if (panel.isAdmin) {
            if (route.readOnly.isNotEmpty()) Text(route.readOnly, color = Soft)
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Secondary("Edit route", Modifier.weight(1f), route.readOnly.isEmpty(), onClick = onEdit)
                Secondary("YAML", Modifier.weight(1f), onClick = onYaml)
            }
            if (route.proto == "http") Visitors(m, route, screen)
        }
    }
}

@Composable
private fun TestAddress(m: Model, route: Item) {
    var url by rememberSaveable(route.name) {
        val a = route.addresses.firstOrNull()
        mutableStateOf(if (a == null) "" else "https://" + a.host.replace("*", "any") + if (a.match == "prefix" || a.match == "exact") a.path else "/")
    }
    var answer by remember(route.name) { mutableStateOf("" to false) }
    val wanted = route.addresses.firstOrNull()?.also.orEmpty().filter { !it.not }
    var more by rememberSaveable(route.name) { mutableStateOf(wanted.isNotEmpty()) }
    var method by rememberSaveable(route.name) { mutableStateOf(wanted.firstOrNull { it.type == "Method" }?.values?.firstOrNull() ?: "GET") }
    var ip by rememberSaveable(route.name) { mutableStateOf(wanted.firstOrNull { it.type == "ClientIP" }?.values?.firstOrNull()?.substringBefore('/').orEmpty()) }
    var headers by rememberSaveable(route.name) { mutableStateOf(wanted.filter { it.type == "Header" }.joinToString("\n") { "${it.key}: ${it.value}" }) }
    Heading("Test an address")
    Field("Web address", url, { url = it; answer = "" to false }, mono = true, keyboard = KeyboardType.Uri)
    if (more) {
        Field("Method", method, { method = it; answer = "" to false }, mono = true)
        Field("Visitor IP", ip, { ip = it; answer = "" to false }, mono = true)
        Field("Headers, one on each line", headers, { headers = it; answer = "" to false }, mono = true, lines = 2, hint = "X-Name: value")
    } else TextButton({ more = true }) { Text("Request details") }
    Secondary("Test", Modifier.fillMaxWidth(), !m.busy && url.isNotBlank()) {
        val sent = JSONObject()
        lines(headers).filter { ':' in it }.forEach { sent.put(it.substringBefore(':').trim(), it.substringAfter(':').trim()) }
        m.act("POST", "/api/test-address", JSONObject().put("url", url.trim()).put("method", method.trim()).put("ip", ip.trim()).put("headers", sent)) { result ->
            val names = (result as? JSONObject)?.optJSONArray("matches")?.objects().orEmpty().map { bare(it.optString("name")) }
            answer = when {
                names.isEmpty() -> "No route matches. Visitors would see a 404 page." to false
                names.first() == route.name -> "This route answers." to true
                route.name in names -> "${names.first()} answers instead. Both match, and it has the higher priority." to false
                else -> "${names.first()} answers instead. This route does not match that address." to false
            }
        }
    }
    if (answer.first.isNotEmpty()) Text(answer.first, color = if (answer.second) Add else Warn)
}

@Composable
private fun Linked(label: String, value: String, onClick: (() -> Unit)?) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f), color = Soft)
        Text(value, fontFamily = Mono, color = if (onClick != null) Key else Ink)
    }
}

fun byApp(rows: List<JSONObject>): List<Triple<String, Int, Int>> =
    rows.groupBy { appName(it.optString("agent")) }
        .map { (app, all) -> Triple(app, all.sumOf { it.optInt("n") }, all.sumOf { it.optInt("errors") }) }
        .sortedByDescending { it.second }

private fun errorText(n: Int) = if (n == 1) "1 error" else String.format("%,d errors", n)

@Composable
private fun Visitors(m: Model, route: Item, screen: Screen.Route) {
    var open by remember { mutableStateOf("") }
    var group by rememberSaveable { mutableStateOf(0) }
    Heading("Who's requesting")
    Segments(listOf("1 hour", "24 hours", "7 days"), m.visitPeriod) { m.visitPeriod = it }
    val hosts = route.addresses.map { it.host }.distinct()
    if (hosts.size > 1) Choice("Domain", listOf("" to "All domains") + hosts.map { it to it }, screen.domain) { screen.domain = it }
    val visits = m.visits
    when {
        m.visitsError.isNotEmpty() -> Problem(m.visitsError)
        visits == null -> Text("Loading", color = Soft)
        visits.optString("state") != "on" -> {
            Text(visits.optString("error").ifEmpty { "Visitor details are off." }, color = Soft)
            Secondary("Turn on") { m.open(Screen.Setup(true)) }
        }
        else -> {
            val total = visits.optInt("n")
            Row {
                Stat("Requests", String.format("%,d", total), Modifier.weight(1f))
                Stat("Errors", share(if (total > 0) visits.optInt("errors").toDouble() / total else 0.0), Modifier.weight(1f))
            }
            Segments(listOf("By address", "By app"), group) { group = it }
            val rows = visits.optJSONArray("rows")?.objects().orEmpty()
            if (group == 1) {
                val apps = byApp(rows)
                val most = maxOf(1, apps.firstOrNull()?.second ?: 1)
                apps.forEach { (app, n, errors) ->
                    Column(Modifier.fillMaxWidth().padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                        Row {
                            Text(app, Modifier.weight(1f), fontWeight = FontWeight.Bold)
                            Text(String.format("%,d", n), fontWeight = FontWeight.Bold)
                        }
                        if (errors > 0) Text(errorText(errors), color = Soft, fontSize = 13.sp)
                        Meter(n.toFloat() / most)
                    }
                    HorizontalDivider(color = Rule)
                }
            } else {
                val most = maxOf(1, rows.maxOfOrNull { it.optInt("n") } ?: 1)
                rows.forEach { row ->
                    val id = row.optString("address") + " " + row.optString("agent")
                    Column(Modifier.fillMaxWidth().clickable { open = if (open == id) "" else id }.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                        Row {
                            Text(row.optString("address"), Modifier.weight(1f), fontFamily = Mono, fontWeight = FontWeight.Bold)
                            Text(String.format("%,d", row.optInt("n")), fontWeight = FontWeight.Bold)
                        }
                        Row {
                            Text(appName(row.optString("agent")) + if (row.optBoolean("local")) " · your network" else "", Modifier.weight(1f), color = Soft, fontSize = 13.sp)
                            val errors = row.optInt("errors")
                            if (errors > 0) Text(errorText(errors), color = Soft, fontSize = 13.sp)
                        }
                        Meter(row.optInt("n").toFloat() / most)
                        if (open == id) {
                            Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(Panel1).padding(12.dp)) {
                                Text(row.optString("agent"), color = Soft, fontFamily = Mono, fontSize = 12.sp)
                                row.optJSONArray("paths")?.objects()?.forEach { p ->
                                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                        Text(p.optString("path"), Modifier.weight(1f), fontFamily = Mono, fontSize = 13.sp)
                                        Text(p.optInt("status").toString(), color = Soft, fontSize = 13.sp)
                                        Text(p.optInt("n").toString(), fontSize = 13.sp)
                                    }
                                }
                            }
                        }
                    }
                    HorizontalDivider(color = Rule)
                }
            }
            if (rows.isEmpty()) Text("No requests in this time.", color = Soft)
        }
    }
}

@Composable
fun EditScreen(
    panel: Panel, form: RouteForm, onForm: (RouteForm) -> Unit, newName: String, onName: (String) -> Unit,
    busy: Boolean, error: String, sure: Boolean, onBack: () -> Unit, onSave: () -> Unit, onDelete: () -> Unit,
) {
    Column(Modifier.fillMaxSize()) {
        Header(if (form.isNew) "Add route" else "Edit ${form.name}", onBack)
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Problem(error)
            if (form.isNew) {
                Field("Name", newName, onName, mono = true)
                Choice("Traffic type", listOf("http" to "Web (HTTP)", "tcp" to "Other (TCP)", "udp" to "Other (UDP)"), form.proto) {
                    if (it != form.proto) onForm(form.copy(addresses = form.addresses.map { a -> a.copy(also = a.also.filter { c -> c.type in conditionsFor(it) }) }, proto = it, service = "", middlewares = emptyList(), rule = null, https = if (it == "udp") "off" else form.https, ports = emptyList(), options = "default", priority = ""))
                }
            }
            if (form.rule != null) {
                Field("Rule", form.rule, { onForm(form.copy(rule = it)) }, mono = true, lines = 3)
                TextButton({ onForm(form.copy(rule = null, addresses = form.addresses.ifEmpty { listOf(Address("")) })) }) { Text("Use address fields instead") }
            } else if (form.proto != "udp") {
                form.addresses.forEachIndexed { i, a ->
                    fun set(next: Address) = onForm(form.copy(addresses = form.addresses.toMutableList().also { it[i] = next }))
                    Field(if (i == 0) "Domain (* for any)" else "Domain ${i + 1}", a.host, { set(a.copy(host = it)) }, mono = true, keyboard = KeyboardType.Uri)
                    if (form.proto == "http") {
                        Choice("Path", listOf("all" to "Any path", "prefix" to "Starts with", "exact" to "Exactly", "regex" to "Regex"), a.match) { set(a.copy(match = it)) }
                        if (a.match != "all") Field("Path to match", a.path, { set(a.copy(path = it)) }, mono = true)
                    }
                    ConditionFields(form.proto, a.also) { set(a.copy(also = it)) }
                    if (form.addresses.size > 1) {
                        TextButton({ onForm(form.copy(addresses = form.addresses.filterIndexed { j, _ -> j != i })) }) { Text("Remove this domain") }
                    }
                }
                TextButton({ onForm(form.copy(addresses = form.addresses + Address(""))) }) { Text("Add another domain") }
                TextButton({ onForm(form.copy(rule = ruleFor(form.addresses, form.proto))) }) { Text("Write the rule by hand") }
            }
            val services = panel.items("services").filter { it.proto == form.proto }.map { it.name }
            val serviceOptions = (services + listOf(form.service).filter { it.isNotEmpty() }).distinct()
            Choice("Service", serviceOptions.map { it to it }, form.service.ifEmpty { "Choose" }) { onForm(form.copy(service = it)) }
            if (form.proto != "udp") {
                val middlewares = panel.items("middlewares").filter { it.proto == form.proto }.map { it.name }
                if (middlewares.isNotEmpty() || form.middlewares.isNotEmpty()) {
                    Column {
                        Text("Middlewares, in the order ticked", color = Soft, fontSize = 14.sp)
                        (form.middlewares + middlewares).distinct().forEach { name ->
                            val on = name in form.middlewares
                            Row(
                                Modifier.fillMaxWidth().heightIn(min = 48.dp).toggleable(on, role = Role.Checkbox) {
                                    onForm(form.copy(middlewares = if (it) form.middlewares + name else form.middlewares - name))
                                },
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Checkbox(on, null)
                                Text(name, Modifier.padding(start = 10.dp).weight(1f), fontFamily = Mono)
                                if (on) Text("${form.middlewares.indexOf(name) + 1}", color = Soft)
                            }
                        }
                    }
                }
                val https = buildList {
                    add("off" to "No HTTPS set on the route")
                    add("file" to "Uploaded certificate")
                    (panel.resolvers + listOf(form.https).filter { it.startsWith("r:") }.map { it.removePrefix("r:") }).distinct()
                        .forEach { add("r:$it" to "Automatic, $it") }
                }
                Choice("HTTPS", https, form.https) { onForm(form.copy(https = it)) }
                if (form.https != "off") {
                    val rules = (listOf("default") + tlsOptions(panel).map { it.name } + form.options).distinct()
                    Choice("TLS rules", rules.map { it to it }, form.options) { onForm(form.copy(options = it)) }
                }
            }
            val ports = panel.portsFor(form.proto).map { it.optString("name") to portText(it) }
            val entries = ports + form.ports.filter { name -> ports.none { it.first == name } }.map { it to "Not known to Traefik" }
            if (entries.isNotEmpty()) {
                Column {
                    Text("Entry points. Tick none to use any.", color = Soft, fontSize = 14.sp)
                    entries.forEach { (name, detail) ->
                        Check("$name, $detail", name in form.ports) { onForm(form.copy(ports = if (it) form.ports + name else form.ports - name)) }
                    }
                }
            }
            if (form.proto != "udp") Field("Priority (empty for automatic)", form.priority, { v -> onForm(form.copy(priority = v.filter { it.isDigit() })) }, keyboard = KeyboardType.Number)
            if (form.isNew) Field("Extra router settings (YAML)", form.extra, { onForm(form.copy(extra = it)) }, mono = true, lines = 3)
            if (!form.isNew) Secondary(if (sure) "Press again to delete" else "Delete route", Modifier.fillMaxWidth(), !busy, Bad, onDelete)
            Spacer(Modifier.height(8.dp))
        }
        BottomBar {
            Secondary("Cancel", Modifier.weight(1f), onClick = onBack)
            Primary("Save", Modifier.weight(2f), !busy && (!form.isNew || newName.isNotBlank()), onSave)
        }
    }
}

@Composable
fun YamlScreen(title: String, text: String, onText: (String) -> Unit, readOnly: String, busy: Boolean, error: String, onBack: () -> Unit, onSave: () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        Header(title, onBack)
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Problem(error)
            if (readOnly.isNotEmpty()) Text(readOnly, color = Soft)
            Field("YAML", text, onText, mono = true, lines = 12, enabled = readOnly.isEmpty())
        }
        if (readOnly.isEmpty()) BottomBar {
            Secondary("Cancel", Modifier.weight(1f), onClick = onBack)
            Primary("Save", Modifier.weight(2f), !busy, onSave)
        }
    }
}

@Composable
fun ReviewScreen(panel: Panel, busy: Boolean, error: String, applyLabel: String, onBack: () -> Unit, onDiscard: (JSONObject) -> Unit, onApply: () -> Unit, onUndo: (String) -> Unit) {
    Column(Modifier.fillMaxSize()) {
        Header("Review changes", onBack)
        LazyColumn(Modifier.weight(1f).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            item { Problem(error) }
            items(panel.changes) { c ->
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Heading(c.optString("name"))
                    Text("${c.optString("kind")} · ${c.optString("action")} by ${c.optString("by")}", color = Soft, fontSize = 13.sp)
                    if (c.optString("conflict").isNotEmpty()) Problem(c.optString("conflict"))
                    Diff(c.optString("beforeYaml"), c.optString("afterYaml"))
                    if (panel.isAdmin) Secondary("Discard", enabled = !busy) { onDiscard(c) }
                }
            }
            if (panel.changes.isEmpty()) {
                item { Text("Nothing is waiting to be applied.", color = Soft) }
                val last = panel.lastApplied
                if (last != null && panel.isAdmin) {
                    item { Secondary("Undo the last apply by ${last.optString("by")}", Modifier.fillMaxWidth(), !busy) { onUndo(last.getString("id")) } }
                }
            }
        }
        if (panel.isAdmin && panel.changes.isNotEmpty()) BottomBar {
            Primary(applyLabel, Modifier.weight(1f), !busy && panel.changes.none { it.optString("conflict").isNotEmpty() }, onApply)
        }
    }
}

@Composable
fun Diff(before: String, after: String) {
    SelectionContainer {
        Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(Panel1).padding(12.dp)) {
            diff(before, after).forEach { line ->
                val color = when (line.mark) {
                    '+' -> Add
                    '-' -> Soft
                    else -> Ink
                }
                Text(
                    "${line.mark} ${line.text}", color = color, fontFamily = Mono, fontSize = 13.sp,
                    textDecoration = if (line.mark == '-') TextDecoration.LineThrough else null,
                )
            }
        }
    }
}

@Composable
fun AlertsScreen(panel: Panel, onOpen: (JSONObject) -> Unit, onReview: () -> Unit) {
    LazyColumn(Modifier.fillMaxSize()) {
        item { Header("Alerts") }
        item {
            val n = panel.changes.size
            val text = if (n == 0) "Changes and undo" else if (n == 1) "1 pending change" else "$n pending changes"
            Secondary(text, Modifier.fillMaxWidth().padding(16.dp), onClick = onReview)
        }
        items(panel.notifications) { x ->
            val level = x.optString("level")
            Column(Modifier.fillMaxWidth().background(levelBg(level)).clickable { onOpen(x) }) {
                Column(Modifier.padding(16.dp)) {
                    Text(x.optString("title"), fontWeight = FontWeight.Bold, color = levelColor(level))
                    if (x.optString("text").isNotEmpty()) Text(x.optString("text"), fontSize = 14.sp)
                }
                HorizontalDivider(color = Rule)
            }
        }
        if (panel.notifications.isEmpty()) item { Text("Nothing needs fixing.", Modifier.padding(16.dp), color = Soft) }
    }
}

private data class Spot(val id: String, val label: String, val admin: Boolean = false)

private val SPOTS = listOf(
    Spot("services", "Services"), Spot("middlewares", "Middlewares"), Spot("certificates", "Certificates and TLS rules"),
    Spot("logs", "Logs", true), Spot("sessions", "Sessions and password"), Spot("phones", "Phones"), Spot("passkeys", "Passkeys"),
    Spot("policies", "Route policies", true), Spot("people", "People and sign-in", true), Spot("failed", "Failed sign-ins", true), Spot("alerts", "Alert webhooks", true),
    Spot("plugins", "Plugins", true), Spot("assist", "Assist", true), Spot("updates", "Updates", true), Spot("restart", "Restart Traefik", true), Spot("phone", "This phone"),
)

@Composable
fun MoreScreen(m: Model, panel: Panel) {
    var query by rememberSaveable { mutableStateOf("") }
    val q = query.trim()
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Header("More")
        Column(Modifier.padding(horizontal = 16.dp)) {
            Field("", query, { query = it }, hint = "Search pages, routes and services")
            Spacer(Modifier.height(8.dp))
            SPOTS.filter { (panel.isAdmin || !it.admin) && it.label.contains(q, ignoreCase = true) }.forEach { spot ->
                Entry(spot.label, onClick = { m.open(Screen.Section(spot.id)) })
            }
            if (q.isNotEmpty()) {
                fun match(x: Item) = x.json.optString("source") != "internal" && "${x.name} ${x.shown} ${x.servers.joinToString()}".contains(q, ignoreCase = true)
                panel.routes.filter(::match).forEach { r -> Entry(r.name, "Route · ${r.shown}", onClick = { m.open(Screen.Route(r.proto, r.name)) }) }
                panel.items("services").filter(::match).forEach { x -> Entry(x.name, "Service", onClick = { m.openService(x) }) }
                panel.items("middlewares").filter(::match).forEach { x -> Entry(x.name, "Middleware", onClick = { m.openMiddleware(x) }) }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
fun SettingsScreen(
    m: Model, name: String, lock: Boolean, onLock: (Boolean) -> Unit, canLock: Boolean,
    notify: Boolean, onNotify: (Boolean) -> Unit, delivery: String, watch: Boolean, onWatch: (Boolean) -> Unit, onWeb: () -> Unit,
) {
    Page("This phone", m) {
        Stat("Signed in as", name)
        Stat("Server", m.server.substringAfter("://"))
        Toggle("Unlock with fingerprint", if (canLock) "" else "Set a screen lock on this phone first.", lock && canLock, canLock, onLock)
        Toggle("Notifications", delivery, notify, true, onNotify)
        Toggle("Check the server is online", "Tells you if it does not answer twice in a row.", watch, true, onWatch)
        if (watch) {
            Choice("How often", listOf("15" to "Every 15 minutes", "60" to "Every hour", "360" to "Every 6 hours"), m.watchMinutes.toString()) {
                m.watchEvery(it.toInt())
            }
            Text("Android may delay a check while the phone is asleep. A server you can only reach at home counts as offline when you are away.", color = Soft, fontSize = 13.sp)
        }
        Pick("Text and button size", listOf(80, 90, 100, 115, 130), m.zoom, { "$it%" }) { m.resize(it) }
        Check("Stronger contrast", m.contrast) { m.contrasting(it) }
        Secondary("Open the web panel", Modifier.fillMaxWidth(), onClick = onWeb)
        Sure("Sign out", Modifier.fillMaxWidth(), color = Ink) { m.signOut() }
        Text("Version ${BuildConfig.VERSION_NAME} · AGPL-3.0", color = Soft, fontSize = 13.sp)
    }
}

@Composable
fun SetupAccountScreen(m: Model, onBack: () -> Unit) {
    val o = m.setup ?: return
    val context = LocalContext.current
    var name by rememberSaveable { mutableStateOf(o.optString("name")) }
    var email by rememberSaveable { mutableStateOf(o.optString("email")) }
    var password by remember { mutableStateOf("") }
    var code by rememberSaveable { mutableStateOf("") }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Text(if (o.optBoolean("first")) "Create the first account" else "Set up your account", fontSize = 24.sp, fontWeight = FontWeight.Bold)
        Problem(m.error)
        Field("Name", name, { name = it })
        Field("Email", email, { email = it }, keyboard = KeyboardType.Email)
        Field("Password, at least 12 characters", password, { password = it }, password = true)
        Text("Add this account to your authenticator app.", color = Soft)
        Secondary("Open in authenticator app", Modifier.fillMaxWidth()) {
            runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(o.optString("link")))) }
                .onFailure { m.error = "No authenticator app on this phone. Copy the key instead." }
        }
        Code(o.optString("secret"), "Copy the key", true)
        Qr(o.optString("qr"), "QR code for your authenticator app")
        CodeField(code) { code = it }
        Primary("Finish", Modifier.fillMaxWidth(), !m.busy && name.isNotBlank() && email.isNotBlank() && password.length >= 12 && code.isNotBlank()) {
            m.finishSetup(name, email, password, code)
        }
        Secondary("Cancel", Modifier.fillMaxWidth(), onClick = onBack)
    }
}

@Composable
private fun Toggle(label: String, detail: String, on: Boolean, enabled: Boolean, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().heightIn(min = 56.dp).toggleable(on, enabled = enabled, role = Role.Switch, onValueChange = onChange), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(label, fontWeight = FontWeight.Bold)
            if (detail.isNotEmpty()) Text(detail, color = Soft, fontSize = 13.sp)
        }
        Switch(on, null, enabled = enabled)
    }
}

@Composable
fun PairScreen(server: String, busy: Boolean, error: String, onConnect: () -> Unit, onCancel: () -> Unit) {
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp, Alignment.CenterVertically),
    ) {
        Text("Connect to this server?", fontSize = 24.sp, fontWeight = FontWeight.Bold)
        Text(server, fontFamily = Mono)
        if (server.startsWith("http://")) Text("Not encrypted. Anyone on the network can read what you send.", color = Warn, fontSize = 14.sp)
        Problem(error)
        Primary("Connect", Modifier.fillMaxWidth(), !busy, onConnect)
        Secondary("Cancel", Modifier.fillMaxWidth(), onClick = onCancel)
    }
}
