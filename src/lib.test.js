import test from "node:test";
import assert from "node:assert/strict";
import { formatLatency, formatTime, maskSecret, selectedUpstream } from "./lib.js";

test("formatLatency distinguishes unchecked and measured latency", () => {
  assert.equal(formatLatency(0, false), "--");
  assert.equal(formatLatency(42, true), "42 ms");
});

test("maskSecret never reveals short credentials", () => {
  assert.equal(maskSecret("abc"), "••••••••");
  assert.equal(maskSecret("longer-secret"), "lo••••••••et");
});

test("selectedUpstream chooses the healthy candidate with lowest latency", () => {
  const group = { upstream_ids: [3, 1, 2] };
  const upstreams = [
    { id: 1, healthy: true, latency_ms: 61 },
    { id: 2, healthy: false, latency_ms: 18 },
    { id: 3, healthy: true, latency_ms: 39 },
  ];
  assert.equal(selectedUpstream(group, upstreams)?.id, 3);
});

test("formatTime hides unset Go zero timestamps", () => {
  assert.equal(formatTime("0001-01-01T00:00:00Z"), "--");
});
