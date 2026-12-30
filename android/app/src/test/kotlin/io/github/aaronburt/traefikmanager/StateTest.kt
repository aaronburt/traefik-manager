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
        val service = item("""{"kind":"http/services","name":"web","definition":{"loadBalancer":{"servers":[{"url":"http://a","weight":3}],"sticky":{"cookie":{}}}}}""")
        val lb = serviceBody(service, listOf("http://b", " ", "http://c")).getJSONObject("definition").getJSONObject("loadBalancer")
        assertEquals(2, lb.getJSONArray("servers").length())
        assertEquals(3, lb.getJSONArray("servers").getJSONObject(0).getInt("weight"))
        assertEquals("http://b", lb.getJSONArray("servers").getJSONObject(0).getString("url"))
        assertTrue(lb.has("sticky"))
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
