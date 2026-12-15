package org.itom.domain

/** One process owns the selected profile's transport state. A service may
 * already report OFF while its native workers are still draining. */
class MailProviderGate {
    private var testing = false
    private var workers = 0

    @Synchronized fun beginTest(disconnected: () -> Boolean): Boolean {
        if (testing || workers != 0 || !disconnected()) return false
        testing = true
        return true
    }

    @Synchronized fun endTest() { testing = false }

    @Synchronized fun startSession(start: () -> Unit): Boolean {
        if (testing) return false
        start()
        return true
    }

    @Synchronized fun enterWorker(valid: () -> Boolean): Boolean {
        if (testing || !valid()) return false
        workers++
        return true
    }

    @Synchronized fun leaveWorker() {
        check(workers > 0)
        workers--
    }
}
