export class ApiError extends Error {
  constructor(status, body) {
    super(body.detail || body.code || `HTTP ${status}`);
    this.code = body.code || "failed";
    this.status = status;
  }
}

async function call(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, { code: "gone" });
  }
  const text = await res.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { code: res.status === 401 ? "gone" : "failed", detail: text };
    }
  }
  if (!res.ok) throw new ApiError(res.status, data ?? {});
  return data;
}

const query = (params) => new URLSearchParams(Object.entries(params).filter(([, v]) => v !== "" && v != null)).toString();

export const api = {
  state: () => call("GET", "/api/state"),
  volumes: () => call("GET", "/api/volumes"),
  browse: (path) => call("GET", `/api/browse?${query({ path })}`),
  drives: () => call("GET", "/api/drives"),
  remember: (path, name) => call("POST", "/api/drives", { path, name }),
  renameDrive: (id, name) => call("PATCH", `/api/drives/${id}`, { name }),
  forgetDrive: (id) => call("DELETE", `/api/drives/${id}`),
  preview: (req) => call("POST", "/api/preview", req),
  check: (req) => call("POST", "/api/check", req),
  job: () => call("GET", "/api/job"),
  cancel: () => call("POST", "/api/job/cancel"),
  result: () => call("GET", "/api/result"),
  files: (params) => call("GET", `/api/result/files?${query(params)}`),
  folders: (params) => call("GET", `/api/result/folders?${query(params)}`),
  rescue: (dest, files) => call("POST", "/api/rescue", { dest, files }),
  reveal: (file, which) => call("POST", "/api/reveal", { file, which }),
  quit: () => call("POST", "/api/quit"),
};
