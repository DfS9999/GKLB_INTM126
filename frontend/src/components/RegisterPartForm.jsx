import { useState } from 'react';
import { PART_TYPES, TYPE_FIELDS, buildRegisterPayload } from '../helpers';

const INITIAL_FORM = {
  typeId: 'ENG',
  elementId: '',
  mileageKm: '',
  fuelType: 'Diesel',
  gearCount: '6',
  transmissionType: 'Manual',
  brakeType: 'Disc',
  padThicknessMm: '12',
  description: '',
};

export default function RegisterPartForm({ onRegister, busy }) {
  const [form, setForm] = useState(INITIAL_FORM);

  function update(field, value) {
    setForm((prev) => ({ ...prev, [field]: value }));
  }

  async function handleSubmit(e) {
    e.preventDefault();
    const ok = await onRegister(buildRegisterPayload(form));
    if (ok) {
      setForm((prev) => ({
        ...INITIAL_FORM,
        typeId: prev.typeId,
      }));
    }
  }

  return (
    <section className="card">
      <div className="card-head">
        <h2>Register New Auto Part</h2>
      </div>

      <form onSubmit={handleSubmit} className="register-grid">
        <label className="field">
          <span>Part Type</span>
          <select value={form.typeId} onChange={(e) => update('typeId', e.target.value)}>
            {PART_TYPES.map((t) => (
              <option key={t.id} value={t.id}>
                {t.id} — {t.label}
              </option>
            ))}
          </select>
        </label>

        <label className="field">
          <span>Element ID</span>
          <input
            type="text"
            required
            placeholder={`e.g. ${form.typeId}-101`}
            value={form.elementId}
            onChange={(e) => update('elementId', e.target.value)}
          />
        </label>

        {(TYPE_FIELDS[form.typeId] || []).map((f) => (
          <label key={f.key} className="field">
            <span>{f.label}</span>
            <input
              type={f.type || 'text'}
              min={f.min}
              required
              placeholder={f.placeholder}
              value={form[f.key]}
              onChange={(e) => update(f.key, e.target.value)}
            />
          </label>
        ))}

        <label className="field field-wide">
          <span>Registration Note</span>
          <input
            type="text"
            value={form.description}
            onChange={(e) => update('description', e.target.value)}
          />
        </label>

        <div className="field field-action">
          <span>&nbsp;</span>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy ? 'Submitting…' : '+ Register Part'}
          </button>
        </div>
      </form>
    </section>
  );
}
