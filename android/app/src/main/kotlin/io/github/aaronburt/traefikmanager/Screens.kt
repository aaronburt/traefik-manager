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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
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
) {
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
            Secondary("Scan a QR code from the web panel", Modifier.fillMaxWidth(), !busy, onClick = onScan)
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
fun OverviewScreen(panel: Panel, period: Int, onPeriod: (Int) -> Unit, onRoute: (Item) -> Unit) {
    LazyColumn(Modifier.fillMaxSize()) {
        item { Header("Overview") }
        items(panel.attention) { r -> RouteRow(r, r.statusText, "") { onRoute(r) } }
        if (!panel.counting) {
            item { Text("Request counts are off. Turn them on from the Routes page of the web panel.", Modifier.padding(16.dp), color = Soft) }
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
fun RoutesScreen(panel: Panel, query: String, onQuery: (String) -> Unit, period: Int, onRoute: (Item) -> Unit, onAdd: () -> Unit) {
    val shown = panel.routes.filter { "${it.name} ${it.shown} ${it.service}".contains(query.trim(), ignoreCase = true) }
    Column(Modifier.fillMaxSize()) {
        Header("Routes") { if (panel.isAdmin) Secondary("Add", onClick = onAdd) }
        Field("", query, onQuery, Modifier.padding(horizontal = 16.dp), hint = "Search routes")
        Spacer(Modifier.height(12.dp))
        LazyColumn(Modifier.weight(1f)) {
            item { HorizontalDivider(color = Rule) }
            items(shown, key = { it.proto + "/" + it.name }) { r ->
                RouteRow(r, r.shown, panel.hits(r, period)?.let(::short).orEmpty()) { onRoute(r) }
            }
            if (shown.isEmpty()) item { Text("No routes match.", Modifier.padding(16.dp), color = Soft) }
        }
    }
}

@Composable
fun RouteScreen(
    panel: Panel, route: Item, visits: JSONObject?, visitsError: String, period: Int, onPeriod: (Int) -> Unit,
    onBack: () -> Unit, onEdit: () -> Unit, onYaml: () -> Unit, onService: (Item) -> Unit, onMiddleware: (Item) -> Unit,
) {
    var open by remember { mutableStateOf("") }
    Column(Modifier.fillMaxSize()) {
        Header(route.name, onBack)
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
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
            Text(route.shown, fontFamily = Mono)
            if (route.service.isNotEmpty()) Linked("Service", route.service, service?.let { { onService(it) } })
            route.middlewares.forEach { name ->
                val m = panel.find("middlewares", route.proto, name)
                Linked("Middleware", name, m?.takeIf { panel.isAdmin }?.let { { onMiddleware(it) } })
            }
            if (panel.isAdmin) {
                if (route.readOnly.isNotEmpty()) Text(route.readOnly, color = Soft)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Secondary("Edit route", Modifier.weight(1f), route.readOnly.isEmpty(), onClick = onEdit)
                    Secondary("YAML", Modifier.weight(1f), onClick = onYaml)
                }
                if (route.proto == "http") Visitors(visits, visitsError, period, onPeriod, open) { open = if (open == it) "" else it }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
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

@Composable
private fun Visitors(visits: JSONObject?, error: String, period: Int, onPeriod: (Int) -> Unit, open: String, onOpen: (String) -> Unit) {
    Heading("Who's requesting")
    Segments(listOf("1 hour", "24 hours", "7 days"), period, onPeriod)
    when {
        error.isNotEmpty() -> Problem(error)
        visits == null -> Text("Loading", color = Soft)
        visits.optString("state") != "on" -> Text(visits.optString("error").ifEmpty { "Visitor details are off. Turn them on from the web panel." }, color = Soft)
        else -> {
            val total = visits.optInt("n")
            Row {
                Stat("Requests", String.format("%,d", total), Modifier.weight(1f))
                Stat("Errors", share(if (total > 0) visits.optInt("errors").toDouble() / total else 0.0), Modifier.weight(1f))
            }
            val rows = visits.optJSONArray("rows")?.objects().orEmpty()
            val most = maxOf(1, rows.maxOfOrNull { it.optInt("n") } ?: 1)
            rows.forEach { row ->
                val id = row.optString("address") + " " + row.optString("agent")
                Column(Modifier.fillMaxWidth().clickable { onOpen(id) }.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                    Row {
                        Text(row.optString("address"), Modifier.weight(1f), fontFamily = Mono, fontWeight = FontWeight.Bold)
                        Text(String.format("%,d", row.optInt("n")), fontWeight = FontWeight.Bold)
                    }
                    Row {
                        Text(appName(row.optString("agent")) + if (row.optBoolean("local")) " · your network" else "", Modifier.weight(1f), color = Soft, fontSize = 13.sp)
                        val errors = row.optInt("errors")
                        if (errors > 0) Text(if (errors == 1) "1 error" else String.format("%,d errors", errors), color = Soft, fontSize = 13.sp)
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
            if (form.isNew) Field("Name", newName, onName, mono = true)
            if (form.rule != null) {
                Field("Rule", form.rule, { onForm(form.copy(rule = it)) }, mono = true, lines = 3)
            } else if (form.proto != "udp") {
                form.addresses.forEachIndexed { i, a ->
                    fun set(next: Address) = onForm(form.copy(addresses = form.addresses.toMutableList().also { it[i] = next }))
                    Field(if (i == 0) "Domain" else "Domain ${i + 1}", a.host, { set(a.copy(host = it)) }, mono = true, keyboard = KeyboardType.Uri)
                    if (form.proto == "http") {
                        Choice("Path", listOf("all" to "Any path", "prefix" to "Starts with", "exact" to "Exactly", "regex" to "Regex"), a.match) { set(a.copy(match = it)) }
                        if (a.match != "all") Field("Path to match", a.path, { set(a.copy(path = it)) }, mono = true)
                    }
                    if (form.addresses.size > 1) {
                        TextButton({ onForm(form.copy(addresses = form.addresses.filterIndexed { j, _ -> j != i })) }) { Text("Remove this domain") }
                    }
                }
                TextButton({ onForm(form.copy(addresses = form.addresses + Address(""))) }) { Text("Add another domain") }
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
            }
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
fun ServiceScreen(
    service: Item, servers: List<String>, onServers: (List<String>) -> Unit, admin: Boolean, busy: Boolean, error: String,
    onBack: () -> Unit, onYaml: () -> Unit, onSave: () -> Unit,
) {
    val editable = admin && service.readOnly.isEmpty() && service.servers.isNotEmpty()
    Column(Modifier.fillMaxSize()) {
        Header(service.name, onBack)
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Problem(error)
            if (service.readOnly.isNotEmpty()) Text(service.readOnly, color = Soft)
            if (editable) {
                servers.forEachIndexed { i, s ->
                    Field("Server ${i + 1}", s, { v -> onServers(servers.toMutableList().also { it[i] = v }) }, mono = true, keyboard = KeyboardType.Uri)
                    service.serverStatus[s]?.let { if (it != "UP") Text("Down", color = Warn) }
                    if (servers.size > 1) TextButton({ onServers(servers.filterIndexed { j, _ -> j != i }) }) { Text("Remove this server") }
                }
                TextButton({ onServers(servers + "") }) { Text("Add a server") }
            } else {
                service.servers.forEach { Text(it, fontFamily = Mono) }
            }
            if (admin) Secondary("YAML", Modifier.fillMaxWidth(), onClick = onYaml)
        }
        if (editable) BottomBar {
            Secondary("Cancel", Modifier.weight(1f), onClick = onBack)
            Primary("Save", Modifier.weight(2f), !busy && servers.any { it.isNotBlank() }, onSave)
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

@Composable
fun SettingsScreen(
    server: String, name: String, admin: Boolean, lock: Boolean, onLock: (Boolean) -> Unit, canLock: Boolean,
    notify: Boolean, onNotify: (Boolean) -> Unit, delivery: String, onWeb: () -> Unit, onSignOut: () -> Unit,
) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Header("Settings")
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Stat("Signed in as", name)
            Stat("Server", server.substringAfter("://"))
            Toggle("Unlock with fingerprint", if (canLock) "" else "Set a screen lock on this phone first.", lock && canLock, canLock, onLock)
            Toggle("Notifications", delivery, notify, true, onNotify)
            Secondary("Open the web panel", Modifier.fillMaxWidth(), onClick = onWeb)
            if (admin) Text("Certificates, people, plugins and webhooks are managed there.", color = Soft, fontSize = 14.sp)
            Secondary("Sign out", Modifier.fillMaxWidth(), onClick = onSignOut)
            Text("Version ${BuildConfig.VERSION_NAME} · AGPL-3.0", color = Soft, fontSize = 13.sp)
        }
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
