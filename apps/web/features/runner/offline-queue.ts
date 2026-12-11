"use client";

import type { SaveAnswerRequest } from "./api";

/**
 * Answers waiting to reach the server, kept in IndexedDB so a lost
 * connection, a crash or a refresh never loses them (FR-11). Items replay
 * in the order they were written; each keeps its Idempotency-Key, so a save
 * that reached the server before the connection dropped is not written twice.
 */
export interface QueuedSave {
  seq?: number;
  attemptId: string;
  moduleId: string;
  questionId: string;
  key: string;
  body: SaveAnswerRequest;
  queuedAt: number;
}

const DB_NAME = "assessment-runner";
const STORE = "saves";

let dbPromise: Promise<IDBDatabase | null> | null = null;

function openDb(): Promise<IDBDatabase | null> {
  if (typeof indexedDB === "undefined") return Promise.resolve(null);
  dbPromise ??= new Promise((resolve) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore(STORE, { keyPath: "seq", autoIncrement: true });
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => resolve(null); // private mode etc.: fall back to memory
  });
  return dbPromise;
}

const memory: QueuedSave[] = [];
let memorySeq = 0;

function tx<T>(db: IDBDatabase, mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    const req = fn(db.transaction(STORE, mode).objectStore(STORE));
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

export async function enqueue(item: QueuedSave): Promise<number> {
  const db = await openDb();
  if (!db) {
    const seq = ++memorySeq;
    memory.push({ ...item, seq });
    return seq;
  }
  return Number(await tx(db, "readwrite", (s) => s.add(item)));
}

/** Queued saves of one attempt, oldest first. */
export async function pending(attemptId: string): Promise<QueuedSave[]> {
  const db = await openDb();
  const all = db ? await tx<QueuedSave[]>(db, "readonly", (s) => s.getAll()) : [...memory];
  return all.filter((i) => i.attemptId === attemptId).sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
}

export async function remove(seq: number): Promise<void> {
  const db = await openDb();
  if (!db) {
    const i = memory.findIndex((m) => m.seq === seq);
    if (i >= 0) memory.splice(i, 1);
    return;
  }
  await tx(db, "readwrite", (s) => s.delete(seq));
}
