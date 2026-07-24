async function request(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...options.headers,
    },
  });
  if (response.status === 204) return null;
  const contentType = response.headers.get("content-type") || "";
  const payload = contentType.includes("application/json") ? await response.json() : await response.text();
  if (!response.ok) {
    throw new Error(payload?.error || payload || `请求失败 (${response.status})`);
  }
  return payload;
}

export const api = {
  state: () => request("/api/state"),
  createUpstream: (value) => request("/api/upstreams", { method: "POST", body: JSON.stringify(value) }),
  updateUpstream: (id, value) => request(`/api/upstreams/${id}`, { method: "PUT", body: JSON.stringify(value) }),
  deleteUpstream: (id) => request(`/api/upstreams/${id}`, { method: "DELETE" }),
  checkUpstream: (id) => request(`/api/upstreams/${id}/check`, { method: "POST", body: "{}" }),
  createGroup: (value) => request("/api/groups", { method: "POST", body: JSON.stringify(value) }),
  updateGroup: (id, value) => request(`/api/groups/${id}`, { method: "PUT", body: JSON.stringify(value) }),
  deleteGroup: (id) => request(`/api/groups/${id}`, { method: "DELETE" }),
  saveAccess: (rules, directDomains) => request("/api/access", { method: "PUT", body: JSON.stringify({ rules, direct_domains: directDomains }) }),
  validate: () => request("/api/config/validate", { method: "POST", body: "{}" }),
  apply: () => request("/api/config/apply", { method: "POST", body: "{}" }),
  rollback: (revisionId) => request("/api/config/rollback", { method: "POST", body: JSON.stringify({ revision_id: revisionId }) }),
};
