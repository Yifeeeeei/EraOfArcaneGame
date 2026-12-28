/* Transport state is independent of Vue and of card rules. No automatic replay. */
(function (root) {
    class DecisionSession {
        constructor() { this.revision = null; this.flight = null; this.receipt = null; this.failure = null; this.unknown = false; }
        get busy() { return !!this.flight; }
        failureMessage() { return this.failure?.revision === this.revision ? this.failure.message : ''; }
        begin(requestID, revision, requiresReceipt = false) {
            if (this.busy || this.unknown || revision !== this.revision) return false;
            this.receipt = null;
            this.failure = null;
            this.flight = { requestID, revision, requiresReceipt, settledAt: null };
            return true;
        }
        snapshot(revision) {
            if (this.revision !== null && revision < this.revision) return false;
            const changed = revision !== this.revision;
            this.revision = revision;
            // In a team game a newer snapshot can be the other seat's move.
            // Both the matching receipt and its resulting state are required.
            if (this.flight && revision > this.flight.revision &&
                (!this.flight.requiresReceipt || (this.flight.settledAt !== null && revision >= this.flight.settledAt))) {
                this.receipt = this.flight;
                this.flight = null;
            }
            this.unknown = false;
            return changed;
        }
        result(message) {
            if (!this.flight || this.flight.requestID !== message.request_id) {
                // A snapshot can precede its error receipt. Preserve the original
                // error at that exact revision without touching the new decision.
                if (!this.flight && this.receipt?.requestID === message.request_id &&
                    typeof message.revision === 'number' && !message.ok && message.revision === this.revision) {
                    this.failure = {revision:message.revision, message:message.message || '操作失败，请重新选择'};
                    this.receipt = null;
                    return 'error_synced';
                }
                return 'stale';
            }
            if (this.flight.requiresReceipt) {
                const target = Number.isInteger(message.revision) ? message.revision :
                    this.flight.revision + (message.ok || message.state_advanced ? 1 : 0);
                this.flight.settledAt = target;
                if (this.revision >= target) {
                    this.flight = null;
                    if (target < this.revision) return 'stale';
                }
            }
            if (!message.ok) {
                if (typeof message.revision === 'number') this.failure = {revision:message.revision, message:message.message || '操作失败，请重新选择'};
                if (!this.flight) return message.state_advanced ? 'error_synced' : 'error';
                if (message.state_advanced || this.flight.requiresReceipt) {
                    // The rejected handler may already have changed the board.
                    // Keep the lock until the authoritative snapshot invalidates the draft.
                    return 'error_waiting';
                }
                this.flight = null;
                return 'error';
            }
            return 'success';
        }
        disconnect() { this.unknown = !!this.flight; this.flight = null; this.receipt = null; }
    }
    // Retries open a fresh socket. Only the server snapshot can resume play.
    // Never keep an outgoing action queue here.
    function matchTransport({open, receive, disconnected, retrying, canResume}, clock = root) {
        const delays = [800, 1500, 3000, 5000, 8000, 10000];
        let active = null, timer = null, attempt = 0, stopped = false;
        function stop() {
            stopped = true;
            clock.clearTimeout(timer);
            const old = active;
            active = null;
            old?.close();
        }
        function connect() {
            if (stopped || active) return;
            clock.clearTimeout(timer);
            const socket = active = open();
            let rejected = false, ready = false;
            function lost(code) {
                if (active !== socket) return;
                active = null;
                clock.clearTimeout(timer);
                const retry = !rejected && code !== 4001 && code !== 4002 && code !== 1000 && canResume() && attempt < delays.length;
                disconnected(code, retry);
                if (!retry || stopped) return;
                const delay = delays[attempt++];
                retrying(attempt, delays.length);
                timer = clock.setTimeout(connect, delay);
            }
            socket.onclose = event => lost(event.code);
            socket.onmessage = event => {
                if (active !== socket) return;
                const message = JSON.parse(event.data);
                if (!ready && message.type === 'error') rejected = true;
                if (receive(message) && !ready) {
                    ready = true;
                    attempt = 0;
                    clock.clearTimeout(timer);
                }
            };
            // Bound handshake + snapshot time even if the network silently stalls.
            timer = clock.setTimeout(() => {
                if (active !== socket || ready) return;
                lost(1006);
                socket.close();
            }, attempt ? 8000 : 16000);
        }
        return {connect, stop};
    }
    const api = { DecisionSession, matchTransport };
    if (typeof module !== 'undefined') module.exports = api;
    root.ArcaneDecisions = api;
})(typeof window === 'undefined' ? globalThis : window);
