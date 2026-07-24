export function formatLatency(value, checked = true) {
  if (!checked && !value) return "--";
  return `${Math.max(0, Number(value) || 0)} ms`;
}

export function maskSecret(value) {
  const text = String(value || "");
  if (text.length < 8) return "••••••••";
  return `${text.slice(0, 2)}••••••••${text.slice(-2)}`;
}

export function selectedUpstream(group, upstreams) {
  const candidates = (group?.upstream_ids || [])
    .map((id) => upstreams.find((item) => item.id === id))
    .filter(Boolean);
  const healthy = candidates.filter((item) => item.enabled !== false && item.healthy);
  const pool = healthy.length ? healthy : candidates.filter((item) => item.enabled !== false);
  return pool.sort((a, b) => (a.latency_ms || Infinity) - (b.latency_ms || Infinity))[0] || null;
}

export function formatTime(value) {
  if (!value) return "--";
  const date = new Date(value);
  if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < 2000) return "--";
  return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", month: "2-digit", day: "2-digit", hour12: false }).format(date);
}

export function statusTone(healthy, enabled = true) {
  if (!enabled) return "neutral";
  return healthy ? "success" : "warning";
}
