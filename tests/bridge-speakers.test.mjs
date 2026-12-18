import { test } from 'node:test';
import assert from 'node:assert/strict';
import { attributedBridgeSpeakers, bridgeVoiceBindings, sonyDownlinkAssignments, subscribedSonyBindings } from '../src/bridge-speakers.js';
import { partyMemberPresentation } from '../src/party-presentation.js';

function announcement(account_id, mid, msid) {
    const user = { account_id };
    return bridgeVoiceBindings({
        users: [user],
        medias: [{ user, media_records: [{ media_identifier: 'voice_chat', mid }], msids: [msid] }],
    });
}

test('with three party members, only the matching remote avatar lights up', () => {
    const bindings = [...announcement('200', '3', 'stream-b'), ...announcement('100', '2', 'stream-a')];
    const readOverlay = sources => {
        const speaking = [...attributedBridgeSpeakers(sources, bindings)];
        return ['100', '200'].filter(id => partyMemberPresentation({ id }, undefined, {
            active: true, connected: true, speaking,
        }).speaking);
    };
    assert.deepEqual(readOverlay([{ mid: '2' }]), ['100']);
    assert.deepEqual(readOverlay([{ stream: 'stream-b' }]), ['200']);
    assert.deepEqual(readOverlay([{ mid: '3' }, { mid: '2' }]), ['100', '200']);
});

test('empty identifiers as seen in Sony announcements give no attribution', () => {
    const bindings = [...announcement('100', '', ''), ...announcement('200', '', '')];
    assert.deepEqual([...attributedBridgeSpeakers([{ mid: '2' }, { mid: '3' }], bindings)], []);
});

test('conflicting MID and stream claims give no attribution', () => {
    const bindings = [...announcement('100', '2', 'stream-a'), ...announcement('200', '3', 'stream-b')];
    assert.deepEqual([...attributedBridgeSpeakers([{ mid: '2', stream: 'stream-b' }], bindings)], []);
});

test('Sony streamless track IDs identify both remote speakers even with empty user-table media IDs', () => {
    const offer = [
        'v=0',
        'm=audio 9 UDP/TLS/RTP/SAVPF 111', 'a=mid:0', 'a=recvonly',
        'm=audio 9 UDP/TLS/RTP/SAVPF 111', 'a=mid:2', 'a=sendonly', 'a=msid:- peerA', 'a=ssrc:123 cname:a',
        'm=audio 9 UDP/TLS/RTP/SAVPF 111', 'a=mid:3', 'a=sendonly', 'a=msid:- peerB', 'a=ssrc:456 cname:b',
    ].join('\r\n');
    const downlinks = sonyDownlinkAssignments(offer);
    const accounts = new Map([['peerB', ['200']], ['peerA', ['100']]]);
    const bindings = subscribedSonyBindings(downlinks, ['peerB', 'peerA'], accounts);
    bindings.push(...announcement('100', '', ''), ...announcement('200', '', ''));
    const speakers = sources => [...attributedBridgeSpeakers(sources, bindings)];
    assert.deepEqual(speakers([{ mid: '3', ssrc: 456 }]), ['200']);
    assert.deepEqual(speakers([{ mid: '2', ssrc: 123 }]), ['100']);
    assert.deepEqual(speakers([{ mid: '3', ssrc: 456 }, { mid: '2', ssrc: 123 }]), ['200', '100']);
    assert.deepEqual(speakers([{ mid: '2', ssrc: 456 }, { mid: '3' }]), []);
    assert.equal(subscribedSonyBindings(downlinks, ['peerB'], accounts).length, 1);
    accounts.set('peerB', ['200', '300']);
    assert.deepEqual(subscribedSonyBindings(downlinks, ['peerB'], accounts), []);
});
