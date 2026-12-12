package org.itom.preview

import androidx.compose.runtime.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlin.math.sin

internal fun variantInitialData(data:LocalData):LocalData =
    if(data.profiles.isEmpty()) data.copy(profiles=listOf(Profile("simulation-only","Simulation","Local demo · no network",true)),selected="simulation-only") else data

@OptIn(ExperimentalLayoutApi::class)
@Composable internal fun rememberVariantSession(data:LocalData,foreground:Boolean):VariantSession {
    var state by remember { mutableStateOf(LinkState.Idle) }
    var dnsState by remember { mutableStateOf(LinkState.Idle) }
    var tick by remember { mutableIntStateOf(0) }
    var network by remember { mutableStateOf(PreviewNetwork.Wifi) }
    var condition by remember { mutableStateOf(NetworkCondition.Normal) }
    var health by remember { mutableStateOf(HealthLevel.Good) }
    val profile=data.profiles.firstOrNull{it.id==data.selected}
    val dns=profile?.dnsConfigured==true
    LaunchedEffect(profile) { state=LinkState.Idle;dnsState=LinkState.Idle;tick=0 }
    LaunchedEffect(state) {
        when(state) {
            LinkState.Starting->{delay(1800);state=LinkState.Connected}
            LinkState.Stopping->{delay(900);state=LinkState.Idle;dnsState=LinkState.Idle;tick=0}
            else->Unit
        }
    }
    LaunchedEffect(dnsState) { if(dnsState==LinkState.Starting){delay(2500);dnsState=LinkState.Connected} }
    LaunchedEffect(state,foreground) { if(state==LinkState.Connected&&foreground)while(true){delay(1000);tick++} }
    val running=state==LinkState.Connected
    val rtt=when(health){
        HealthLevel.Warning->if(network==PreviewNetwork.Wifi)300 else 400
        HealthLevel.Critical->if(network==PreviewNetwork.Wifi)450 else 550
        else->84+(sin(tick*.61)*12).toInt()+if(network==PreviewNetwork.Cellular)35 else 0
    }
    val dnsRunning=dns&&dnsState==LinkState.Connected
    val wave=sin(tick*.43)
    val c=ConnectionPresentation(state=state,dnsState=dnsState,network=network,
        rttMs=if(running)rtt else null,ingressRttMs=if(running)rtt/2 else null,dnsRttMs=if(dnsRunning)42 else null,
        downloadMbps=if(running)124+wave*18 else null,uploadMbps=if(running)86+wave*12 else null,
        streams=if(running)24 else 0,sockets=if(running)SocketCounts(when(health){HealthLevel.Warning->6;HealthLevel.Critical->3;else->8},8,24)else SocketCounts(0,null,null),
        dnsDownloadMbps=if(dnsRunning)2.4+wave*.3 else null,dnsUploadMbps=if(dnsRunning).64+wave*.12 else null,
        condition=if(data.prefs.monitorNetwork)condition else NetworkCondition.Unknown,capacityMbps=if(running)200.0 else null)
    return VariantSession(c,true,{
        when(state) {
            LinkState.Idle,LinkState.Failed->if(profile!=null){state=LinkState.Starting;dnsState=if(dns)LinkState.Starting else LinkState.Idle}
            LinkState.Starting,LinkState.Connected->{state=LinkState.Stopping;dnsState=if(dns)LinkState.Stopping else LinkState.Idle}
            LinkState.Stopping->Unit
        }
        true
    },{
        Text("Simulation controls · no network",style=MaterialTheme.typography.titleMedium)
        FlowRow(horizontalArrangement=Arrangement.spacedBy(6.dp)){PreviewNetwork.entries.forEach{n->FilterChip(selected=n==network,onClick={network=n},label={Text(n.label)})}}
        FlowRow(horizontalArrangement=Arrangement.spacedBy(6.dp)){listOf(HealthLevel.Good,HealthLevel.Warning,HealthLevel.Critical).forEach{h->FilterChip(selected=h==health,onClick={health=h},label={Text(h.name)})}}
        FlowRow(horizontalArrangement=Arrangement.spacedBy(6.dp)){NetworkCondition.entries.filter{it!=NetworkCondition.Unknown}.forEach{n->FilterChip(selected=n==condition,onClick={condition=n},label={Text(n.label)})}}
        if(dns) OutlinedButton(enabled=state==LinkState.Connected,onClick={dnsState=if(dnsState==LinkState.Failed)LinkState.Connected else LinkState.Failed},modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(14.dp)){Text(if(dnsState==LinkState.Failed)"Restore moon" else "Shatter moon")}
        Row(horizontalArrangement=Arrangement.spacedBy(8.dp)){
            OutlinedButton(onClick={state=LinkState.Failed;dnsState=if(dns)LinkState.Failed else LinkState.Idle},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text("Simulate error")}
            OutlinedButton(onClick={state=LinkState.Idle;dnsState=LinkState.Idle;tick=0},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text("Reset")}
        }
    })
}
