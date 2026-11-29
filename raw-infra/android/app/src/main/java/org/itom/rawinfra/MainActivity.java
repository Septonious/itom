package org.itom.rawinfra;
import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.content.Intent;
import android.text.InputType;
import android.view.ViewGroup;
import android.widget.*;
import android.graphics.Typeface;
import org.json.*;
import org.itom.raw.mobileprobe.Mobileprobe;
import java.nio.charset.StandardCharsets;

public class MainActivity extends Activity {
    EditText host, accounts, sizes, workers, samples, messages, budget, connections, poll, deadline, token;
    Spinner mode, encoding;
    TextView status, report;
    Button run,cancel,save;
    String result="";
    boolean running=false;
    final Handler handler=new Handler(Looper.getMainLooper());
    EditText field(LinearLayout box,String label,String value,boolean secret){
        TextView title=new TextView(this);title.setText(label);box.addView(title);
        EditText v=new EditText(this);v.setText(value);
        v.setInputType(InputType.TYPE_CLASS_TEXT | (secret?InputType.TYPE_TEXT_VARIATION_PASSWORD:InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS));
        if(secret){v.setSingleLine(false);v.setMinLines(2);}else v.setSingleLine(true);
        box.addView(v,new LinearLayout.LayoutParams(-1,-2));return v;
    }
    Spinner spinner(LinearLayout box,String label,String[] opts){
        TextView t=new TextView(this);t.setText(label);box.addView(t);
        Spinner v=new Spinner(this);v.setAdapter(new ArrayAdapter<String>(this,android.R.layout.simple_spinner_dropdown_item,opts));box.addView(v);return v;
    }
    int number(EditText v){return Integer.parseInt(v.getText().toString().trim());}
    JSONArray integers(EditText v)throws Exception{JSONArray a=new JSONArray();for(String s:v.getText().toString().split(","))a.put(Integer.parseInt(s.trim()));return a;}
    String config()throws Exception{
        JSONObject c=new JSONObject();c.put("Address",host.getText().toString().trim());
        JSONArray a=new JSONArray();
        for(String line:accounts.getText().toString().split("\n")){
            if(line.trim().isEmpty())continue;
            String[] p=line.split(":",2);if(p.length!=2)throw new Exception("Use username:password, one test account per line");
            JSONObject x=new JSONObject();x.put("User",p[0]);x.put("Password",p[1]);a.put(x);
        }
        c.put("Accounts",a);c.put("Sizes",integers(sizes));c.put("Parallel",integers(workers));
        c.put("Samples",number(samples));c.put("Messages",number(messages));c.put("BudgetMB",number(budget));c.put("MaxConnections",number(connections));c.put("PollMS",number(poll));c.put("TimeoutSec",number(deadline));c.put("Mode",mode.getSelectedItem().toString());c.put("Encoding",encoding.getSelectedItem().toString());c.put("Token",token.getText().toString().trim());
        return c.toString();
    }
    @Override public void onCreate(Bundle b){
        super.onCreate(b);
        ScrollView scroll=new ScrollView(this);LinearLayout box=new LinearLayout(this);box.setOrientation(LinearLayout.VERTICAL);int p=(int)(16*getResources().getDisplayMetrics().density);box.setPadding(p,p,p,p);scroll.addView(box);setContentView(scroll);
        TextView title=new TextView(this);title.setText("Raw Infrastructure Probe 1.0");title.setTextSize(23);title.setTypeface(null,Typeface.BOLD);box.addView(title);
        TextView intro=new TextView(this);intro.setText("Independent IMAP infrastructure measurements. Use authorized dedicated test accounts only. No VPN or tunnel is started. Test data consumes network and storage capacity.");box.addView(intro);
        host=field(box,"TLS IMAP host:port","",false);accounts=field(box,"Test accounts: username:password (one per line)","",true);
        mode=spinner(box,"Mode",new String[]{"bench","echo"});token=field(box,"Peer token (echo mode only)","",false);
        sizes=field(box,"Payload sizes, bytes","64,512,1400,4096,16384,49152,262144",false);
        workers=field(box,"Concurrent workers sweep","1,2,4,8",false);
        samples=field(box,"Visibility / RTT samples per size","5",false);messages=field(box,"Messages per worker","8",false);
        budget=field(box,"Maximum planned payload MB","256",false);connections=field(box,"Maximum physical connections","32",false);
        poll=field(box,"Poll interval ms","20",false);deadline=field(box,"Run deadline seconds","900",false);
        encoding=spinner(box,"MIME encoding",new String[]{"base64","ascii"});
        status=new TextView(this);status.setText("Ready");box.addView(status);
        run=new Button(this);run.setText("Run measurements");box.addView(run);
        cancel=new Button(this);cancel.setText("Cancel");cancel.setEnabled(false);box.addView(cancel);
        save=new Button(this);save.setText("Export JSON report");save.setEnabled(false);box.addView(save);
        report=new TextView(this);report.setTextIsSelectable(true);report.setTypeface(Typeface.MONOSPACE);box.addView(report);
        run.setOnClickListener(v->{try{
            final String c=config();new android.app.AlertDialog.Builder(this).setTitle("Start active infrastructure test?").setMessage("Creates isolated temporary test folders and transfers generated data. Confirm you are authorized to test these accounts and selected limits.").setNegativeButton("Cancel",null).setPositiveButton("Run",(d,w)->start(c)).show();
        }catch(Exception e){status.setText("Invalid configuration: "+e.getMessage());}});
        cancel.setOnClickListener(v->{Mobileprobe.cancel();status.setText("Cancelling…");cancel.setEnabled(false);});
        save.setOnClickListener(v->{Intent i=new Intent(Intent.ACTION_CREATE_DOCUMENT);i.addCategory(Intent.CATEGORY_OPENABLE);i.setType("application/json");i.putExtra(Intent.EXTRA_TITLE,"raw-infra-report.json");startActivityForResult(i,1);});
    }
    void start(String c){
        running=true;run.setEnabled(false);cancel.setEnabled(true);save.setEnabled(false);report.setText("");getWindow().addFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        handler.post(new Runnable(){public void run(){if(running){status.setText(Mobileprobe.status());handler.postDelayed(this,500);}}});
        new Thread(()->{
            String r;try{r=Mobileprobe.run(c);}catch(Throwable t){r="{\"Result\":\"native measurement failed\"}";}
            final String out=r;runOnUiThread(()->{if(isDestroyed())return;running=false;result=out;status.setText("Finished — export the full JSON");report.setText(out.length()>25000?out.substring(0,25000)+"\n… full report available via Export":out);run.setEnabled(true);cancel.setEnabled(false);save.setEnabled(true);getWindow().clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);});
        },"raw-infra-test").start();
    }
    @Override protected void onActivityResult(int req,int res,Intent data){super.onActivityResult(req,res,data);if(req==1&&res==RESULT_OK&&data!=null){try(java.io.OutputStream out=getContentResolver().openOutputStream(data.getData())){out.write(result.getBytes(StandardCharsets.UTF_8));status.setText("Report saved");}catch(Exception e){status.setText("Export failed");}}}
    @Override protected void onDestroy(){if(running)Mobileprobe.cancel();running=false;super.onDestroy();}
}
