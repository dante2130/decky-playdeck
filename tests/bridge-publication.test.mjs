import assert from 'node:assert/strict';
import { test } from 'node:test';
import { bridgePublicationRequest, controlPublicationRefresh, sonyPeerRelay } from '../src/bridge-publication.js';

const peers = ['igor', 'pavel'];

test('a restored peer relay republishes to both listeners after its announcement and any in-flight request', () => {
    const pavel = { channel: { readyState: 'connecting' }, replacingOpenChannel: true };
    const controls = new Map([['pavel', pavel]]);
    assert.deepEqual(bridgePublicationRequest(peers, undefined, controls, undefined, 0)?.peers, peers);
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'accepted', 100), undefined);
    pavel.channel.readyState = 'open';
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'accepted', 200), undefined);
    controlPublicationRefresh(pavel, 200);
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'accepted', 699), undefined);
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'pending', 700), undefined);
    const refresh = bridgePublicationRequest(peers, peers, controls, 'accepted', 800);
    assert.deepEqual(refresh, { peers, announced: [pavel] });
    for (const entry of refresh.announced)
        entry.republishAt = undefined;
    controlPublicationRefresh(pavel, 850);
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'accepted', 2000), undefined);
});

test('a roster update covers recovered members, while closed and departed relays do not trigger a refresh', () => {
    const pavel = { channel: { readyState: 'open' }, republishAt: 2000 };
    const igor = { channel: { readyState: 'closed' }, republishAt: 1000 };
    const departed = { channel: { readyState: 'open' }, republishAt: 1000 };
    const controls = new Map([['pavel', pavel], ['igor', igor], ['departed', departed]]);
    assert.equal(bridgePublicationRequest(peers, peers, controls, 'accepted', 1500), undefined);
    assert.deepEqual(bridgePublicationRequest(peers, ['departed'], controls, 'pending', 1500),
        { peers, announced: [pavel] });
});

test('a single refresh covers two replacement channels announced in the same window', () => {
    const pavel = { channel: { readyState: 'open' }, republishAt: 1500 };
    const igor = { channel: { readyState: 'open' }, republishAt: 1600 };
    const controls = new Map([['pavel', pavel], ['igor', igor]]);
    assert.deepEqual(bridgePublicationRequest(peers, peers, controls, 'accepted', 1500),
        { peers, announced: [igor, pavel] });
});

test('Sony nested data-channel events identify the relay but an unrelated label does not', () => {
    const relay = { label: 'local_0', sid: '42', channelType: 1, reliabilityParameter: 0 };
    const event = { payload: { peer: { peerId: 'pavel', dataChannel: relay } } };
    assert.deepEqual(sonyPeerRelay(event, 'local'), { id: 'pavel', sid: 42, relay });
    assert.equal(sonyPeerRelay(event, 'other'), undefined);
});
