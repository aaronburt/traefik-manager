package io.github.aaronburt.traefikmanager

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.text.format.DateFormat
import android.widget.RemoteViews
import androidx.work.*
import org.json.JSONObject
import org.unifiedpush.android.connector.FailedReason
import org.unifiedpush.android.connector.PushService
import org.unifiedpush.android.connector.UnifiedPush
import org.unifiedpush.android.connector.data.PushEndpoint
import org.unifiedpush.android.connector.data.PushMessage
import java.util.Date
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

const val ONLINE = "online"
private const val AGAIN = 30_000L
private const val CHANNEL = "alerts"
private const val MUTE_MINUTES = 60

object Notices {
    fun show(context: Context, key: String, title: String, text: String, level: String) {
        if (Store(context).muted(key)) return
        if (context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED &&
            android.os.Build.VERSION.SDK_INT >= 33
        ) return
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "Alerts", NotificationManager.IMPORTANCE_HIGH))
        val open = PendingIntent.getActivity(
            context, key.hashCode(),
            Intent(context, MainActivity::class.java).setData(Uri.parse("traefikmanager://open?key=" + enc(key))),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val builder = android.app.Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_notice)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(android.app.Notification.BigTextStyle().bigText(text))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setVisibility(android.app.Notification.VISIBILITY_PRIVATE)
            .setColor(if (level == "bad") 0xffff938a.toInt() else 0xff7cb3ff.toInt())
        if (level != "ok") {
            val mute = PendingIntent.getBroadcast(
                context, key.hashCode(),
                Intent(context, MuteReceiver::class.java).setData(Uri.parse("traefikmanager://mute?key=" + enc(key))),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            builder.addAction(android.app.Notification.Action.Builder(null, "Mute 1 hour", mute).build())
        }
        manager.notify(key, 0, builder.build())
    }

    private fun watch(context: Context, store: Store, work: WorkManager) {
        if (!store.signedIn || !store.watch) {
            work.cancelUniqueWork(ONLINE)
            context.getSystemService(NotificationManager::class.java).cancel(ONLINE, 0)
            return
        }
        val request = PeriodicWorkRequestBuilder<OnlineWorker>(store.watchMinutes.toLong(), TimeUnit.MINUTES)
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .build()
        work.enqueueUniquePeriodicWork(ONLINE, ExistingPeriodicWorkPolicy.UPDATE, request)
    }

    fun schedule(context: Context) {
        val store = Store(context)
        val work = WorkManager.getInstance(context)
        watch(context, store, work)
        val widgets = AppWidgetManager.getInstance(context).getAppWidgetIds(ComponentName(context, StatusWidget::class.java))
        if (!store.signedIn || (widgets.isEmpty() && (!store.notify || store.pushing))) {
            work.cancelUniqueWork("poll")
            return
        }
        val request = PeriodicWorkRequestBuilder<PollWorker>(15, TimeUnit.MINUTES)
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .build()
        work.enqueueUniquePeriodicWork("poll", ExistingPeriodicWorkPolicy.UPDATE, request)
    }

    fun refresh(context: Context) {
        WorkManager.getInstance(context).enqueue(OneTimeWorkRequestBuilder<PollWorker>().build())
    }
}

class MuteReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val key = intent.data?.getQueryParameter("key") ?: return
        val store = Store(context)
        store.mute(key, System.currentTimeMillis() + MUTE_MINUTES * 60_000L)
        context.getSystemService(NotificationManager::class.java).cancel(key, 0)
        if (!store.pushing) return
        val pending = goAsync()
        thread {
            runCatching { store.api().request("POST", "/api/devices/current/mute", JSONObject().put("key", key).put("minutes", MUTE_MINUTES)) }
            pending.finish()
        }
    }
}

class Pushes : PushService() {
    override fun onNewEndpoint(endpoint: PushEndpoint, instance: String) {
        val keys = endpoint.pubKeySet ?: return
        val store = Store(this)
        if (!store.signedIn || !store.notify) return
        val context = applicationContext
        thread {
            val ok = runCatching {
                store.api().request("PUT", "/api/devices/current/push", JSONObject().put("url", endpoint.url).put("p256dh", keys.pubKey).put("auth", keys.auth))
            }.isSuccess
            store.pushing = ok
            Notices.schedule(context)
        }
    }

    override fun onMessage(message: PushMessage, instance: String) {
        if (!message.decrypted) return
        val o = runCatching { JSONObject(String(message.content)) }.getOrNull() ?: return
        val level = when {
            o.optString("status") == "resolved" -> "ok"
            o.optString("severity") == "critical" -> "bad"
            else -> "warn"
        }
        Notices.show(this, o.optString("key"), o.optString("title"), o.optString("message"), level)
        Notices.refresh(this)
    }

    override fun onRegistrationFailed(reason: FailedReason, instance: String) = fallBack()

    override fun onUnregistered(instance: String) = fallBack()

    private fun fallBack() {
        Store(this).pushing = false
        Notices.schedule(this)
    }
}

fun alertKey(note: JSONObject): String {
    val (proto, what) = note.optString("kind").let { it.substringBefore('/') to it.substringAfter('/', "") }
    return when (what) {
        "routers" -> "route|$proto|${note.optString("name")}"
        "services" -> "service|$proto|${note.optString("name")}"
        else -> "note|${note.optString("title")}"
    }
}

class PollWorker(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        val store = Store(applicationContext)
        if (!store.signedIn) return Result.success()
        val panel = try {
            Panel(store.api().obj("GET", "/api/state", background = true))
        } catch (e: ApiError) {
            StatusWidget.draw(applicationContext, null)
            return Result.success()
        }
        StatusWidget.draw(applicationContext, panel)
        if (store.notify && !store.pushing) {
            val now = panel.notifications.associateBy(::alertKey)
            val before = store.seen
            if (before != null) {
                now.filterKeys { it !in before }.forEach { (key, n) ->
                    Notices.show(applicationContext, key, n.optString("title"), n.optString("text"), n.optString("level"))
                }
            }
            store.seen = now.keys
        }
        return Result.success()
    }
}

fun answers(api: Api): Boolean = try {
    api.request("GET", "/healthz", background = true)
    true
} catch (e: ApiError) {
    e.status == 401 || e.status == 403
}

fun twice(again: Long, ask: () -> Boolean): Boolean {
    if (ask()) return true
    Thread.sleep(again)
    return ask()
}

fun check(context: Context, again: Long = AGAIN) {
    val store = Store(context)
    if (!store.signedIn || !store.watch) return
    val api = Api(store.server)
    val up = twice(again) { answers(api) }
    if (up == !store.missed) return
    store.missed = !up
    val host = store.server.substringAfter("://")
    if (up) Notices.show(context, ONLINE, "Traefik Manager is back", "$host answers again.", "ok")
    else Notices.show(context, ONLINE, "Traefik Manager can't be reached", "$host did not answer twice in a row.", "bad")
}

class OnlineWorker(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        check(applicationContext)
        return Result.success()
    }
}

class StatusWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        draw(context, null)
        Notices.schedule(context)
        Notices.refresh(context)
    }

    companion object {
        fun draw(context: Context, panel: Panel?) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, StatusWidget::class.java))
            if (ids.isEmpty()) return
            val views = RemoteViews(context.packageName, R.layout.widget)
            var requests = "–"
            var errors = "–"
            val status: String
            var colour = 0xffa9b0b8.toInt()
            if (panel == null) {
                status = if (Store(context).signedIn) "Not reachable" else "Signed out"
            } else {
                if (panel.counting) {
                    requests = short(panel.series(1).sumOf { maxOf(0, it) })
                    errors = share(panel.errorShare(1))
                }
                val n = panel.attention.size
                val time = DateFormat.getTimeFormat(context).format(Date())
                status = when (n) {
                    0 -> "All routes working · $time"
                    1 -> "1 route needs attention · $time"
                    else -> "$n routes need attention · $time"
                }
                if (n > 0) colour = 0xffe3b95c.toInt()
            }
            views.setTextViewText(R.id.requests, requests)
            views.setTextViewText(R.id.errors, errors)
            views.setTextViewText(R.id.status, status)
            views.setTextColor(R.id.status, colour)
            views.setOnClickPendingIntent(
                R.id.widget,
                PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE),
            )
            manager.updateAppWidget(ids, views)
        }
    }
}

fun unregisterPush(context: Context) {
    runCatching { UnifiedPush.unregister(context) }
}
