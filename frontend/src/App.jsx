import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, ApiError } from './api';
import AuthCard from './components/AuthCard';
import RegisterPartForm from './components/RegisterPartForm';
import PartsTable from './components/PartsTable';
import PartInspector from './components/PartInspector';
import LocalUsersBox from './components/LocalUsersBox';

const STORAGE_KEY = 'autoparts_session';

function loadSession() {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export default function App() {
  const [info, setInfo] = useState(null);
  const [bootError, setBootError] = useState('');
  const [session, setSession] = useState(loadSession);

  const [parts, setParts] = useState([]);
  const [users, setUsers] = useState([]);
  const [selectedKey, setSelectedKey] = useState('');
  const [history, setHistory] = useState([]);

  const [loadingParts, setLoadingParts] = useState(false);
  const [loadingHistory, setLoadingHistory] = useState(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState(null);

  const refreshInfo = useCallback(async () => {
    setBootError('');
    try {
      const data = await api.getInfo();
      setInfo(data);
      document.title = `${data.orgName} — Auto Parts Registry`;
    } catch (err) {
      setBootError(err.message);
    }
  }, []);

  useEffect(() => {
    refreshInfo();
  }, [refreshInfo]);

  const logout = useCallback(
    (reason = '') => {
      sessionStorage.removeItem(STORAGE_KEY);
      setSession(null);
      setParts([]);
      setUsers([]);
      setSelectedKey('');
      setHistory([]);
      setNotice(reason ? { type: 'error', text: reason } : null);
      refreshInfo();
    },
    [refreshInfo],
  );

  const handleApiError = useCallback(
    (err) => {
      if (err instanceof ApiError && err.status === 401) {
        logout('Session expired or user removed. Please sign in again.');
        return;
      }
      setNotice({ type: 'error', text: err.message });
    },
    [logout],
  );

  const fetchParts = useCallback(async () => {
    if (!session?.token) return;
    setLoadingParts(true);
    try {
      setParts((await api.listParts(session.token)) || []);
    } finally {
      setLoadingParts(false);
    }
  }, [session?.token]);

  const fetchUsers = useCallback(async () => {
    if (!session?.token) return;
    setUsers((await api.listUsers(session.token)) || []);
  }, [session?.token]);

  const fetchHistory = useCallback(
    async (typeId, elementId) => {
      if (!session?.token || !typeId || !elementId) {
        setHistory([]);
        return;
      }
      setLoadingHistory(true);
      try {
        setHistory((await api.getPartHistory(session.token, typeId, elementId)) || []);
      } finally {
        setLoadingHistory(false);
      }
    },
    [session?.token],
  );

  useEffect(() => {
    if (!session?.token) return;
    Promise.all([fetchParts(), fetchUsers()]).catch(handleApiError);
  }, [session?.token, fetchParts, fetchUsers, handleApiError]);

  const selectedPart = useMemo(
    () => parts.find((p) => `${p.typeId}/${p.elementId}` === selectedKey) || null,
    [parts, selectedKey],
  );
  const selectedTypeId = selectedPart?.typeId || '';
  const selectedElementId = selectedPart?.elementId || '';

  useEffect(() => {
    if (!session?.token || !selectedTypeId || !selectedElementId) {
      setHistory([]);
      return;
    }
    fetchHistory(selectedTypeId, selectedElementId).catch(handleApiError);
  }, [session?.token, selectedTypeId, selectedElementId, fetchHistory, handleApiError]);

  function handleAuthenticated(nextSession) {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(nextSession));
    setSession(nextSession);
    setNotice(null);
  }

  async function runAction(fn, getOkText) {
    setBusy(true);
    setNotice(null);
    try {
      const result = await fn();
      setNotice({ type: 'ok', text: getOkText(result) });
      return true;
    } catch (err) {
      handleApiError(err);
      return false;
    } finally {
      setBusy(false);
    }
  }

  const handleRegisterPart = (payload) =>
    runAction(
      async () => {
        const created = await api.registerPart(session.token, payload);
        await fetchParts();
        setSelectedKey(`${created.typeId}/${created.elementId}`);
        return created;
      },
      (created) => `Registered ${created.typeId}/${created.elementId} on ${info.channel}.`,
    );

  const handleRecordRepair = (part, payload) =>
    runAction(
      async () => {
        await api.recordRepair(session.token, part.typeId, part.elementId, payload);
        await Promise.all([fetchParts(), fetchHistory(part.typeId, part.elementId)]);
      },
      () => `Repair logged for ${part.typeId}/${part.elementId}.`,
    );

  const handleTransferPart = (part, payload) =>
    runAction(
      async () => {
        const updated = await api.transferPart(session.token, part.typeId, part.elementId, payload);
        await Promise.all([fetchParts(), fetchHistory(part.typeId, part.elementId)]);
        return updated;
      },
      (updated) => `Transferred ${part.typeId}/${part.elementId} to ${updated.ownerOrg}.`,
    );

  const handleAddUser = (username, password) =>
    runAction(
      async () => {
        await api.createUser(session.token, username, password);
        await fetchUsers();
      },
      () => `Added local user '${username}' to ${info.orgName}.`,
    );

  const handleDeleteUser = (username) =>
    runAction(
      async () => {
        await api.deleteUser(session.token, username);
        await fetchUsers();
      },
      () => `Deleted local user '${username}' (active sessions revoked).`,
    );

  function handleRefreshParts() {
    const tasks = [fetchParts()];
    if (selectedTypeId && selectedElementId) {
      tasks.push(fetchHistory(selectedTypeId, selectedElementId));
    }
    Promise.all(tasks).catch(handleApiError);
  }

  if (bootError) {
    return (
      <div className="auth-shell">
        <div className="auth-card">
          <h1>Backend Unreachable</h1>
          <div className="alert alert-error">{bootError}</div>
        </div>
      </div>
    );
  }

  if (!info) {
    return <div className="auth-shell muted">Connecting to organization node…</div>;
  }

  if (!session?.token) {
    return (
      <AuthCard
        info={info}
        initialError={notice?.type === 'error' ? notice.text : ''}
        onAuthenticated={handleAuthenticated}
      />
    );
  }

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="topbar-left">
          <span className="org-pill">{info.orgName}</span>
          <span className="topbar-meta">
            MSP: <code>{info.orgMsp}</code> · Channel: <code>{info.channel}</code> · Chaincode:{' '}
            <code>{info.chaincode}</code>
          </span>
        </div>
        <div className="topbar-right">
          <span className="user-pill">User: <strong>{session.username}</strong></span>
          <button type="button" className="btn btn-ghost" onClick={() => logout()}>
            Logout
          </button>
        </div>
      </header>

      {notice && (
        <div className={`banner ${notice.type === 'error' ? 'alert-error' : 'alert-ok'}`}>
          <span>{notice.text}</span>
          <button type="button" className="banner-close" onClick={() => setNotice(null)}>
            ×
          </button>
        </div>
      )}

      <main className="workspace">
        <div className="col-left">
          <RegisterPartForm onRegister={handleRegisterPart} busy={busy} />
          <PartsTable
            parts={parts}
            myOrgMsp={info.orgMsp}
            selectedKey={selectedKey}
            loading={loadingParts}
            onRefresh={handleRefreshParts}
            onSelectPart={(p) => setSelectedKey(`${p.typeId}/${p.elementId}`)}
          />
        </div>

        <div className="col-right">
          <PartInspector
            part={selectedPart}
            info={info}
            history={history}
            historyLoading={loadingHistory}
            busy={busy}
            onRecordRepair={handleRecordRepair}
            onTransferPart={handleTransferPart}
            onRefreshHistory={() => fetchHistory(selectedTypeId, selectedElementId).catch(handleApiError)}
          />
          <LocalUsersBox
            orgName={info.orgName}
            users={users}
            currentUser={session.username}
            busy={busy}
            onAddUser={handleAddUser}
            onDeleteUser={handleDeleteUser}
          />
        </div>
      </main>
    </div>
  );
}
