// Base prefix utility for supporting deployments at non-root paths
// The base prefix is injected by the server into window.TASKCAFE_BASE_PREFIX

declare global {
  interface Window {
    TASKCAFE_BASE_PREFIX?: string;
  }
}

/**
 * Gets the base prefix from the server-injected global variable.
 * Falls back to "/" if not set.
 */
export function getBasePrefix(): string {
  // eslint-disable-next-line no-underscore-dangle
  return window.TASKCAFE_BASE_PREFIX || '/';
}

/**
 * Gets the base prefix for use as BrowserRouter basename.
 * Returns undefined for "/" (default) to avoid issues with trailing slashes.
 */
export function getBasename(): string | undefined {
  const prefix = getBasePrefix();
  if (prefix === '/') {
    return undefined;
  }
  // Remove trailing slash for basename
  return prefix.endsWith('/') ? prefix.slice(0, -1) : prefix;
}

/**
 * Prepends the base prefix to an API URL path.
 * If the URL already starts with the base prefix, it's returned unchanged.
 * @param url - The API path (e.g., "/auth/login")
 * @returns The prefixed URL (e.g., "/my_service/auth/login")
 */
export function prefixApiUrl(url: string): string {
  const prefix = getBasePrefix();
  
  // If prefix is just "/", return the URL as-is
  if (prefix === '/') {
    return url;
  }
  
  // Ensure URL starts with /
  const normalizedUrl = url.startsWith('/') ? url : `/${url}`;
  
  // Don't double-prefix
  if (normalizedUrl.startsWith(prefix)) {
    return normalizedUrl;
  }
  
  // Combine prefix (which ends with /) with URL (removing leading /)
  return prefix + normalizedUrl.slice(1);
}
