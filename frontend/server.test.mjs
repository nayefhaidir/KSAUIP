import {describe, expect, it} from 'vitest';
import {createApiProxyTarget} from './server.mjs';

const apiOrigin = new URL('http://api.internal:8080');

describe('API proxy request target validation', () => {
  it.each([
    '//attacker.example/api/v1/health',
    '///attacker.example/api/v1/health',
    'http://attacker.example/api/v1/health',
    '\\\\attacker.example\\api\\v1\\health',
    '/\\attacker.example/api/v1/health',
  ])('rejects non-origin-form target %s', (requestTarget) => {
    expect(createApiProxyTarget(requestTarget, apiOrigin)).toBeNull();
  });

  it('keeps API path and query on the configured upstream origin', () => {
    const target = createApiProxyTarget('/api/v1/employees?q=sample&page=2', apiOrigin);
    expect(target?.origin).toBe(apiOrigin.origin);
    expect(target?.pathname).toBe('/api/v1/employees');
    expect(target?.search).toBe('?q=sample&page=2');
  });

  it('allows the health endpoint through the configured upstream', () => {
    expect(createApiProxyTarget('/health', apiOrigin)?.href).toBe('http://api.internal:8080/health');
  });
});
