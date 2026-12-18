// A relay control channel binds the user table to a bridge peer. Only explicit
// media identifiers from that table can bind one of its users to a downlink.
export function bridgeVoiceBindings(peer) {
    const accountId = user => typeof user?.account_id === "string" && /^\d+$/.test(user.account_id)
        ? user.account_id.replace(/^0+(?=\d)/, "") : undefined;
    const users = new Set((Array.isArray(peer.users) ? peer.users : []).map(accountId));
    const bindings = [];
    for (const media of Array.isArray(peer.medias) ? peer.medias : []) {
        const account = accountId(media?.user);
        if (!account || !users.has(account) || !Array.isArray(media.media_records) ||
            !media.media_records.some(record => record?.media_identifier === "voice_chat"))
            continue;
        const mids = media.media_records.filter(record => record?.media_identifier === "voice_chat")
            .map(record => record.mid);
        const streams = media.media_records.every(record => record?.media_identifier === "voice_chat") &&
            Array.isArray(media.msids) ? media.msids : [];
        bindings.push({ account, mids, streams });
    }
    return bindings;
}

export function attributedBridgeSpeakers(sources, bindings) {
    const speakers = new Set();
    for (const { mid, stream, ssrc } of sources) {
        const claims = bindings.filter(binding =>
            (mid && binding.mid === mid && binding.ssrc === ssrc) ||
            (mid && binding.mids?.includes(mid)) ||
            (stream && stream !== "-" && binding.streams?.includes(stream)));
        const accounts = new Set(claims.map(binding => binding.account));
        if (accounts.size === 1)
            speakers.add(claims[0].account);
    }
    return speakers;
}

// Sony's streamless downlinks declare the publishing bridge peer as the
// track ID: a=msid:- <bridge peer ID>. Verify the packet's MID and SSRC too.
export function sonyDownlinkAssignments(offer) {
    const assignments = [];
    for (const section of offer.split(/(?=^m=)/m)) {
        if (!section.startsWith("m=audio ") || !/^a=sendonly\r?$/m.test(section))
            continue;
        const mids = [...section.matchAll(/^a=mid:([^\s]+)\r?$/gm)];
        const msids = [...section.matchAll(/^a=msid:([^\r\n]*)/gm)];
        if (mids.length !== 1 || msids.length !== 1)
            continue;
        const mid = mids[0][1];
        const peer = /^- ([A-Za-z0-9_-]{1,128})$/.exec(msids[0][1])?.[1];
        const sources = new Set([...section.matchAll(/^a=ssrc:(\d+) /gm)].map(match => Number(match[1])));
        if (mid && peer && sources.size === 1) {
            const [ssrc] = sources;
            if (ssrc > 0 && ssrc <= 0xffffffff)
                assignments.push({ mid, ssrc, peer });
        }
    }
    return assignments;
}

export function subscribedSonyBindings(downlinks, subscribed, peerAccounts) {
    return downlinks.flatMap(source => {
        const accounts = peerAccounts.get(source.peer);
        return subscribed.includes(source.peer) && accounts?.length === 1
            ? [{ ...source, account: accounts[0] }]
            : [];
    });
}
