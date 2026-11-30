import test from 'node:test';
import assert from 'node:assert/strict';
import {
  filterParts,
  formatSpecs,
  buildRegisterPayload,
  shortTxId,
  formatTimestamp,
} from './helpers.js';

const sampleParts = [
  {
    typeId: 'ENG',
    elementId: 'ENG-100',
    ownerOrg: 'TelephelyBudapestMSP',
    mileageKm: 90000,
    fuelType: 'Diesel',
  },
  {
    typeId: 'TRN',
    elementId: 'TRN-200',
    ownerOrg: 'TelephelyGyorMSP',
    gearCount: 6,
    transmissionType: 'Manual',
  },
  {
    typeId: 'BRK',
    elementId: 'BRK-300',
    ownerOrg: 'TelephelyBudapestMSP',
    brakeType: 'Ceramic',
    padThicknessMm: 12,
  },
];

test('filterParts filters by type, search query, and ownership', () => {
  assert.equal(filterParts(sampleParts, { typeFilter: 'ALL', search: '', onlyOwned: false, myOrgMsp: 'TelephelyBudapestMSP' }).length, 3);
  assert.equal(filterParts(sampleParts, { typeFilter: 'ENG', search: '', onlyOwned: false, myOrgMsp: 'TelephelyBudapestMSP' }).length, 1);
  assert.equal(filterParts(sampleParts, { typeFilter: 'ALL', search: '200', onlyOwned: false, myOrgMsp: 'TelephelyBudapestMSP' })[0].elementId, 'TRN-200');
  assert.equal(filterParts(sampleParts, { typeFilter: 'ALL', search: '', onlyOwned: true, myOrgMsp: 'TelephelyBudapestMSP' }).length, 2);
});

test('formatSpecs formats the 2 type-specific fields cleanly for each part type', () => {
  assert.equal(formatSpecs(sampleParts[0]), '90,000 km · Diesel');
  assert.equal(formatSpecs(sampleParts[1]), '6 gears · Manual');
  assert.equal(formatSpecs(sampleParts[2]), 'Ceramic · 12 mm');
});

test('buildRegisterPayload includes only relevant type-specific fields', () => {
  const eng = buildRegisterPayload({
    typeId: 'ENG',
    elementId: ' ENG-001 ',
    mileageKm: '85000',
    fuelType: 'Petrol',
    gearCount: '6',
    transmissionType: 'Manual',
    brakeType: 'Disc',
    padThicknessMm: '11',
    description: 'New unit',
  });
  assert.deepEqual(eng, {
    typeId: 'ENG',
    elementId: 'ENG-001',
    mileageKm: 85000,
    fuelType: 'Petrol',
    description: 'New unit',
  });

  const brk = buildRegisterPayload({
    typeId: 'BRK',
    elementId: 'BRK-010',
    brakeType: 'Ceramic',
    padThicknessMm: '14',
    description: '',
  });
  assert.deepEqual(brk, {
    typeId: 'BRK',
    elementId: 'BRK-010',
    brakeType: 'Ceramic',
    padThicknessMm: 14,
    description: '',
  });
});

test('shortTxId and formatTimestamp produce readable values', () => {
  assert.equal(shortTxId('abcdef1234567890abcdef'), 'abcdef12…cdef');
  assert.equal(shortTxId('short'), 'short');
  assert.equal(formatTimestamp('2026-11-25T16:23:21Z'), '2026-11-25 16:23:21 UTC');
  assert.equal(formatTimestamp(''), '—');
});
