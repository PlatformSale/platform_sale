import { describe, expect, it } from 'vitest';

import { getCookie, getCSRFToken } from './csrf';

describe('CSRF cookie helpers', () => {
  it('reads a cookie value', () => {
    document.cookie = 'csrf=plain-token';

    expect(getCookie('csrf')).toBe('plain-token');
  });

  it('prefers __Host-csrf over csrf', () => {
    document.cookie = '__Host-csrf=host-token; Secure; Path=/';
    document.cookie = 'csrf=plain-token';

    expect(getCSRFToken()).toBe('host-token');
  });

  it('falls back to csrf when __Host-csrf is absent', () => {
    document.cookie = 'csrf=plain-token';

    expect(getCSRFToken()).toBe('plain-token');
  });

  it('returns undefined when no csrf cookie exists', () => {
    expect(getCSRFToken()).toBeUndefined();
  });
});
