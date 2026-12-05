// Package httpapi exposes operations monitoring, diagnostics, system management,
// and user-facing monitoring HTTP handlers for the TokenRouter console and
// admin API.
//
// Start here: routes_admin.go wires the admin and operations routes, while
// ops_handler.go holds the shared handler dependencies and request helpers.
//
// File groups:
//   - Dashboard and telemetry: ops_dashboard_handler.go, ops_realtime_handler.go,
//     ops_snapshot_v2_handler.go, and ops_ws_handler.go serve metrics, real-time
//     traffic snapshots, and WebSocket streams.
//   - Alerts, logs, and diagnostics: ops_alerts_handler.go,
//     ops_system_log_handler.go, ops_auth_cache_health_handler.go, and
//     ops_ingress_reject_handler.go expose alert rules, system logs, auth cache
//     health, and ingress rejection diagnostics.
//   - Settings and system actions: ops_settings_handler.go,
//     management_operations.go, and system.go handle ops configuration,
//     maintenance actions, and system status endpoints.
//   - User monitoring and freewatch: user_monitoring.go serves user-scoped
//     monitoring views and freewatch.go exposes free-model watch endpoints.
package httpapi
