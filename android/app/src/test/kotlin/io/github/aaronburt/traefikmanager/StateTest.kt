package io.github.aaronburt.traefikmanager

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class StateTest {
    private fun item(json: String) = Item(JSONObject(json))

    @Test
    fun patchesAddReplaceAndRemove() {
        val state = JSONObject("""{"changes":[],"draft":{"http/routers":[{"name":"a","v":1},{"name":"c","v":1}],"tcp/routers":[]}}""")
        val next = merge(state, JSONObject("""{"set":{"changes":[1]},"items":{"draft":{"http/routers":{"set":[{"name":"b","v":2},{"name":"c","v":3}],"remove":["a"]}}}}"""))
        assertEquals(listOf("b" to 2, "c" to 3), next.getJSONObject("draft").getJSONArray("http/routers").objects().map { it.getString("name") to it.getInt("v") })
        assertEquals(1, next.getJSONArray("changes").length())
        assertEquals(2, state.getJSONObject("draft").getJSONArray("http/routers").length())
    }

    @Test
    fun editingARouteKeepsWhatTheFormDoesNotShow() {
        val route = item(
            """{"kind":"http/routers","name":"a","addresses":[{"host":"a.test","match":"all","path":""}],"definition":{"rule":"Host(`a.test`)",
            "service":"web@file","middlewares":["auth@file","gzip"],"priority":5,"observability":{"accessLogs":false},"tls":{"certResolver":"le","options":"modern"}}}""",
        )
        val body = RouteForm.of(route).copy(middlewares = listOf("auth", "new"), https = "file").body()
        val d = body.getJSONObject("definition")
        assertEquals("""["auth@file","new"]""", d.getJSONArray("middlewares").toString())
        assertEquals("web@file", d.getString("service"))
        assertEquals(5, d.getInt("priority"))
        assertTrue(d.has("observability"))
        assertEquals("""{"options":"modern"}""", d.getJSONObject("tls").toString())
        assertFalse(d.has("rule"))
        assertEquals("a.test", body.getJSONArray("addresses").getJSONObject(0).getString("host"))
    }

    @Test
    fun aHandWrittenRuleStaysText() {
        val route = item("""{"kind":"http/routers","name":"a","definition":{"rule":"Host(`a.test`) && Method(`GET`)","service":"web"}}""")
        val body = RouteForm.of(route).body()
        assertEquals("Host(`a.test`) && Method(`GET`)", body.getJSONObject("definition").getString("rule"))
        assertFalse(body.has("addresses"))
    }

    @Test
    fun editingServersKeepsTheirOtherSettings() {
        val service = item("""{"kind":"http/services","name":"web","definition":{"loadBalancer":{"servers":[{"url":"http://a","weight":3}],"sticky":{"cookie":{"name":"s"}},"passHostHeader":false}}}""")
        val body = ServiceForm.of(service).copy(servers = listOf("http://b", "http://c")).body()
        val lb = body.getJSONObject("definition").getJSONObject("loadBalancer")
        assertEquals(2, lb.getJSONArray("servers").length())
        assertEquals(3, lb.getJSONArray("servers").getJSONObject(0).getInt("weight"))
        assertEquals("http://b", lb.getJSONArray("servers").getJSONObject(0).getString("url"))
        assertEquals("s", lb.getJSONObject("sticky").getJSONObject("cookie").getString("name"))
        assertEquals("passHostHeader: false", body.getString("extra"))
        assertEquals("", ServiceForm.of(service).problem())
        assertNotEquals("", ServiceForm("", "http", true, listOf("a:80")).problem())
    }

    @Test
    fun aServiceOfAnotherShapeIsEditedAsText() {
        val form = ServiceForm.of(item("""{"kind":"http/services","name":"split","definition":{"weighted":{"services":[{"name":"a","weight":1}]}}}"""))
        assertEquals("weighted:\n  services:\n    - name: a\n      weight: 1", form.body().getString("yaml"))
    }

    @Test
    fun middlewareFormsKeepExtraSettings() {
        val limit = item("""{"kind":"http/middlewares","name":"limit","definition":{"rateLimit":{"average":10,"burst":5,"period":"1m"}}}""")
        val form = MiddlewareForm.of(limit)
        assertEquals("10", form.values["average"])
        assertEquals("period: \"1m\"", form.extra)
        assertEquals(setOf("rateLimit:", "  average: 10", "  burst: 5", "  period: \"1m\""), form.code().split('\n').toSet())
        assertTrue(form.code().startsWith("rateLimit:\n"))
        assertNotEquals("", MiddlewareForm("", "http", true, "ipAllowList", mapOf("sourceRange" to "home")).problem())
        assertEquals("compress: {}", MiddlewareForm("", "http", true, "compress").code())
    }

    @Test
    fun tlsRulesKeepExtraSettings() {
        val form = TlsForm.of(item("""{"kind":"tls/options","name":"modern","definition":{"minVersion":"VersionTLS13","sniStrict":true,"cipherSuites":["A"]}}"""))
        assertTrue(form.sni)
        assertEquals("cipherSuites:\n  - A", form.body().getString("extra"))
        assertEquals("VersionTLS13", form.body().getJSONObject("definition").getString("minVersion"))
    }

    @Test
    fun routesCarryEntryPointsPriorityAndTlsRules() {
        val route = item("""{"kind":"http/routers","name":"a","addresses":[{"host":"a.test"}],"definition":{"service":"web","entryPoints":["web"],"priority":5,"tls":{"options":"modern@file"}}}""")
        val form = RouteForm.of(route)
        assertEquals(listOf("web"), form.ports)
        assertEquals("modern", form.options)
        assertEquals("modern@file", form.body().getJSONObject("definition").getJSONObject("tls").getString("options"))
        val changed = form.copy(ports = emptyList(), priority = "", options = "default").body().getJSONObject("definition")
        assertFalse(changed.has("entryPoints"))
        assertFalse(changed.has("priority"))
        assertFalse(changed.getJSONObject("tls").has("options"))
    }

    @Test
    fun aNewRouteStartsOnTheSecurePort() {
        val panel = Panel(JSONObject("""{"overview":{"entryPoints":[{"name":"web","port":80},{"name":"websecure","port":443}],"resolvers":[{"name":"le","challenge":"dns"}]}}"""))
        assertEquals(listOf("websecure"), panel.newRoute().ports)
        assertEquals("r:le", panel.newRoute().https)
        assertEquals("(Host(`a.test`) && PathPrefix(`/x`)) || Host(`b.test`)", ruleFor(listOf(Address("a.test", "prefix", "/x"), Address("b.test")), "http"))
    }

    @Test
    fun routeConditionsAreReadWrittenAndShown() {
        val route = item(
            """{"kind":"http/routers","name":"a","matches":[{"host":"*","match":"all","path":"","also":[{"type":"Method","values":["GET","POST"]},
            {"type":"Header","not":true,"key":"X-A","values":["1"]}]}],"definition":{"service":"web","rule":"x"}}""",
        )
        val form = RouteForm.of(route)
        assertNull(form.rule)
        assertEquals("Method is GET or POST, Header X-A is not 1", route.addresses[0].shown("http"))
        assertEquals("(Method(`GET`) || Method(`POST`)) && !Header(`X-A`, `1`)", ruleFor(form.addresses, "http"))
        val sent = form.body().getJSONArray("addresses").getJSONObject(0).getJSONArray("also")
        assertEquals("X-A", sent.getJSONObject(1).getString("key"))
        assertTrue(sent.getJSONObject(1).getBoolean("not"))
    }

    @Test
    fun errorPageMiddlewaresKeepTheirPage() {
        val pages = item("""{"kind":"http/middlewares","name":"oops","definition":{"errors":{"status":["500-599"],"service":"panel@file","query":"/error-pages/oops-0a1b2c3d/{status}"}}}""")
        val form = MiddlewareForm.of(pages)
        assertEquals("oops-0a1b2c3d", form.page)
        assertEquals("500-599", form.values["status"])
        val d = form.body().getJSONObject("definition").getJSONObject("errors")
        assertEquals("panel@file", d.getString("service"))
        assertEquals("/error-pages/oops-0a1b2c3d/{status}", d.getString("query"))
        assertNotEquals("", form.copy(values = mapOf("status" to "abc")).problem())
        val elsewhere = item("""{"kind":"http/middlewares","name":"x","definition":{"errors":{"status":["500"],"service":"s","query":"/{status}.html"}}}""")
        assertEquals("yaml", MiddlewareForm.of(elsewhere).type)
        assertEquals("<b>404 Not Found</b>", previewPage("<b>{{status}} {{message}}</b>", "404, 500"))
    }

    @Test
    fun policiesNeedSomethingToAskFor() {
        assertNotEquals("", PolicyForm(name = "a").problem())
        assertNotEquals("", PolicyForm(name = "a", all = false, local = true).problem())
        assertEquals("", PolicyForm(name = "a", middlewares = listOf("auth")).problem())
        assertEquals("Every route except b", PolicyForm(name = "a", routes = listOf("http/b"), local = true).applies())
    }

    @Test
    fun visitorsGroupByApp() {
        val rows = listOf("""{"agent":"curl/8.1","n":2,"errors":1}""", """{"agent":"curl/7.0","n":3}""", """{"agent":"Wget/1","n":1}""").map { JSONObject(it) }
        assertEquals(listOf(Triple("curl", 5, 1), Triple("Wget", 1, 0)), byApp(rows))
    }

    @Test
    fun theOnlineCheckAsksTwiceBeforeGivingUp() {
        var asked = 0
        assertTrue(twice(0) { ++asked == 2 })
        assertEquals(2, asked)
        asked = 0
        assertFalse(twice(0) { asked++; false })
        assertEquals(2, asked)
        asked = 0
        assertTrue(twice(0) { asked++; true })
        assertEquals(1, asked)
    }

    @Test
    fun diffMarksOnlyWhatChanged() {
        val lines = diff("a: 1\nb: 2\nc: 3", "a: 1\nb: 9\nc: 3")
        assertEquals(listOf(' ', '-', '+', ' '), lines.map { it.mark })
        assertEquals(listOf('+'), diff("", "a: 1").map { it.mark })
    }

    @Test
    fun addressesGetHttps() {
        assertEquals("https://panel.example.com", normaliseServer(" panel.example.com/ "))
        assertEquals("http://10.0.0.2:9000", normaliseServer("http://10.0.0.2:9000"))
    }
}
