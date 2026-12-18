// A server notification describes a relay. Only the local channel's open
// event and a fresh announcement can establish that a replacement is usable.
export function sonyPeerRelay(event, localPeer) {
    const payload = event.payload ?? event;
    const remote = payload.peer;
    const relay = payload.dataChannel ?? remote?.dataChannel;
    const id = remote?.peerId;
    const sid = typeof relay?.sid === "number" || /^\d+$/.test(relay?.sid ?? "") ? Number(relay.sid) : NaN;
    if (typeof id !== "string" || !/^[A-Za-z0-9_-]{1,128}$/.test(id) || id === localPeer ||
        relay?.label !== `${localPeer}_0` || !Number.isInteger(sid) || sid < 0 || sid >= 65535 ||
        ![0, 1, 128, 129].includes(relay.channelType))
        return;
    return { id, sid, relay };
}

export function controlPublicationRefresh(entry, now) {
    if (entry.replacingOpenChannel) {
        entry.replacingOpenChannel = false;
        entry.republishAt = now + 500;
    }
}

export function bridgePublicationRequest(peers, subscribed, controlPeers, subscription, now) {
    const rosterChanged = JSON.stringify(peers) !== JSON.stringify(subscribed);
    if (!rosterChanged && subscription === "pending")
        return;

    const announced = peers.map(id => controlPeers.get(id)).filter(entry =>
        entry?.channel.readyState === "open" && entry.republishAt !== undefined);
    if (!rosterChanged && !announced.some(entry => entry.republishAt <= now))
        return;

    return {
        peers,
        // An ordinary roster update also republishes to every eligible peer.
        announced,
    };
}
