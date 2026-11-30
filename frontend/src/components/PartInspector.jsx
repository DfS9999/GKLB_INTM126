import { useEffect, useState } from 'react';
import { formatSpecs, formatTimestamp, shortTxId } from '../helpers';

export default function PartInspector({
  part,
  info,
  history,
  historyLoading,
  busy,
  onRecordRepair,
  onTransferPart,
  onRefreshHistory,
}) {
  const [repairDesc, setRepairDesc] = useState('');
  const [targetOrg, setTargetOrg] = useState(info.peerOrgMsp || '');
  const [transferNote, setTransferNote] = useState('');
  const [copiedTx, setCopiedTx] = useState('');

  useEffect(() => {
    setRepairDesc('');
    setTransferNote('');
    setTargetOrg(info.peerOrgMsp || '');
  }, [part?.typeId, part?.elementId, info.peerOrgMsp]);

  if (!part) {
    return (
      <section className="card">
        <div className="card-head">
          <h2>Part Inspector &amp; Blockchain History</h2>
        </div>
      </section>
    );
  }

  const isOwner = part.ownerOrg === info.orgMsp;
  const orderedHistory = history || [];

  async function submitRepair(e) {
    e.preventDefault();
    const ok = await onRecordRepair(part, { description: repairDesc.trim() });
    if (ok) {
      setRepairDesc('');
    }
  }

  async function submitTransfer(e) {
    e.preventDefault();
    const ok = await onTransferPart(part, {
      targetOrgMsp: targetOrg.trim(),
      description: transferNote.trim(),
    });
    if (ok) {
      setTransferNote('');
    }
  }

  function copyTx(txId) {
    if (navigator.clipboard) {
      navigator.clipboard.writeText(txId).catch(() => {});
    }
    setCopiedTx(txId);
    setTimeout(() => setCopiedTx((cur) => (cur === txId ? '' : cur)), 1500);
  }

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2>
            <span className={`badge badge-type-${part.typeId.toLowerCase()}`}>{part.typeId}</span>{' '}
            {part.elementId}
          </h2>
          <div className="muted-sm">
            {formatSpecs(part)} · Owner:{' '}
            <strong className={isOwner ? 'text-ok' : ''}>{part.ownerOrg}</strong>
          </div>
        </div>
        <button
          type="button"
          className="btn btn-ghost"
          onClick={onRefreshHistory}
          disabled={historyLoading}
        >
          {historyLoading ? 'Loading…' : 'Reload History'}
        </button>
      </div>

      {isOwner ? (
        <div className="action-blocks">
          <form onSubmit={submitRepair} className="mini-form">
            <h3>Log Repair / Maintenance</h3>
            <div className="mini-row">
              <input
                type="text"
                required
                placeholder="Repair description (e.g. Timing belt replaced)"
                value={repairDesc}
                onChange={(e) => setRepairDesc(e.target.value)}
              />
              <button type="submit" className="btn btn-primary" disabled={busy}>
                Log Repair
              </button>
            </div>
          </form>

          <form onSubmit={submitTransfer} className="mini-form">
            <h3>Transfer Ownership</h3>
            <div className="mini-row">
              <input
                type="text"
                required
                placeholder="Target Org MSP (e.g. TelephelyGyorMSP)"
                value={targetOrg}
                onChange={(e) => setTargetOrg(e.target.value)}
              />
              <input
                type="text"
                placeholder="Transfer note (optional)"
                value={transferNote}
                onChange={(e) => setTransferNote(e.target.value)}
              />
              <button type="submit" className="btn btn-secondary" disabled={busy}>
                Transfer
              </button>
            </div>
          </form>
        </div>
      ) : (
        <div className="alert alert-info">
          Held by <strong>{part.ownerOrg}</strong>. Repairs and transfers are locked until this organization holds the part; full blockchain history remains visible below.
        </div>
      )}

      <div className="history-section">
        <div className="history-head">
          <h3>Immutable Blockchain History ({history.length})</h3>
          <span className="muted-sm">Queried via Fabric GetHistoryForKey</span>
        </div>

        {historyLoading && history.length === 0 ? (
          <p className="muted">Querying ledger history…</p>
        ) : (
          <ol className="timeline">
            {orderedHistory.map((item, idx) => {
              const stepNum = orderedHistory.length - idx;
              const rec = item.record;
              const action = rec?.lastEvent?.action || 'STATE';
              return (
                <li key={`${item.txId}-${stepNum}`} className="timeline-item">
                  <div className="timeline-top">
                    <span className="step-num">#{stepNum}</span>
                    <span className={`badge badge-action-${action.toLowerCase()}`}>{action}</span>
                    <span className="mono-sm">{formatTimestamp(item.timestamp)}</span>
                    <button
                      type="button"
                      className="tx-pill"
                      title={`Click to copy full TxID: ${item.txId}`}
                      onClick={() => copyTx(item.txId)}
                    >
                      {copiedTx === item.txId ? 'Copied!' : `tx: ${shortTxId(item.txId)}`}
                    </button>
                  </div>
                  {rec && (
                    <div className="timeline-body">
                      <div>{rec.lastEvent?.description || '—'}</div>
                      <div className="muted-sm">
                        Signed by <code>{rec.lastEvent?.orgMsp}</code> (user:{' '}
                        <strong>{rec.lastEvent?.performedBy}</strong>) → Owner:{' '}
                        <code>{rec.ownerOrg}</code> · Specs: {formatSpecs(rec)}
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ol>
        )}
      </div>
    </section>
  );
}
