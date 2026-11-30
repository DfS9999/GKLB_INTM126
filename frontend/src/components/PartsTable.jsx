import { useMemo, useState } from 'react';
import { PART_TYPES, filterParts, formatSpecs, formatTimestamp } from '../helpers';

export default function PartsTable({
  parts,
  myOrgMsp,
  selectedKey,
  loading,
  onRefresh,
  onSelectPart,
}) {
  const [typeFilter, setTypeFilter] = useState('ALL');
  const [search, setSearch] = useState('');
  const [onlyOwned, setOnlyOwned] = useState(false);

  const filteredParts = useMemo(
    () => filterParts(parts, { typeFilter, search, onlyOwned, myOrgMsp }),
    [parts, typeFilter, search, onlyOwned, myOrgMsp],
  );

  return (
    <section className="card">
      <div className="card-head">
        <h2>Shared Auto Parts Ledger ({filteredParts.length})</h2>
        <button type="button" className="btn btn-ghost" onClick={onRefresh} disabled={loading}>
          {loading ? 'Refreshing…' : 'Refresh'}
        </button>
      </div>

      <div className="toolbar">
        <div className="pill-group" role="group" aria-label="Filter by part type">
          {[{ id: 'ALL', label: 'All' }, ...PART_TYPES].map((t) => (
            <button
              key={t.id}
              type="button"
              className={`pill ${typeFilter === t.id ? 'pill-active' : ''}`}
              onClick={() => setTypeFilter(t.id)}
            >
              {t.id === 'ALL' ? t.label : `${t.id} · ${t.label}`}
            </button>
          ))}
        </div>

        <div className="toolbar-right">
          <label className="checkbox-inline">
            <input
              type="checkbox"
              checked={onlyOwned}
              onChange={(e) => setOnlyOwned(e.target.checked)}
            />
            <span>Held by us</span>
          </label>
          <input
            type="search"
            className="search-input"
            placeholder="Search ID, org, note…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
      </div>

      <div className="table-wrap">
        <table className="parts-table">
          <thead>
            <tr>
              <th>Element ID</th>
              <th>Type</th>
              <th>Current Owner</th>
              <th>Specs</th>
              <th>Last Event</th>
              <th>Updated</th>
            </tr>
          </thead>
          <tbody>
            {filteredParts.length === 0 ? (
              <tr>
                <td colSpan={6} className="empty-cell">
                  No auto parts match the current filter. Register one above to commit the first record.
                </td>
              </tr>
            ) : (
              filteredParts.map((part) => {
                const key = `${part.typeId}/${part.elementId}`;
                const isSelected = key === selectedKey;
                const isMine = part.ownerOrg === myOrgMsp;
                return (
                  <tr
                    key={key}
                    className={isSelected ? 'row-selected' : ''}
                    onClick={() => onSelectPart(part)}
                  >
                    <td>
                      <strong>{part.elementId}</strong>
                    </td>
                    <td>
                      <span className={`badge badge-type-${part.typeId.toLowerCase()}`}>{part.typeId}</span>
                    </td>
                    <td>
                      <span className={`badge ${isMine ? 'badge-owned' : 'badge-other'}`}>
                        {isMine ? `${part.ownerOrg} (held)` : part.ownerOrg}
                      </span>
                    </td>
                    <td>{formatSpecs(part)}</td>
                    <td>
                      <span className={`badge badge-action-${(part.lastEvent?.action || '').toLowerCase()}`}>
                        {part.lastEvent?.action || '—'}
                      </span>
                    </td>
                    <td className="mono-sm">{formatTimestamp(part.updatedAt)}</td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}
