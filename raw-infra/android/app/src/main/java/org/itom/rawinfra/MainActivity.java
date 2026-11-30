package org.itom.rawinfra;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Typeface;
import android.net.ConnectivityManager;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.widget.*;

import org.itom.raw.mobileprobe.Mobileprobe;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.UUID;

public class MainActivity extends Activity {
    private static final class Capture {
        volatile boolean done;
        String json, text;
        Uri uri;
    }
    // A configuration change or opening another app detaches only the UI.
    private static Capture current;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private EditText host, accounts, token, report;
    private TextView status;
    private Button field, run, cancel, copy, save;
    private Capture shown, exporting;
    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    private EditText input(LinearLayout box, String label, String value, boolean secret) {
        TextView caption = new TextView(this);
        caption.setText(label);
        box.addView(caption);
        EditText view = new EditText(this);
        view.setSingleLine(!secret);
        view.setInputType(InputType.TYPE_CLASS_TEXT | (secret
                ? InputType.TYPE_TEXT_VARIATION_PASSWORD | InputType.TYPE_TEXT_FLAG_MULTI_LINE
                : InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS));
        if (secret) view.setMinLines(2);
        view.setSaveEnabled(false);
        view.setText(value);
        box.addView(view);
        return view;
    }
    private Button button(LinearLayout box, String label, View.OnClickListener listener) {
        Button b = new Button(this);
        b.setText(label);
        b.setOnClickListener(listener);
        box.addView(b);
        return b;
    }
    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        ScrollView page = new ScrollView(this);
        LinearLayout box = new LinearLayout(this);
        box.setPadding(dp(16), dp(16), dp(16), dp(24));
        box.setOrientation(LinearLayout.VERTICAL);
        page.addView(box);
        setContentView(page);
        TextView title = new TextView(this);
        title.setText("IMAP infrastructure diagnostics");
        title.setTextSize(24);
        box.addView(title);
        TextView help = new TextView(this);
        help.setText("Leave accounts empty for public capabilities. A dedicated test mailbox enables temporary-folder measurements and bandwidth tests.");
        box.addView(help);
        host = input(box, "IMAP endpoint", "imap.rambler.ru:993", false);
        accounts = input(box, "Test accounts (one username:password per line)", "", true);
        token = input(box, "Linux peer token (optional for remote RTT)", "", false);
        run = button(box, "Run diagnostics", v -> startCapture(false));
        field = button(box, "Run five-account capacity test", v -> startCapture(true));
        TextView budget = new TextView(this); budget.setText("Capacity test uses five accounts and a matching Linux peer. Up to 6 GB of logical payload, plus encoding and protocol overhead."); box.addView(budget);
        cancel = button(box, "Cancel", v -> Mobileprobe.cancel());
        status = new TextView(this);
        status.setText("Ready");
        box.addView(status);
        copy = button(box, "Copy full report", v -> copyReport());
        save = button(box, "Export JSON", v -> {
            exporting = shown;
            Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
            i.addCategory(Intent.CATEGORY_OPENABLE);
            i.setType("application/json");
            i.putExtra(Intent.EXTRA_TITLE, "imap-infrastructure.json");
            startActivityForResult(i, 1);
        });
        report = new EditText(this);
        report.setGravity(Gravity.TOP | Gravity.START);
        report.setTypeface(Typeface.MONOSPACE);
        report.setTextSize(12);
        report.setHorizontallyScrolling(true);
        report.setKeyListener(null);
        report.setTextIsSelectable(true);
        report.setSaveEnabled(false);
        box.addView(report, new LinearLayout.LayoutParams(-1, dp(360)));
        render();
    }
    private String config(boolean capacity) throws Exception {
        JSONObject cfg = new JSONObject();
        cfg.put("Mode", capacity ? "capacity" : "auto");
        if (capacity) cfg.put("BudgetMB", 6000);
        cfg.put("Address", host.getText().toString().trim());
        cfg.put("Token", token.getText().toString().trim());
        JSONArray list = new JSONArray();
        for (String line : accounts.getText().toString().split("\n")) {
            if (line.trim().isEmpty()) continue;
            int cut = line.indexOf(':');
            if (cut <= 0 || cut == line.length() - 1) throw new IllegalArgumentException("Enter one username:password per line");
            JSONObject a = new JSONObject();
            a.put("User", line.substring(0, cut).trim());
            a.put("Password", line.substring(cut + 1));
            list.put(a);
        }
        cfg.put("Accounts", list);
        return cfg.toString();
    }
    private static String network(Context ctx) {
        ConnectivityManager cm = ctx.getSystemService(ConnectivityManager.class);
        NetworkCapabilities n = cm.getNetworkCapabilities(cm.getActiveNetwork());
        if (n == null) return "unavailable";
        StringBuilder s = new StringBuilder();
        if (n.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) s.append("Wi-Fi ");
        if (n.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) s.append("cellular ");
        if (n.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) s.append("Ethernet ");
        if (n.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) s.append("VPN ");
        s.append(n.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) ? "validated" : "unvalidated");
        return s.toString();
    }
    private void startCapture(boolean capacity) {
        if (current != null && !current.done) return;
        try {
            final String cfg = config(capacity);
            final Context app = getApplicationContext();
            final String initial = network(app);
            if (!Mobileprobe.start(cfg)) return;
            final Capture capture = new Capture();
            current = capture;
            render();
            new Thread(() -> {
                try {
                    JSONObject json = new JSONObject(Mobileprobe.waitReport());
                    JSONObject configuration = json.optJSONObject("Configuration");
                    if (configuration == null) { configuration = new JSONObject(); json.put("Configuration", configuration); }
                    configuration.put("android_network_start", initial);
                    configuration.put("android_network_end", network(app));
                    capture.json = json.toString();
                    capture.text = Mobileprobe.formatReport(capture.json);
                    if (capture.text.length() > 180000) {
                        String name = UUID.randomUUID() + ".txt";
                        File file = new File(app.getCacheDir(), name);
                        try (OutputStream out = new FileOutputStream(file)) {
                            out.write(capture.text.getBytes(StandardCharsets.UTF_8));
                        }
                        capture.uri = new Uri.Builder().scheme("content").authority(app.getPackageName() + ".report").appendPath(name).build();
                    }
                } catch (Exception ex) {
                    if (capture.text == null) capture.text = "Report unavailable (" + ex.getClass().getSimpleName() + ")";
                } finally {
                    capture.done = true;
                }
            }, "imap-result").start();
        } catch (Exception ex) { status.setText(ex.getMessage()); }
    }
    private void copyReport() {
        if (shown == null || !shown.done) return;
        ClipboardManager clipboard = getSystemService(ClipboardManager.class);
        try {
            ClipData clip = shown.uri == null ? ClipData.newPlainText("IMAP diagnostics", shown.text)
                    : ClipData.newUri(getContentResolver(), "IMAP diagnostics", shown.uri);
            clipboard.setPrimaryClip(clip);
            status.setText("Full report copied");
        } catch (RuntimeException ex) { status.setText("Clipboard unavailable. Select text in the report or export JSON."); }
    }
    private void render() {
        Capture c = current;
        boolean busy = c != null && !c.done, ready = c != null && c.done;
        run.setEnabled(!busy); field.setEnabled(!busy);
        cancel.setVisibility(busy ? View.VISIBLE : View.GONE);
        copy.setVisibility(ready ? View.VISIBLE : View.GONE);
        save.setVisibility(ready && c.json != null ? View.VISIBLE : View.GONE);
        host.setEnabled(!busy); accounts.setEnabled(!busy); token.setEnabled(!busy);
        if (busy) { status.setText(Mobileprobe.status()); if (report.length() != 0) report.setText(""); shown = null; }
        else if (ready && shown != c) {
            shown = c; report.setText(c.text); report.setSelection(0);
            status.setText("Run finished · " + Mobileprobe.status());
        }
    }
    private final Runnable refresh = new Runnable() {
        public void run() { render(); handler.postDelayed(this, 500); }
    };
    @Override protected void onStart() { super.onStart(); handler.post(refresh); }
    @Override protected void onStop() { handler.removeCallbacks(refresh); super.onStop(); }
    @Override protected void onActivityResult(int req, int result, Intent data) {
        super.onActivityResult(req, result, data);
        if (req != 1 || result != RESULT_OK || data == null || data.getData() == null) return;
        Capture c = exporting != null ? exporting : current;
        if (c == null || c.json == null) return;
        try (OutputStream out = getContentResolver().openOutputStream(data.getData())) {
            if (out == null) throw new java.io.IOException();
            out.write(c.json.getBytes(StandardCharsets.UTF_8));
            status.setText("JSON saved");
        } catch (Exception ex) { status.setText("Export failed"); }
    }
}
