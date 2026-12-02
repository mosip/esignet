import redirectOnError from '../../helpers/redirectOnError';
import openIDConnectService from '../../services/openIDConnectService';

jest.mock('../../services/openIDConnectService');

describe('redirectOnError', () => {
  const originalLocation = window.location;
  const hash = Buffer.from(JSON.stringify({ transactionId: 't1' })).toString(
    'base64'
  );

  beforeEach(() => {
    delete window.location;
    window.location = {
      href: `http://localhost/authorize?state=mockState&nonce=mockNonce#${hash}`,
      replace: jest.fn(),
    };
  });

  afterAll(() => {
    window.location = originalLocation;
  });

  const redirectTo = (redirectUri) => {
    openIDConnectService.mockImplementation(() => ({
      getRedirectUri: () => redirectUri,
    }));
    redirectOnError('access_denied', 'Denied');
    expect(window.location.replace).toHaveBeenCalledTimes(1);
    return new URL(window.location.replace.mock.calls[0][0]);
  };

  it('starts a query when the redirect URI has none', () => {
    const url = redirectTo('https://client.example/cb');
    expect(url.origin + url.pathname).toBe('https://client.example/cb');
    expect(url.searchParams.get('state')).toBe('mockState');
    expect(url.searchParams.get('error')).toBe('access_denied');
    expect(url.searchParams.get('error_description')).toBe('Denied');
  });

  it('keeps the query already in the redirect URI', () => {
    const url = redirectTo('https://client.example/cb?foo=bar');
    expect(url.searchParams.get('foo')).toBe('bar');
    expect(url.searchParams.get('state')).toBe('mockState');
    expect(url.searchParams.get('error')).toBe('access_denied');
  });

  it('does not redirect when there is no redirect URI', () => {
    openIDConnectService.mockImplementation(() => ({
      getRedirectUri: () => undefined,
    }));
    redirectOnError('access_denied', 'Denied');
    expect(window.location.replace).not.toHaveBeenCalled();
  });
});
