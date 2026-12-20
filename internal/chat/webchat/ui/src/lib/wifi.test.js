import assert from 'node:assert/strict';
import test from 'node:test';

import { typedAddress, wifiPayload } from './wifi.js';

test('the WIFI payload escapes what would break it', () => {
  assert.equal(wifiPayload({ ssid: 'a;b', psk: 'p:"q' }), 'WIFI:T:WPA;S:a\\;b;P:p\\:\\"q;;');
  assert.equal(wifiPayload({ ssid: 'open' }), 'WIFI:T:nopass;S:open;;');
});

test('the typed address is the open guest link without its scheme', () => {
  assert.equal(typedAddress('http://10.42.0.1/join'), '10.42.0.1/join');
  assert.equal(typedAddress('http://party.example:8080/'), 'party.example:8080');
});

test('a link nobody can type gives no address', () => {
  assert.equal(typedAddress('http://10.42.0.1/join?t=cd9a506fe151fe35406a43cf7e05e7e2'), '');
  assert.equal(typedAddress(undefined), '');
  assert.equal(typedAddress('not a url'), '');
});
