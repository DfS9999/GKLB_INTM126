export const PART_TYPES = [
  { id: 'ENG', label: 'Engine' },
  { id: 'TRN', label: 'Transmission' },
  { id: 'BRK', label: 'Brake System' },
];

export const TYPE_FIELDS = {
  ENG: [
    { key: 'mileageKm', label: 'Mileage (km)', type: 'number', min: 0, placeholder: '85000' },
    { key: 'fuelType', label: 'Fuel Type', placeholder: 'Diesel / Petrol / Hybrid' },
  ],
  TRN: [
    { key: 'gearCount', label: 'Gear Count', type: 'number', min: 1, placeholder: '6' },
    { key: 'transmissionType', label: 'Transmission Type', placeholder: 'Manual / Automatic / DCT' },
  ],
  BRK: [
    { key: 'brakeType', label: 'Brake Type', placeholder: 'Disc / Ceramic' },
    { key: 'padThicknessMm', label: 'Pad Thickness (mm)', type: 'number', min: 0, placeholder: '12' },
  ],
};

export function filterParts(parts, { typeFilter = 'ALL', search = '', onlyOwned = false, myOrgMsp = '' }) {
  const q = search.trim().toLowerCase();
  return (parts || []).filter((p) => {
    if (typeFilter && typeFilter !== 'ALL' && p.typeId !== typeFilter) return false;
    if (onlyOwned && myOrgMsp && p.ownerOrg !== myOrgMsp) return false;
    if (q) {
      const hay = `${p.typeId} ${p.elementId} ${p.ownerOrg} ${p.lastEvent?.description || ''}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
}

export function formatSpecs(part) {
  if (!part) return '—';
  switch (part.typeId) {
    case 'ENG': {
      const km = typeof part.mileageKm === 'number' ? `${part.mileageKm.toLocaleString('en-US')} km` : '0 km';
      return `${km} · ${part.fuelType || '—'}`;
    }
    case 'TRN': {
      const gears = part.gearCount ? `${part.gearCount} gears` : '— gears';
      return `${gears} · ${part.transmissionType || '—'}`;
    }
    case 'BRK': {
      const pad = `${part.padThicknessMm ?? 0} mm`;
      return `${part.brakeType || '—'} · ${pad}`;
    }
    default:
      return '—';
  }
}

export function buildRegisterPayload(form) {
  const payload = {
    typeId: form.typeId,
    elementId: String(form.elementId || '').trim(),
    description: String(form.description || '').trim(),
  };

  for (const field of TYPE_FIELDS[form.typeId] || []) {
    payload[field.key] =
      field.type === 'number'
        ? Number.parseInt(form[field.key], 10) || 0
        : String(form[field.key] || '').trim();
  }
  return payload;
}

export function shortTxId(txId) {
  if (!txId) return '—';
  if (txId.length <= 14) return txId;
  return `${txId.slice(0, 8)}…${txId.slice(-4)}`;
}

export function formatTimestamp(iso) {
  if (!iso) return '—';
  return iso.replace('T', ' ').replace('Z', ' UTC');
}
