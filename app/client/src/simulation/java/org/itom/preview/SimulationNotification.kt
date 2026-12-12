package org.itom.preview

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.view.View
import android.widget.RemoteViews
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.ui.platform.LocalContext

private const val CHANNEL="ui_simulation"
private const val ID=20901

@Composable internal fun VariantNotificationControls() {
    val ctx=LocalContext.current
    val launcher=rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()){}
    if(Build.VERSION.SDK_INT>=33 && ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED) {
        OutlinedButton(onClick={launcher.launch(Manifest.permission.POST_NOTIFICATIONS)},modifier=Modifier.fillMaxWidth()){Text("Allow simulated notifications")}
    }
}
private fun tint(h:HealthLevel):Int=when(h){
    HealthLevel.Good->0xFF35D995.toInt()
    HealthLevel.Warning->0xFFEABF50.toInt()
    HealthLevel.Critical->0xFFFF737C.toInt()
    HealthLevel.Unknown->0xFF9BA7AD.toInt()
}
@Composable internal fun VariantNotification(data:LocalData,connection:ConnectionPresentation,foreground:Boolean) {
    val ctx=LocalContext.current
    val nm=remember(ctx){ctx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager}
    val dns=data.profiles.firstOrNull{it.id==data.selected}?.dnsConfigured==true
    DisposableEffect(nm){onDispose{nm.cancel(ID)}}
    LaunchedEffect(connection,data.prefs.notifications,foreground,dns){
        if(!foreground||!data.prefs.notifications||connection.state!=LinkState.Connected){nm.cancel(ID);return@LaunchedEffect}
        if(Build.VERSION.SDK_INT>=33&&ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)return@LaunchedEffect
        if(!nm.areNotificationsEnabled())return@LaunchedEffect
        nm.createNotificationChannel(NotificationChannel(CHANNEL,"ITOM simulation",NotificationManager.IMPORTANCE_LOW))
        val lines=notificationLines(connection,dns)
        val view=RemoteViews(ctx.packageName,R.layout.sim_notification)
        view.setTextViewText(R.id.net_status,"Simulation · ${connection.condition.label}")
        view.setTextColor(R.id.net_status,tint(conditionHealth(connection.condition)))
        view.setTextViewText(R.id.imap_down,lines[0].down)
        view.setTextViewText(R.id.imap_up,lines[0].up)
        view.setTextViewText(R.id.imap_rtt,lines[0].rtt)
        view.setTextColor(R.id.imap_rtt,tint(lines[0].health))
        view.setViewVisibility(R.id.dns_row,if(dns)View.VISIBLE else View.GONE)
        if(dns){view.setTextViewText(R.id.dns_down,lines[1].down);view.setTextViewText(R.id.dns_up,lines[1].up);view.setTextViewText(R.id.dns_rtt,lines[1].rtt);view.setTextColor(R.id.dns_rtt,tint(lines[1].health))}
        val intent=PendingIntent.getActivity(ctx,0,Intent(ctx,MainActivity::class.java),PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n=Notification.Builder(ctx,CHANNEL).setSmallIcon(R.drawable.ic_itom_mono)
            .setContentTitle("ITOM simulation").setCustomContentView(view).setCustomBigContentView(view)
            .setStyle(Notification.DecoratedCustomViewStyle()).setContentIntent(intent).setOngoing(true).setOnlyAlertOnce(true).setShowWhen(false).build()
        nm.notify(ID,n)
    }
}
