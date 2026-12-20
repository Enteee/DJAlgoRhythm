// The WIFI: payload phones understand when they scan a network QR code.
//
// The format is a de-facto standard (originally ZXing's): backslash, semicolon,
// comma, colon and double quote are escaped with a backslash in both the SSID
// and the password, or a password containing one of them silently fails to join.

/** @param {string} value */
function escape(value) {
  return value.replace(/([\\;,:"])/g, '\\$1');
}

/**
 * @param {{ssid: string, psk?: string}} wifi
 * @returns {string}
 */
export function wifiPayload(wifi) {
  if (!wifi.psk) {
    return `WIFI:T:nopass;S:${escape(wifi.ssid)};;`;
  }

  return `WIFI:T:WPA;S:${escape(wifi.ssid)};P:${escape(wifi.psk)};;`;
}

/**
 * The chat's address as someone would type it into a browser, from the guest
 * link: no scheme, no trailing slash. Empty when the link carries a token (a
 * room without open join), which nobody can be expected to type.
 *
 * @param {string | undefined} guestLink
 * @returns {string}
 */
export function typedAddress(guestLink) {
  if (!guestLink) return '';

  let url;
  try {
    url = new URL(guestLink);
  } catch {
    return '';
  }
  if (url.search || url.hash) return '';

  return (url.host + url.pathname).replace(/\/+$/, '');
}
