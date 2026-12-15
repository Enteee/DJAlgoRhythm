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
