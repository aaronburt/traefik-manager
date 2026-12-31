package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.layout.*
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onRoot
import androidx.test.core.app.ApplicationProvider
import com.github.takahirom.roborazzi.captureRoboImage
import org.json.JSONObject
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h844dp-xhdpi", application = android.app.Application::class)
class ScreensTest {
    @get:Rule
    val compose = createComposeRule()

    private fun resource(name: String) = JSONObject(javaClass.classLoader!!.getResource(name)!!.readText())
    private val panel = Panel(resource("state.json"))
    private val shop = panel.find("routers", "http", "shop")!!
    private val api = panel.find("routers", "http", "api")!!

    private fun shot(name: String, content: @Composable () -> Unit) {
        compose.setContent { AppTheme { Surface(Modifier.fillMaxSize()) { content() } } }
        compose.onRoot().captureRoboImage("build/screens/$name.png")
    }

    @Test fun connect() = shot("1-connect") {
        ConnectScreen("https://traefik.example.com", {}, "sam@example.com", {}, "password", {}, "", {}, false, false, "", {}, {}, {})
    }

    @Test fun lock() = shot("2-lock") { LockScreen("https://traefik.example.com", {}, {}) }
    @Test fun overview() = shot("3-overview") { OverviewScreen(panel, 0, {}, {}) }
    @Test fun routes() = shot("4-routes") { RoutesScreen(panel, "", {}, 0, {}, {}) }
    @Test fun route() = shot("5-route") { RouteScreen(model().also { it.visits = resource("visits.json") }, panel, shop, Screen.Route("http", "shop"), {}, {}, {}, {}) }
    @Test fun edit() = shot("6-edit") { EditScreen(panel, RouteForm.of(api), {}, "", {}, false, "", false, {}, {}, {}) }

    @Test fun review() {
        val json = resource("state.json")
        json.getJSONArray("changes").put(
            JSONObject().put("kind", "http/routers").put("name", "shop").put("action", "edited").put("by", "Sam")
                .put("beforeYaml", "rule: Host(`shop.localhost`)\nmiddlewares:\n  - compress\nservice: shop\n")
                .put("afterYaml", "rule: Host(`shop.localhost`)\nmiddlewares:\n  - compress\n  - rate-limit\nservice: shop\n"),
        )
        shot("7-review") { ReviewScreen(Panel(json), false, "", "Apply with fingerprint", {}, {}, {}, {}) }
    }

    @Test fun alerts() = shot("8-alerts") { AlertsScreen(panel, {}, {}) }
    private fun model() = Model(ApplicationProvider.getApplicationContext()).also { it.server = "https://traefik.example.com" }

    @Test fun settings() = shot("9-settings") { SettingsScreen(model(), "Sam", true, {}, true, true, {}, "Instant.", true, {}, {}) }
    @Test fun more() = shot("10-more") { MoreScreen(model(), panel) }
    @Test fun services() = shot("11-services") { ServicesScreen(model(), panel) }
    @Test fun middlewares() = shot("12-middlewares") { MiddlewaresScreen(model(), panel) }
    @Test fun certificates() = shot("13-certificates") { CertificatesScreen(model(), panel) }

    @Test fun service() {
        val s = panel.find("services", "http", "api")!!
        shot("14-service") { ServiceEditScreen(model(), panel, Screen.ServiceEdit(ServiceForm.of(s), s)) }
    }

    @Test fun middleware() = shot("15-middleware") { MiddlewareEditScreen(model(), panel, Screen.MiddlewareEdit(MiddlewareForm("", "http", true, "basicAuth"), null)) }

    @Test fun errorPage() = shot("16-error-page") {
        MiddlewareEditScreen(model(), panel, Screen.MiddlewareEdit(MiddlewareForm("", "http", true, "errors", mapOf("status" to "500-599"), html = PAGE_HTML), null))
    }

    @Test fun policy() = shot("17-policy") { PolicyScreen(model(), panel, Screen.Policy(PolicyForm(name = "Sign-in required", local = true))) }

    @Test fun assist() = shot("19-assist") {
        Page("Assist", model()) { AssistForm(model(), JSONObject("""{"on":true,"provider":"openai","address":"https://ai.example.com/v1","model":"small","hasKey":true}""")) }
    }
    @Test fun conditions() {
        val form = RouteForm.new().copy(addresses = listOf(Address("a.test", also = listOf(Condition("Header", true, "X-A", "1")))), service = "shop")
        shot("18-conditions") { EditScreen(panel, form, {}, "x", {}, false, "", false, {}, {}, {}) }
    }
}
