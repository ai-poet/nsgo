package dev.oneo.nsgo;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import android.util.Log;

/**
 * The foreground service that keeps the app's process while an overlay over other apps shows (Overlays), of the specialUse type, with an ongoing notification titled with the app's name that brings the app back. nsgo build declares it, with FOREGROUND_SERVICE and FOREGROUND_SERVICE_SPECIAL_USE, only for an app whose android.permissions list SYSTEM_ALERT_WINDOW. Without the notification permission it runs all the same, its notification only in the system's list of running apps. Its callbacks run on the main thread, as Overlays does.
 */
public final class OverlayService extends Service {
    private static final String TAG = "nsgo";
    private static final String CHANNEL = "nsgo.overlay";
    private static final int NOTIFICATION = 0x6e6f76;

    /** Optional embedded-host notification controls. Set on the main thread. */
    public static java.util.function.Consumer<Notification.Builder> customize;
    private static Overlays owner;
    private static OverlayService running;
    private static final java.util.HashSet<Integer> pending = new java.util.HashSet<>();
    private static int desired;
    private int answered;
    private boolean asked;

    static void request(Overlays source, int epoch) {
        owner = source;
        desired = epoch;
        pending.add(epoch);
    }

    static void rejected(int epoch) {
        pending.remove(epoch);
        if (desired == epoch) release(owner);
    }

    static void release(Overlays source) {
        if (source != owner) return;
        desired = 0;
        owner = null;
        if (running != null) running.stopIfIdle();
    }

    private void stopIfIdle() {
        if (desired == 0 && pending.isEmpty() && stopSelfResult(answered)) {
            asked = true;
            if (running == this) running = null;
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (startId <= answered) return START_NOT_STICKY;
        answered = startId;
        int epoch = intent == null ? 0 : intent.getIntExtra("epoch", 0);
        running = this;
        asked = false;
        try {
            if (Build.VERSION.SDK_INT >= 34) {
                startForeground(NOTIFICATION, notification(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
            } else {
                startForeground(NOTIFICATION, notification());
            }
        } catch (RuntimeException e) {
            // ForegroundServiceStartNotAllowedException, or a permission the manifest lacks.
            Log.w(TAG, "the overlay's service cannot go into the foreground", e);
            if (epoch == desired && owner != null) owner.serviceEnded(true);
        } finally {
            pending.remove(epoch);
            stopIfIdle();
        }
        return START_NOT_STICKY;
    }

    @Override
    public void onDestroy() {
        super.onDestroy();
        if (running != this) return;
        running = null;
        if (!asked && owner != null && !pending.contains(desired)) owner.serviceEnded(false);
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    /** The ongoing notification: the app's name and icon, in a quiet channel named after the app, bringing the app back when pressed. */
    private Notification notification() {
        CharSequence name = getApplicationInfo().loadLabel(getPackageManager());
        NotificationManager manager = getSystemService(NotificationManager.class);
        if (manager != null && manager.getNotificationChannel(CHANNEL) == null) {
            manager.createNotificationChannel(new NotificationChannel(CHANNEL, name, NotificationManager.IMPORTANCE_LOW));
        }
        int icon = getApplicationInfo().icon;
        Notification.Builder b = new Notification.Builder(this, CHANNEL)
                .setSmallIcon(icon != 0 ? icon : android.R.drawable.ic_dialog_info)
                .setContentTitle(name)
                .setOngoing(true);
        Intent launch = getPackageManager().getLaunchIntentForPackage(getPackageName());
        if (launch != null) {
            b.setContentIntent(PendingIntent.getActivity(this, 0, launch,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE));
        }
        if (Build.VERSION.SDK_INT >= 31) b.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        if (customize != null) customize.accept(b);
        return b.build();
    }
}
