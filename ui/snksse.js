export class SSESnk extends EventTarget {
  #url;
  #options;
  #eventSource = null;
  #sessionid = "";
  #lastEventId = ""; // Track the latest ID across manual reconnects

  #watchdogTimer = null;
  #pingTimeoutMs = 35000; // Must be > server ping interval (20s)
  #retryCount = 0; // Track retry attempts during onerror

  #subscriptions = new Map(); // Map<eventType, Set<{ listener, capture }>>
  #boundHandlers = new Map(); // Map<eventType, wrapperFn>

  static #INTERNAL_EVENTS = new Set([
    "open",
    "message",
    "error",
    "reconnecting",
    "stale",
    "close",
    "ping",
  ]);

  constructor(url, options = {}) {
    super();
    this.#url = url;
    this.#options = options;
    if (options.pingTimeoutMs) {
      this.#pingTimeoutMs = options.pingTimeoutMs;
    }

    // Optional: pre-register any events passed via constructor options
    for (const eventName of options.customEvents || []) {
      if (!SSESnk.#INTERNAL_EVENTS.has(eventName)) {
        this.#subscriptions.set(eventName, new Set([{ listener: null, capture: false }]));
      }
    }
  }

  session() {
    return this.#sessionid;
  }

  #getListenerKey(listener, options) {
    const capture = typeof options === "boolean" ? options : Boolean(options?.capture);
    return { listener, capture };
  }

  #findMatchingEntry(set, listener, options) {
    const { capture } = this.#getListenerKey(listener, options);
    for (const entry of set) {
      if (entry.listener === listener && entry.capture === capture) {
        return entry;
      }
    }
    return null;
  }

  removeEvent(type) {
    if (SSESnk.#INTERNAL_EVENTS.has(type)) return false; 
    if (this.#subscriptions.has(type)) {
      const listenersSet = this.#subscriptions.get(type);
      var rmvd = false
      for (const entry of listenersSet) {
          this.removeEventListener(type,entry.listener);
          listenersSet.delete(entry)
          rmvd=true
      }
      return rmvd;
    }
    return false;
  }

  addEventListener(type, listener, options) {
    if (!listener) return;
    super.addEventListener(type, listener, options);

    if (SSESnk.#INTERNAL_EVENTS.has(type)) return;

    if (!this.#subscriptions.has(type)) {
      this.#subscriptions.set(type, new Set());
    }

    const listenersSet = this.#subscriptions.get(type);
    if (this.#findMatchingEntry(listenersSet, listener, options)) return;

    const entry = this.#getListenerKey(listener, options);
    listenersSet.add(entry);
    // Handle { once: true } automatic cleanup
    if (typeof options === "object" && options?.once) {
      super.addEventListener(
        type,
        () => this.#cleanupSubscription(type, entry),
        { once: true, capture: entry.capture }
      );
    }

    // Handle { signal: AbortSignal } automatic cleanup
    if (typeof options === "object" && options?.signal) {
      if (options.signal.aborted) {
        this.#cleanupSubscription(type, entry);
      } else {
        options.signal.addEventListener(
          "abort",
          () => this.#cleanupSubscription(type, entry),
          { once: true }
        );
      }
    }

    this.#syncEventSourceBinding(type);
  }

  removeEventListener(type, listener, options) {
    if (!listener) return;
    super.removeEventListener(type, listener, options);

    if (SSESnk.#INTERNAL_EVENTS.has(type)) return;

    const listenersSet = this.#subscriptions.get(type);
    if (!listenersSet) return;

    const entry = this.#findMatchingEntry(listenersSet, listener, options);
    if (entry) {
      this.#cleanupSubscription(type, entry);
    }
  }

  #cleanupSubscription(type, entry) {
    const listenersSet = this.#subscriptions.get(type);
    if (!listenersSet) return;

    listenersSet.delete(entry);

    if (listenersSet.size === 0) {
      this.#subscriptions.delete(type);
      this.#syncEventSourceBinding(type);
    }
  }

  #syncEventSourceBinding(type) {
    if (!this.#eventSource) return;

    const hasSubscribers = (this.#subscriptions.get(type)?.size || 0) > 0;
    const isBound = this.#boundHandlers.has(type);

    if (hasSubscribers && !isBound) {
      const handler = (event) => {
        this.#trackId(event);
        this.#resetWatchdog();
        this.#dispatchEvent(type, event);
      };
      this.#boundHandlers.set(type, handler);
      this.#eventSource.addEventListener(type, handler);
    } else if (!hasSubscribers && isBound) {
      const handler = this.#boundHandlers.get(type);
      this.#eventSource.removeEventListener(type, handler);
      this.#boundHandlers.delete(type);
    }
  }

  /**
   * Opens the SSE connection.
   */
  connect() {
    if (this.#eventSource) return;

    const targetUrl = new URL(this.#url, window.location.origin);
    if (this.#lastEventId) {
      targetUrl.searchParams.set("lastEventId", this.#lastEventId);
    }

    this.#eventSource = new EventSource(targetUrl.toString(), {
      withCredentials: this.#options.withCredentials || false,
    });

    if (this.#lastEventId) {
      this.#parseEventId(this.#parseEventId)
    }
    // Connection opened (also fires whenever a native retry succeeds)
    this.#eventSource.onopen = () => {
      this.#retryCount = 0;
      this.#resetWatchdog();
      this.#dispatchEvent("open", { url: this.#url });
    };

    // Generic unnamed messages
    this.#eventSource.onmessage = (event) => {
      this.#trackId(event);
      this.#resetWatchdog();
      if (event?.type && event?.type=="") {
        if(event?.data && event?.data=="ping") {
          console.log("server ping");
          this.#trackId(event);
          this.#resetWatchdog();
          this.#dispatchEvent("ping", event);
        }
      }
      this.#dispatchEvent("message", event);
    };

    // Named server heartbeat (event: ping)
    this.#eventSource.addEventListener("ping", (event) => {
      this.#trackId(event);
      this.#resetWatchdog();
      this.#dispatchEvent("ping", event);
    });

    // Bind all currently subscribed custom events
    for (const type of this.#subscriptions.keys()) {
      this.#syncEventSourceBinding(type);
    }

    // Native error & retry handling
    this.#eventSource.onerror = () => {
      if (!this.#eventSource) return;

      const state = this.#eventSource.readyState;

      if (state === EventSource.CONNECTING) {
        this.#retryCount += 1;
        this.#resetWatchdog();

        this.#dispatchEvent("reconnecting", {
          attempt: this.#retryCount,
          message: "Connection lost. Browser retrying...",
        });
        return;
      }

      // EventSource.CLOSED (2)
      this.#clearWatchdog();
      this.#dispatchEvent("error", {
        fatal: true,
        readyState: state,
        message: "SSE connection closed permanently by server or browser.",
      });
      this.disconnect();
    };
  }

  reconnect() {
    this.disconnect();
    this.connect();
  }

  #trackId(event) {
    if (event?.lastEventId) {
      this.#parseEventId(event.lastEventId);
      this.#lastEventId = event.lastEventId;
    }
  }

  #parseEventId(eventId) {
    if (typeof eventId !== "string" || eventId === "") return "";

    const colonIndex = eventId.lastIndexOf(":");
    if (colonIndex > 0) {
      const newSessionId = eventId.substring(0, colonIndex);
      if (newSessionId !== "" && this.#sessionid !== newSessionId) {
        this.#sessionid = newSessionId;
        this.#dispatchEvent("sessionid", newSessionId);
      }
    }
    return eventId;
  }

  #resetWatchdog() {
    this.#clearWatchdog();
    this.#watchdogTimer = setTimeout(() => {
      console.warn("SSE ping timeout: connection stale, reconnecting...");
      this.#dispatchEvent("stale", new Event("stale"));
      this.reconnect();
    }, this.#pingTimeoutMs);
  }

  #clearWatchdog() {
    if (this.#watchdogTimer) {
      clearTimeout(this.#watchdogTimer);
      this.#watchdogTimer = null;
    }
  }

  /**
   * Helper to dispatch clean events upstream.
   */
  #dispatchEvent(type, detail) {
    const lastEventId = detail?.lastEventId ?? this.#lastEventId ?? "";

    if (detail instanceof MessageEvent) {
      this.dispatchEvent(
        new MessageEvent(type, {
          data: detail.data,
          lastEventId,
          origin: detail.origin,
        })
      );
      return;
    }

    if (detail instanceof Event) {
      this.dispatchEvent(new Event(type));
      return;
    }
    this.dispatchEvent(
      new MessageEvent(type, {
        data: detail?.data ?? detail.data ?? detail,
        lastEventId,
      })
    );
  }

  /**
   * Explicitly closes the connection and stops native browser retries.
   */
  disconnect() {
    this.#clearWatchdog();
    this.#boundHandlers.clear();
    if (this.#eventSource) {
      this.#eventSource.close();
      this.#eventSource = null;
      this.#dispatchEvent("close", { message: "Connection explicitly closed." });
    }
  }
}
