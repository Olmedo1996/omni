// The browser's side of a WhatsApp call (spec 0069 §6): the agent's microphone and speaker,
// connected straight to Meta's media servers with WebRTC. omni only carries the session
// descriptions; the voice never goes through it.

export interface MediaDeps {
  createPeer(): RTCPeerConnection;
  microphone(): Promise<MediaStream>;
}

export const browserMedia: MediaDeps = {
  // No STUN or TURN server: Meta's side has public addresses, and the browser's checks reach it
  // through the agent's network as they are.
  createPeer: () => new RTCPeerConnection(),
  microphone: () => navigator.mediaDevices.getUserMedia({ audio: true, video: false }),
};

/** The microphone was refused or is missing. */
export class MicrophoneError extends Error {
  constructor() {
    super('calls: no microphone');
    this.name = 'MicrophoneError';
  }
}

/** How long to wait for the network candidates before answering with what there is. */
const GATHER_MS = 3000;

export class CallSession {
  private peer: RTCPeerConnection | null = null;
  private mic: MediaStream | null = null;

  constructor(private readonly deps: MediaDeps = browserMedia) {}

  /** Opens the microphone and answers the customer's offer; the answer goes to omni. */
  async answer(offer: string, onRemote: (stream: MediaStream) => void): Promise<string> {
    try {
      this.mic = await this.deps.microphone();
    } catch {
      throw new MicrophoneError();
    }
    const peer = this.deps.createPeer();
    this.peer = peer;
    for (const track of this.mic.getTracks()) peer.addTrack(track, this.mic);
    peer.ontrack = (e) => {
      const [stream] = e.streams;
      if (stream) onRemote(stream);
    };
    await peer.setRemoteDescription({ type: 'offer', sdp: offer });
    await peer.setLocalDescription(await peer.createAnswer());
    await gathered(peer);
    const sdp = peer.localDescription?.sdp;
    if (!sdp) throw new Error('calls: no local description');
    return sdp;
  }

  setMuted(muted: boolean): void {
    for (const track of this.mic?.getAudioTracks() ?? []) track.enabled = !muted;
  }

  close(): void {
    this.peer?.close();
    for (const track of this.mic?.getTracks() ?? []) track.stop();
    this.peer = null;
    this.mic = null;
  }
}

function gathered(peer: RTCPeerConnection): Promise<void> {
  if (peer.iceGatheringState === 'complete') return Promise.resolve();
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      peer.removeEventListener('icegatheringstatechange', check);
      resolve();
    };
    const check = () => {
      if (peer.iceGatheringState === 'complete') done();
    };
    const timer = setTimeout(done, GATHER_MS);
    peer.addEventListener('icegatheringstatechange', check);
  });
}
