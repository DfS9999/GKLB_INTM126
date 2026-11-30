import { useState } from 'react';
import { formatTimestamp } from '../helpers';

export default function LocalUsersBox({ orgName, users, currentUser, busy, onAddUser, onDeleteUser }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');

  async function handleAdd(e) {
    e.preventDefault();
    const ok = await onAddUser(username.trim(), password);
    if (ok) {
      setUsername('');
      setPassword('');
    }
  }

  return (
    <section className="card">
      <div className="card-head">
        <h2>Local Users — {orgName}</h2>
        <span className="badge badge-neutral">{users.length} user{users.length === 1 ? '' : 's'}</span>
      </div>

      <ul className="user-list">
        {users.map((u) => {
          const isSelf = u.username === currentUser;
          return (
            <li key={u.id} className="user-row">
              <div>
                <strong>{u.username}</strong> {isSelf && <span className="badge badge-owned">you</span>}
                <div className="muted-sm">Added {formatTimestamp(u.createdAt)}</div>
              </div>
              <button
                type="button"
                className="btn btn-danger-ghost"
                disabled={isSelf || busy}
                title={isSelf ? 'Cannot delete the currently logged-in user' : `Delete ${u.username}`}
                onClick={() => onDeleteUser(u.username)}
              >
                Delete
              </button>
            </li>
          );
        })}
      </ul>

      <form onSubmit={handleAdd} className="mini-row add-user-row">
        <input
          type="text"
          required
          minLength={3}
          placeholder="New username"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
        <input
          type="password"
          required
          minLength={4}
          placeholder="Password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <button type="submit" className="btn btn-secondary" disabled={busy}>
          + Add User
        </button>
      </form>
    </section>
  );
}
