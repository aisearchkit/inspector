# Inspect Runtime Profile

Inspect exposes a lightweight, read-only process monitor at **Runtime Profile** in the workspace navigation and `GET /api/runtime/profile`.

- Enabled by default; no cluster connection is required.
- The UI polls every two seconds while the page is active and retains the latest 60 samples in browser memory.
- Reports Go heap and runtime memory, Linux process RSS, goroutine count, GOMAXPROCS, allocation counters, GC counters, Cgo calls, and process CPU time. CPU percentage and allocation rate are derived from adjacent samples.
- The endpoint reads runtime counters without forcing garbage collection and does not expose raw heap dumps, goroutine stacks, or pprof control endpoints.
- Process RSS is currently populated on Linux. Other operating systems report it as unavailable; Go runtime heap and stack metrics remain available.

## Production opt-out

Runtime profiling is enabled unless explicitly disabled in production:

```sh
INSPECTOR_ENV=production INSPECTOR_PROFILE_ENABLED=false
```

The `INSPECTOR_PROFILE_ENABLED=false` setting is deliberately ignored unless `INSPECTOR_ENV=production`. To re-enable it, set `INSPECTOR_PROFILE_ENABLED=true` or remove the override and restart Inspect. Development and test environments always keep the monitor enabled.

The monitor is designed to be low overhead: one runtime snapshot per request, no forced GC, no persistent sample database, and a two-second browser polling interval only while the page is open.
