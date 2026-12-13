// JVM ABI smoke test. Never submits valid credentials or a pairing code.
package org.itom.preview;

import java.nio.charset.StandardCharsets;

public final class NativeTrial {
    private native String revision();
    private native long begin();
    private native void cancel(long id);
    private native String execute(long id, byte[] dir, byte[] user,
                                  byte[] password, byte[] code, boolean provision);

    private String invalid(long id) {
        byte[] empty = new byte[0];
        return execute(id, empty, empty, "do-not-export".getBytes(StandardCharsets.UTF_8),
                       empty, false);
    }

    public static void main(String[] args) {
        System.loadLibrary("itomfield");
        NativeTrial trial = new NativeTrial();
        if (!trial.revision().equals(args[0])) throw new AssertionError("revision");
        long first = trial.begin();
        if (first <= 0 || trial.begin() != 0) throw new AssertionError("ownership");
        trial.cancel(first);
        if (!trial.invalid(first).contains("cancelled")) throw new AssertionError("cancel");
        long second = trial.begin();
        trial.cancel(first);
        String report = trial.invalid(second);
        if (second <= first || !report.contains("invalid account input")
                || report.contains("do-not-export")) throw new AssertionError("report");
        System.out.println("JNI ownership, cancellation and redaction passed.");
    }
}
