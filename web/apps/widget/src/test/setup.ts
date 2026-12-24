import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/preact';
import { afterAll, afterEach } from 'vitest';

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// Preact runs effects after paint, up to 35 ms later; wait for them before jsdom goes away,
// or the last one throws "document is not defined" and fails the run.
afterAll(() => new Promise((resolve) => setTimeout(resolve, 100)));
