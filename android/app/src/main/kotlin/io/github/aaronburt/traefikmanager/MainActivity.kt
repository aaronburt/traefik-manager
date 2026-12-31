package io.github.aaronburt.traefikmanager

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_WEAK
import androidx.biometric.BiometricManager.Authenticators.DEVICE_CREDENTIAL
import androidx.biometric.BiometricPrompt
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.credentials.CreatePublicKeyCredentialRequest
import androidx.credentials.CreatePublicKeyCredentialResponse
import androidx.credentials.CredentialManager
import androidx.credentials.GetCredentialRequest
import androidx.credentials.GetPublicKeyCredentialOption
import androidx.credentials.PublicKeyCredential
import androidx.credentials.exceptions.CreateCredentialCancellationException
import androidx.credentials.exceptions.CreateCredentialException
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.NoCredentialException
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.lifecycleScope
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.unifiedpush.android.connector.UnifiedPush
import java.time.Instant

private const val ALLOWED = BIOMETRIC_WEAK or DEVICE_CREDENTIAL
private const val GRACE = 30_000L

class MainActivity : FragmentActivity() {
    private val model get() = (application as App).model

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (savedInstanceState == null) handle(intent)
        contrasted(model.contrast)
        model.guard = { title, work -> if (model.lockOn && canLock()) authenticate(title, work) else work() }
        setContent {
            AppTheme(model.zoom) {
                Surface(Modifier.fillMaxSize()) {
                    Box(Modifier.safeDrawingPadding()) { Root() }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    private fun handle(intent: Intent?) {
        val data = intent?.data ?: return
        when (data.host) {
            "pair" -> offerPairing(data)
            "open" -> if (model.signedIn) data.getQueryParameter("key")?.let { model.openAlert(it) }
        }
    }

    private fun offerPairing(data: Uri) {
        val server = normaliseServer(data.getQueryParameter("server").orEmpty())
        val code = data.getQueryParameter("code").orEmpty()
        if (model.signedIn || code.isEmpty() || !(server.startsWith("https://") || server.startsWith("http://"))) return
        model.pairing = server to code
    }

    override fun onStart() {
        super.onStart()
        if (model.signedIn && model.lockOn && canLock() && model.left > 0 && SystemClock.elapsedRealtime() - model.left > GRACE) model.locked = true
        if (!canLock()) model.locked = false
        model.start()
        if (model.locked) unlock()
    }

    override fun onStop() {
        super.onStop()
        if (!isChangingConfigurations) {
            model.left = SystemClock.elapsedRealtime()
            model.stop()
            Notices.schedule(this)
        }
    }

    private fun canLock() = BiometricManager.from(this).canAuthenticate(ALLOWED) == BiometricManager.BIOMETRIC_SUCCESS

    private fun authenticate(title: String, done: () -> Unit) {
        val prompt = BiometricPrompt(this, mainExecutor, object : BiometricPrompt.AuthenticationCallback() {
            override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) = done()
        })
        prompt.authenticate(BiometricPrompt.PromptInfo.Builder().setTitle(title).setAllowedAuthenticators(ALLOWED).build())
    }

    private fun unlock() = authenticate("Unlock Traefik Manager") { model.locked = false }

    @Composable
    private fun Root() {
        val m = model
        val pairing = m.pairing
        when {
            !m.signedIn && pairing != null -> PairScreen(pairing.first, m.busy, m.error, { m.claim(pairing.first, pairing.second) }) {
                m.pairing = null
                m.error = ""
            }
            !m.signedIn && m.setup != null -> {
                BackHandler { m.setup = null; m.error = "" }
                SetupAccountScreen(m) { m.setup = null; m.error = "" }
            }
            !m.signedIn -> Connect()
            m.locked -> LockScreen(m.server, ::unlock, m::signOut)
            else -> Signed()
        }
    }

    @Composable
    private fun Connect() {
        val m = model
        val scan = rememberLauncherForActivityResult(ScanContract()) { result ->
            val text = result.contents ?: return@rememberLauncherForActivityResult
            val data = Uri.parse(text)
            if (data.scheme == "traefikmanager" && data.host == "pair") offerPairing(data)
            else m.error = "That is not a Traefik Manager code."
        }
        BackHandler(m.half.isNotEmpty()) { m.startAgain() }
        ConnectScreen(
            m.server, { m.server = it }, m.email, { m.email = it }, m.password, { m.password = it }, m.code, { m.code = it },
            m.half.isNotEmpty(), m.busy, m.error, m::connect,
            {
                scan.launch(
                    ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setBeepEnabled(false)
                        .setOrientationLocked(false).setPrompt("Point at the code on the web panel"),
                )
            },
            m::startAgain, ::usePasskey, m.setupLink, { m.setupLink = it }, m::startSetup,
        )
    }

    private fun credential(failed: String, work: suspend (CredentialManager) -> Unit) {
        lifecycleScope.launch {
            try {
                work(CredentialManager.create(this@MainActivity))
            } catch (e: CreateCredentialCancellationException) {
            } catch (e: GetCredentialCancellationException) {
            } catch (e: NoCredentialException) {
                model.error = "No passkey for this server on this phone."
            } catch (e: CreateCredentialException) {
                model.error = "$failed ${e.errorMessage ?: ""}".trim()
            } catch (e: GetCredentialException) {
                model.error = "$failed ${e.errorMessage ?: ""}".trim()
            }
        }
    }

    private fun usePasskey() = model.passkeyOptions { half, options ->
        credential("The passkey did not work.") { manager ->
            val got = manager.getCredential(this, GetCredentialRequest(listOf(GetPublicKeyCredentialOption(options)))).credential
            if (got is PublicKeyCredential) model.passkeySignIn(half, got.authenticationResponseJson)
        }
    }

    private fun createPasskey(options: String, done: (String) -> Unit) {
        credential("The passkey was not created.") { manager ->
            val made = manager.createCredential(this, CreatePublicKeyCredentialRequest(options))
            if (made is CreatePublicKeyCredentialResponse) done(made.registrationResponseJson)
        }
    }

    @Composable
    private fun Signed() {
        val m = model
        val panel = m.panel
        if (panel == null) {
            Column(Modifier.fillMaxSize().padding(24.dp), Arrangement.Center, Alignment.CenterHorizontally) {
                if (m.connected) CircularProgressIndicator() else Text("The panel can't be reached. Trying again.")
                Spacer(Modifier.height(24.dp))
                TextButton(m::signOut) { Text("Sign out") }
            }
            return
        }
        BackHandler(m.stack.isNotEmpty() || m.tab != 0) { if (m.stack.isNotEmpty()) m.back() else m.tab = 0 }
        Column(Modifier.fillMaxSize()) {
            if (!m.connected) Text("Reconnecting. What you see may be out of date.", Modifier.fillMaxWidth().background(WarnBg).padding(12.dp), color = Warn)
            Confirm(panel)
            Box(Modifier.weight(1f)) {
                val top = m.stack.lastOrNull()
                if (top == null) Tabs(panel) else Pushed(panel, top)
            }
            if (m.stack.isEmpty()) Bar(panel)
        }
    }

    @Composable
    private fun Confirm(panel: Panel) {
        val last = panel.lastApplied ?: return
        val by = last.optString("confirmBy").takeIf { it.isNotEmpty() && panel.isAdmin } ?: return
        val until = remember(by) { runCatching { Instant.parse(by).toEpochMilli() }.getOrDefault(0L) }
        var left by remember(by) { mutableStateOf(60L) }
        LaunchedEffect(by) {
            while (true) {
                left = (until - System.currentTimeMillis()) / 1000
                if (left <= 0) break
                delay(500)
            }
        }
        if (left <= 0) return
        val id = last.getString("id")
        Column(Modifier.fillMaxWidth().background(WarnBg).padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("Keep this change? It is undone in $left s.", color = Warn, fontWeight = FontWeight.Bold)
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Secondary("Undo now", Modifier.weight(1f), !model.busy) { model.settle(id, false) }
                Primary("Keep", Modifier.weight(1f), !model.busy) { model.settle(id, true) }
            }
        }
    }

    @Composable
    private fun Bar(panel: Panel) {
        val m = model
        NavigationBar {
            listOf("Overview" to Icons.home, "Routes" to Icons.routes, "Alerts" to Icons.bell, "More" to Icons.more).forEachIndexed { i, (label, icon) ->
                NavigationBarItem(
                    m.tab == i, { m.tab = i; m.error = "" },
                    {
                        if (i == 2 && (panel.notifications.isNotEmpty() || panel.changes.isNotEmpty())) BadgedBox({ Badge(containerColor = Key) }) { Icon(icon, null) }
                        else Icon(icon, null)
                    },
                    label = { Text(label, fontSize = 12.sp) },
                )
            }
        }
    }

    @Composable
    private fun Tabs(panel: Panel) {
        val m = model
        val route = { r: Item -> m.open(Screen.Route(r.proto, r.name)) }
        when (m.tab) {
            0 -> OverviewScreen(panel, m.period, { m.period = it }, route) { m.open(Screen.Setup(false)) }
            1 -> RoutesScreen(panel, m.query, { m.query = it }, m.period, route, { m.open(Screen.Edit(null, panel.newRoute())) }, { m.period = it })
            2 -> AlertsScreen(panel, m::openNote) { m.open(Screen.Review) }
            else -> MoreScreen(m, panel)
        }
    }

    @Composable
    private fun PhoneSettings(panel: Panel) {
        val m = model
        val context = LocalContext.current
        val instant = m.notifyOn && m.store.pushing
        val delivery = when {
            !panel.isAdmin -> "Checked about every 15 minutes."
            instant -> "Instant."
            UnifiedPush.getDistributors(context).isEmpty() -> "Checked about every 15 minutes. Install the ntfy app for instant alerts."
            m.notifyOn -> "Checked about every 15 minutes."
            else -> "Instant, through the ntfy app."
        }
        fun turnOn() {
            m.notifyOn = true
            m.store.notify = true
            m.store.seen = panel.notifications.map(::alertKey).toSet()
            if (panel.isAdmin) UnifiedPush.tryUseCurrentOrDefaultDistributor(this) { found -> if (found) UnifiedPush.register(this) }
            Notices.schedule(this)
        }
        val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { if (it) turnOn() }
        val online = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
            if (it) m.watching(true) else m.error = "Allow notifications first, so the app can tell you."
        }
        SettingsScreen(
            m, panel.name,
            m.lockOn, { on -> authenticate(if (on) "Turn the lock on" else "Turn the lock off") { m.lockOn = on; m.store.lock = on } }, canLock(),
            m.notifyOn,
            { on ->
                if (!on) {
                    m.notifyOn = false
                    m.store.notify = false
                    if (m.store.pushing) {
                        val api = m.store.api()
                        Thread { runCatching { api.request("DELETE", "/api/devices/current/push") } }.start()
                    }
                    m.store.pushing = false
                    unregisterPush(this)
                    Notices.schedule(this)
                } else if (Build.VERSION.SDK_INT >= 33) {
                    permission.launch(Manifest.permission.POST_NOTIFICATIONS)
                } else {
                    turnOn()
                }
            },
            delivery, m.watchOn,
            { on ->
                if (on && Build.VERSION.SDK_INT >= 33) online.launch(Manifest.permission.POST_NOTIFICATIONS)
                else m.watching(on)
            },
            { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(m.server))) },
        )
    }

    @Composable
    private fun Pushed(panel: Panel, screen: Screen) {
        val m = model
        when (screen) {
            is Screen.Route -> {
                val route = panel.find("routers", screen.proto, screen.name) ?: return Gone(screen.name)
                if (panel.isAdmin && route.proto == "http") LaunchedEffect(route.name, m.visitPeriod, screen.domain) { m.loadVisits(route.name, screen.domain) }
                RouteScreen(
                    m, panel, route, screen,
                    { m.open(Screen.Edit(route, RouteForm.of(route))) },
                    { m.open(Screen.Yaml(route.kind, route.name, route.yaml, route.readOnly)) },
                    m::openService, m::openMiddleware,
                )
            }
            is Screen.Edit -> EditScreen(
                panel, screen.form, { screen.form = it; screen.sure = false }, screen.newName, { screen.newName = it },
                m.busy, m.error, screen.sure, m::back, { m.saveRoute(screen) }, { m.deleteRoute(screen) },
            )
            is Screen.Yaml -> YamlScreen(screen.name, screen.text, { screen.text = it }, screen.readOnly, m.busy, m.error, m::back) { m.saveYaml(screen) }
            is Screen.ServiceEdit -> ServiceEditScreen(m, panel, screen)
            is Screen.MiddlewareEdit -> MiddlewareEditScreen(m, panel, screen)
            is Screen.Upload -> UploadScreen(m, screen)
            is Screen.Tls -> TlsScreen(m, screen)
            is Screen.Policy -> PolicyScreen(m, panel, screen)
            is Screen.Plugin -> PluginScreen(m, screen.id)
            is Screen.Setup -> SetupScreen(m, screen.visits)
            is Screen.Section -> when (screen.id) {
                "services" -> ServicesScreen(m, panel)
                "middlewares" -> MiddlewaresScreen(m, panel)
                "certificates" -> CertificatesScreen(m, panel)
                "logs" -> LogsScreen(m)
                "sessions" -> SessionsScreen(m)
                "phones" -> PhonesScreen(m)
                "passkeys" -> PasskeysScreen(m, ::createPasskey)
                "policies" -> PoliciesScreen(m, panel)
                "people" -> PeopleScreen(m)
                "failed" -> FailedScreen(m)
                "alerts" -> WebhooksScreen(m)
                "plugins" -> PluginsScreen(m)
                "assist" -> AssistScreen(m)
                "updates" -> UpdatesScreen(m, panel)
                "restart" -> RestartScreen(m, panel)
                else -> PhoneSettings(panel)
            }
            Screen.Review -> {
                val lock = m.lockOn && canLock()
                ReviewScreen(
                    panel, m.busy, m.error, if (lock) "Apply with fingerprint" else "Apply", m::back, m::discard,
                    { if (lock) authenticate("Apply changes") { m.apply() } else m.apply() },
                    { m.settle(it, false) },
                )
            }
        }
    }

    @Composable
    private fun Gone(name: String) {
        Column {
            Header(name, model::back)
            Text("It is no longer there.", Modifier.padding(16.dp), color = Soft)
        }
    }
}
