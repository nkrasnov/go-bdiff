# Entrypoint discovery by handler contract, not framework enumeration

Blast radius walks up the call graph to the program's entrypoints. We recognize entrypoints by contract — `main`, HTTP handlers by signature `func(http.ResponseWriter, *http.Request)`, gRPC methods via `grpc.ServiceDesc`, CLI commands via `cobra`/urfave — instead of enumerating framework registration calls.

**Considered Options:**
- Exported-function reachability (current) — rejected: unexported HTTP/gRPC handlers, the real blast surface, are invisible.
- Per-framework registration-pattern list (gin/echo/chi/…) — rejected: an endless maintenance burden; the handler signature covers every router that ultimately registers an `http.Handler`.

**Consequences:** queue/event workers (Kafka/NATS/SQS) are out of scope for v1 and get their own pluggable detector later.
