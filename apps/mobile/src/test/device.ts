import { DatabaseSync, type SQLInputValue } from 'node:sqlite';

/** Máy giả cho test: SQLite thật trong bộ nhớ thay expo-sqlite, giữ nguyên qua "khởi động lại app". */
export interface Device {
  db: DatabaseSync;
  user: string;
  htx: string;
  generation: number;
}

export const newDevice = (): Device => ({
  db: new DatabaseSync(':memory:'),
  user: 'u1',
  htx: 'h1',
  generation: 0,
});

export function sqliteModule(device: () => Device) {
  const all = (sql: string, p: SQLInputValue[]) =>
    device()
      .db.prepare(sql)
      .all(...p);
  const run = (sql: string, p: SQLInputValue[]) =>
    device()
      .db.prepare(sql)
      .run(...p);
  const connection = {
    execAsync: (sql: string) => Promise.resolve(device().db.exec(sql)),
    runAsync: (sql: string, ...p: SQLInputValue[]) => Promise.resolve(run(sql, p)),
    getAllAsync: (sql: string, ...p: SQLInputValue[]) => Promise.resolve(all(sql, p)),
    getFirstAsync: (sql: string, ...p: SQLInputValue[]) => Promise.resolve(all(sql, p)[0] ?? null),
    runSync: (sql: string, ...p: SQLInputValue[]) => run(sql, p),
    getAllSync: (sql: string, ...p: SQLInputValue[]) => all(sql, p),
    withTransactionSync: (task: () => void) => {
      device().db.exec('BEGIN');
      try {
        task();
        device().db.exec('COMMIT');
      } catch (err) {
        device().db.exec('ROLLBACK');
        throw err;
      }
    },
  };
  return { openDatabaseAsync: () => Promise.resolve(connection) };
}

/** Thay ./session: người đang đăng nhập là device.user, thuộc HTX device.htx. */
export const sessionModule = (device: () => Device) => ({
  getUserId: () => device().user,
  getHtxId: () => device().htx,
  getUserName: () => 'Nguyễn Văn A',
  sessionGeneration: () => device().generation,
  loadSession: () =>
    Promise.resolve(
      device().user
        ? { user: { id: device().user }, memberships: [{ htxId: device().htx }] }
        : null,
    ),
});
