import { afterEach, vi } from 'vitest';
import { cleanup } from '@testing-library/react';

class ResizeObserverMock {
  callback: ResizeObserverCallback;
  constructor(callback: ResizeObserverCallback) { this.callback = callback; }
  observe(target: Element) {
    if (target.classList.contains('virtual-index-scroll') || target.classList.contains('virtual-shard-scroll')) {
      const rect = target.getBoundingClientRect();
      queueMicrotask(() => this.callback([{ target, contentRect: rect } as ResizeObserverEntry], this as unknown as ResizeObserver));
    }
  }
  unobserve() {}
  disconnect() {}
}
vi.stubGlobal('ResizeObserver', ResizeObserverMock);
vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => setTimeout(() => callback(performance.now()), 0));
vi.stubGlobal('cancelAnimationFrame', (id: number) => clearTimeout(id));
Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get() { return this.classList.contains('virtual-index-scroll') || this.classList.contains('virtual-shard-scroll') ? 620 : 0; } });
Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, get() { return this.classList.contains('virtual-index-scroll') || this.classList.contains('virtual-shard-scroll') ? 1000 : 0; } });
HTMLElement.prototype.getBoundingClientRect = function () {
  const height = this.classList.contains('virtual-index-scroll') || this.classList.contains('virtual-shard-scroll') ? 620 : this.classList.contains('virtual-index-row') ? 44 : this.classList.contains('virtual-shard-row') ? 42 : 0;
  return { x: 0, y: 0, top: 0, left: 0, right: 1000, bottom: height, width: 1000, height, toJSON() {} } as DOMRect;
};
afterEach(() => { cleanup(); vi.clearAllMocks(); });
