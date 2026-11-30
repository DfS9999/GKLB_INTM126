export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

async function request(path, { method = 'GET', token = '', body = null } = {}) {
  const headers = {};
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== null) headers['Content-Type'] = 'application/json';

  const res = await fetch(path, {
    method,
    headers,
    body: body !== null ? JSON.stringify(body) : undefined,
  });

  let data = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) {
    throw new ApiError(data?.error || `Request failed (${res.status})`, res.status);
  }
  return data;
}

const partPath = (typeId, elementId, suffix) =>
  `/api/parts/${encodeURIComponent(typeId)}/${encodeURIComponent(elementId)}/${suffix}`;

export const api = {
  getInfo: () => request('/api/info'),

  registerFirstUser: (username, password) =>
    request('/api/auth/register', { method: 'POST', body: { username, password } }),

  login: (username, password) =>
    request('/api/auth/login', { method: 'POST', body: { username, password } }),

  listUsers: (token) => request('/api/users', { token }),

  createUser: (token, username, password) =>
    request('/api/users', { method: 'POST', token, body: { username, password } }),

  deleteUser: (token, username) =>
    request(`/api/users/${encodeURIComponent(username)}`, { method: 'DELETE', token }),

  listParts: (token) => request('/api/parts', { token }),

  registerPart: (token, payload) =>
    request('/api/parts', { method: 'POST', token, body: payload }),

  recordRepair: (token, typeId, elementId, payload) =>
    request(partPath(typeId, elementId, 'repairs'), { method: 'POST', token, body: payload }),

  transferPart: (token, typeId, elementId, payload) =>
    request(partPath(typeId, elementId, 'transfer'), { method: 'POST', token, body: payload }),

  getPartHistory: (token, typeId, elementId) =>
    request(partPath(typeId, elementId, 'history'), { token }),
};
