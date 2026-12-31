package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

data class PolicyForm(
    val id: String = "",
    val name: String = "",
    val all: Boolean = true,
    val routes: List<String> = emptyList(),
    val middlewares: List<String> = emptyList(),
    val local: Boolean = false,
) {
    val isNew: Boolean get() = id.isEmpty()
    val checkable: Boolean get() = (local || middlewares.isNotEmpty()) && (all || routes.isNotEmpty())

    fun problem(): String = when {
        name.isBlank() -> "Enter a name."
        !all && routes.isEmpty() -> "Choose at least one route."
        !local && middlewares.isEmpty() -> "Choose what the routes need."
        else -> ""
    }

    fun body(): JSONObject = JSONObject().put("name", name.trim()).put("all", all).put("routes", JSONArray(routes))
        .put("middlewares", JSONArray(middlewares)).put("local", local)

    fun needs(): String = (middlewares + listOfNotNull("Local addresses only".takeIf { local })).joinToString()

    fun applies(): String {
        val names = routes.joinToString { it.substringAfter('/') }
        return if (all) "Every route" + if (routes.isNotEmpty()) " except $names" else "" else names
    }

    companion object {
        fun of(o: JSONObject) = PolicyForm(
            o.optString("id"), o.optString("name"), o.optBoolean("all"), o.optJSONArray("routes")?.strings().orEmpty(),
            o.optJSONArray("middlewares")?.strings().orEmpty(), o.optBoolean("local"),
        )
    }
}

fun routeKey(route: Item) = "${route.proto}/${route.name}"

@Composable
fun PoliciesScreen(m: Model, panel: Panel) {
    Page("Route policies", m, action = { Secondary("Add") { m.open(Screen.Policy(PolicyForm())) } }) {
        val rules = panel.policies
        if (rules.isEmpty()) {
            Text("No policies yet. A policy says what routes must have, such as a sign-in middleware.", color = Soft)
            return@Page
        }
        Check("Use policies", panel.policiesOn, !m.busy) { on ->
            m.act("PUT", "/api/policies", body("on" to on), if (on) "Policies are on." else "Policies are off.")
        }
        rules.forEach { p ->
            val broken = panel.liveRoutes.count { r -> r.breaks.any { it.first == p.id } }
            val state = if (!panel.policiesOn) "Off" else if (broken == 0) "Followed" else count(broken, "route breaks it", "routes break it")
            Entry(p.name, p.applies(), state, if (panel.policiesOn && broken > 0) "warn" else "", { m.open(Screen.Policy(p)) }) {
                Text("Needs one of: ${p.needs()}", color = Soft, fontSize = 13.sp)
            }
        }
        Text("Edits that break a policy are refused. Changes made to the files by hand show a warning.", color = Soft, fontSize = 13.sp)
    }
}

@Composable
fun PolicyScreen(m: Model, panel: Panel, screen: Screen.Policy) {
    val f = screen.form
    fun set(next: PolicyForm) { screen.form = next }
    var found by remember { mutableStateOf<List<String>?>(null) }
    var failed by remember { mutableStateOf("") }
    LaunchedEffect(f.all, f.routes, f.middlewares, f.local) {
        found = null
        failed = ""
        if (!f.checkable) return@LaunchedEffect
        delay(300)
        try {
            val result = withContext(Dispatchers.IO) { m.store.api().obj("POST", "/api/policies/check", f.copy(name = "x").body()) }
            found = result.optJSONArray("breaches")?.objects().orEmpty().map { it.optString("route") }.distinct()
        } catch (e: ApiError) {
            failed = e.message.orEmpty()
        }
    }
    Page(
        if (f.isNew) "Add policy" else "Edit policy", m,
        bottom = {
            Secondary("Cancel", Modifier.weight(1f), onClick = m::back)
            Primary("Save", Modifier.weight(2f), !m.busy && f.problem().isEmpty()) {
                m.act(if (f.isNew) "POST" else "PUT", "/api/policies" + if (f.isNew) "" else "/${enc(f.id)}", f.body()) { m.back() }
            }
        },
    ) {
        Field("Name", f.name, { set(f.copy(name = it)) })
        Segments(listOf("Every route", "Chosen routes"), if (f.all) 0 else 1) { set(f.copy(all = it == 0, routes = emptyList())) }
        Heading(if (f.all) "Exceptions" else "Routes")
        val routes = panel.routes.map { routeKey(it) to "${it.name} · ${it.shown}" }
        val lost = f.routes.filter { key -> routes.none { it.first == key } }.map { it to "${it.substringAfter('/')} · Missing" }
        (routes + lost).forEach { (key, text) ->
            Check(text, key in f.routes) { set(f.copy(routes = if (it) f.routes + key else f.routes - key)) }
        }
        Heading("Each route needs one of")
        Check("Local addresses only", f.local) { set(f.copy(local = it)) }
        val names = (panel.items("middlewares").map { it.name } + panel.routes.flatMap { it.middlewares }.filter { '@' in it } + f.middlewares).distinct().sorted()
        names.forEach { name ->
            Check(name, name in f.middlewares) { set(f.copy(middlewares = if (it) f.middlewares + name else f.middlewares - name)) }
        }
        Heading("Right now")
        val list = found
        when {
            failed.isNotEmpty() -> Text(failed, color = Soft)
            !f.checkable -> Text("Choose what routes need to check them.", color = Soft)
            list == null -> Text("Checking", color = Soft)
            list.isEmpty() -> Text("Every route follows it", color = Add)
            else -> Text(count(list.size, "route breaks it", "routes break it") + ": " + list.joinToString(), color = Warn)
        }
        if (!f.isNew) Sure("Delete policy", Modifier.fillMaxWidth(), !m.busy) { m.act("DELETE", "/api/policies/${enc(f.id)}") { m.back() } }
    }
}
