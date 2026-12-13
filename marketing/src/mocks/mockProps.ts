import { en } from "../content/en";
import type { SiteCopy } from "../content/types";
import { columns, keyPrefix, newRow, rowObject, rows, sheetPath, tab, writeBody } from "./demo";

const heroCycle = [2, 1, 3];
const heroRequests = heroCycle.map((i) => `GET …/sheets/${tab}/rows/${rows[i]![0]}`);

export function mockProps(m: SiteCopy["mocks"]) {
  return {
    hero: {
      columns: [...columns],
      rows,
      cycle: heroCycle,
      requests: heroRequests,
      status: "200",
      scopes: ["sheets:read"],
      alt: m.heroAlt,
    },
    write: {
      copy: {
        fields: columns.map((label) => ({ label, value: writeBody[label] })),
        submit: m.submit,
        status: "201",
        writable: m.writable,
        request: `POST ${sheetPath}/rows`,
        idempotency: "Idempotency-Key: 7f3c…",
        alt: m.writeAlt,
      },
      columns: [...columns],
      rows,
      newRow,
    },
    key: {
      copy: {
        name: m.keyName,
        scopes: [
          { id: "sheets:read", checked: true },
          { id: "sheets:write", checked: false },
          { id: "cache:purge", checked: false },
        ],
        shownOnce: m.shownOnce,
        expires: m.keyExpires,
        alt: m.keysAlt,
      },
      prefix: keyPrefix,
    },
    cache: {
      purge: m.purge,
      fromCache: m.fromCache,
      fromGoogle: m.fromGoogle,
      ttl: m.ttl,
      alt: m.cacheAlt,
    },
    drive: { files: m.files, access: m.access, alt: m.trustAlt },
    picker: { label: m.pickFromDrive, file: m.files.find((f) => f.picked)!.name },
    publish: { tab, writable: m.writable },
    fetch: { request: `GET …/sheets/${tab}`, status: "200", row: rowObject(0) },
  };
}

const p = mockProps(en.mocks);
export const heroCopy = p.hero;
export const writeProps = p.write;
export const writeCopy = p.write.copy;
export const keyProps = p.key;
export const keyCopy = p.key.copy;
export const cacheCopy = p.cache;
export const driveCopy = p.drive;
export const pickerCopy = p.picker;
export const fetchCopy = p.fetch;
export const publishCopy = p.publish;
export function playgroundFor(c: SiteCopy) {
  return {
    copy: {
      base: c.query.base,
      auth: c.query.auth,
      presetLabel: c.query.presetLabel,
      operatorsLabel: c.query.operatorsLabel,
      operators: c.query.operators,
      note: c.query.note,
      alt: c.mocks.queryAlt,
      presets: c.query.presets,
    },
    columns: [...columns],
    rows,
  };
}
export const playgroundProps = playgroundFor(en);
export const playgroundCopy = playgroundProps.copy;
