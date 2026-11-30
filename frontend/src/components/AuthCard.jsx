import { useState } from 'react';
import { api } from '../api';

export default function AuthCard({ info, initialError = '', onAuthenticated }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError);

  const isBootstrap = !info.hasUsers;

  async function handleSubmit(e) {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      const res = isBootstrap
        ? await api.registerFirstUser(username.trim(), password)
        : await api.login(username.trim(), password);
      onAuthenticated({ token: res.token, username: res.user.username });
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-shell">
      <div className="auth-card">
        <div className="auth-org-badge">{info.orgName}</div>
        <div className="auth-msp-line">
          <code>{info.orgMsp}</code> · channel <code>{info.channel}</code>
        </div>

        <h1>{isBootstrap ? 'Initial Organization Setup' : 'Organization Sign In'}</h1>
        <p className="muted">
          {isBootstrap
            ? 'This organization has an empty local SQLite user database. Create the first employee account to unlock the registry and lock public setup.'
            : `Authenticate against ${info.orgName}'s local user database to access the shared blockchain ledger.`}
        </p>

        {error && <div className="alert alert-error">{error}</div>}

        <form onSubmit={handleSubmit} className="stack">
          <label className="field">
            <span>Username</span>
            <input
              type="text"
              required
              minLength={3}
              autoFocus
              placeholder="e.g. anna_bp"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Password</span>
            <input
              type="password"
              required
              minLength={4}
              placeholder="At least 4 characters"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy
              ? 'Please wait…'
              : isBootstrap
                ? 'Create First User & Sign In'
                : 'Sign In'}
          </button>
        </form>
      </div>
    </div>
  );
}
