export function optionalReadUnavailable(request, response, code) {
  if (request.method() !== 'GET' || response.status() !== 404) return false;
  const url = new URL(request.url());
  if (url.search) return false;
  return (url.pathname === '/api/v1/auth/demo' && code === 'unsupported_command') ||
    (url.pathname === '/api/v1/portal/cases/access' && code === 'not_found');
}
