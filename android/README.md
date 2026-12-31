# Traefik Manager for Android

A native app for your own Traefik Manager, for Android 9 and later. It needs a
server release that has **Settings, Phones**.

## Install

Download the APK from the newest **Android app** entry on the
[releases page](https://github.com/aaronburt/traefik-manager/releases) on your
phone, and allow the install. For updates, add this repository to
[Obtainium](https://github.com/ImranR98/Obtainium), with the filter
`android-v`.

Then either type your server's address and sign in as usual, or open
**Settings, Phones** on the web panel, press **Add phone** and scan the code.

## Signing in

The phone gets its own key, kept encrypted on the phone and left out of
backups. It works until you remove the phone under **Settings, Phones**, or it
goes unused for 90 days. The app asks for your fingerprint or screen lock when
you open it, and before it applies a change.

## Notifications

Instant alerts use [UnifiedPush](https://unifiedpush.org): install the
[ntfy](https://ntfy.sh) app, then turn on **Notifications** in Traefik Manager.
Messages are encrypted for your phone, and your server has to be able to reach
the ntfy server. Instant alerts are for admins.

Without ntfy, and for viewers, the app checks about every 15 minutes.

## What it does

Everything on the web panel: routes, services, middlewares, certificates and
TLS rules, logs, visitor details, sessions, phones, passkeys, people and
sign-in rules, route policies, error pages, Assist, webhooks, plugins, updates and
restarting Traefik. Turning on
request counts or visitor details and restarting Traefik ask for your
fingerprint or screen lock first.

Adding another way in (another phone, a passkey or a new password) also asks for
a code from your authenticator app.

## Passkeys in the app

Android only lets an app use a site's passkeys when the site names the app. Set
`ANDROID_APP_CERT` in the manager's environment to the SHA-256 fingerprint of
the certificate that signed your APK, and restart it. The app shows the exact
line under **More, Passkeys**. The server needs to be on https with a domain
name that your phone can reach.

## Checking the server is online

Alerts come from the manager, so they stop if it does. Turn on **Check the
server is online** under **More, This phone** and the phone asks every 15
minutes, hour or 6 hours. It is off until you turn it on. A check that fails is
tried again 30 seconds later before you are told. Android may delay a check
while the phone is asleep, and a server you can only reach at home counts as
offline when you are away.

## Releasing

A change under `android/` merged into `main` publishes a signed APK as
`android-v1.N`. It does not release the server. That needs a signing key, made
once and kept somewhere safe, because a phone only takes an update signed with
the same key:

```sh
keytool -genkeypair -keystore release.jks -alias traefik-manager -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 release.jks | gh secret set ANDROID_KEYSTORE_BASE64
gh secret set ANDROID_KEYSTORE_PASSWORD
```

Until both secrets exist, each pull request still has a debug APK among its
workflow's artifacts.

## Working on it

```sh
cd android
./gradlew testDebugUnitTest assembleDebug
./gradlew testDebugUnitTest --rerun -Proborazzi.test.record=true  # screenshots, in app/build/screens
```

`LiveTest` signs in to a running manager, edits and applies, when `TM_LIVE_URL`
is set and `TM_LIVE_SECRET` names a file holding the TOTP secret of
`sam@example.com`, whose password is `correct horse battery`.
