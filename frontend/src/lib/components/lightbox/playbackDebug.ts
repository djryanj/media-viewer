/**
 * On-screen playback statistics, also reported to the server log. Attached to
 * the video only when the server runs with PLAYBACK_DEBUG=true.
 */
export function playbackDebug(video: HTMLVideoElement) {
    const box = document.createElement('pre');
    box.dataset.testid = 'playback-debug';
    box.style.cssText =
        'position:absolute;top:56px;left:4px;z-index:50;margin:0;padding:4px;' +
        'font:11px/1.3 monospace;color:#0f0;background:rgba(0,0,0,.6);pointer-events:none';
    video.parentElement?.appendChild(box);

    let presented = 0;
    let frameHandle = 0;
    const onFrame = () => {
        presented++;
        frameHandle = video.requestVideoFrameCallback(onFrame);
    };
    if (video.requestVideoFrameCallback) frameHandle = video.requestVideoFrameCallback(onFrame);

    let last = { time: performance.now(), presented: 0, dropped: 0, total: 0 };
    let worst = '';

    function source() {
        const src = video.currentSrc;
        if (!src) return 'none';
        if (src.startsWith('blob:')) return 'hls';
        return decodeURIComponent(src.split('/').pop() ?? '');
    }

    function report(event: string) {
        const q = video.getVideoPlaybackQuality?.();
        const now = performance.now();
        const secs = (now - last.time) / 1000;
        const dropped = q?.droppedVideoFrames ?? 0;
        const total = q?.totalVideoFrames ?? 0;

        const ranges: string[] = [];
        let ahead = 0;
        for (let i = 0; i < video.buffered.length; i++) {
            const start = video.buffered.start(i);
            const end = video.buffered.end(i);
            ranges.push(`${start.toFixed(0)}-${end.toFixed(0)}`);
            if (video.currentTime >= start && video.currentTime <= end)
                ahead = end - video.currentTime;
        }

        const stats: Record<string, string> = {
            ev: event,
            src: source(),
            t: video.currentTime.toFixed(1),
            rate: String(video.playbackRate),
            ready: String(video.readyState),
            ahead: ahead.toFixed(1),
            buf: ranges.join(','),
            drop: String(dropped),
            total: String(total)
        };
        if (event === 'tick') {
            stats.ddrop = String(dropped - last.dropped);
            stats.dtotal = String(total - last.total);
            stats.fps = ((presented - last.presented) / secs).toFixed(1);
            last = { time: now, presented, dropped, total };
            if (dropped > 0 && Number(stats.ddrop) > 0)
                worst = `last drop at ${stats.t}s @${stats.rate}x (+${stats.ddrop})`;
            box.textContent =
                `${stats.src}\nt=${stats.t} ${stats.rate}x fps=${stats.fps}\n` +
                `dropped ${dropped}/${total} (+${stats.ddrop})\n` +
                `ahead ${stats.ahead}s ready ${stats.ready}\n${worst}`;
        }
        fetch(`/api/playback-debug?${new URLSearchParams(stats)}`).catch(() => {});
    }

    const events = [
        'loadstart',
        'loadedmetadata',
        'seeking',
        'seeked',
        'playing',
        'pause',
        'waiting',
        'stalled',
        'ratechange',
        'error'
    ];
    const onEvent = (e: Event) => report(e.type);
    events.forEach((name) => video.addEventListener(name, onEvent));
    const timer = setInterval(() => {
        if (!video.paused) report('tick');
    }, 1000);

    return () => {
        clearInterval(timer);
        if (frameHandle) video.cancelVideoFrameCallback(frameHandle);
        events.forEach((name) => video.removeEventListener(name, onEvent));
        box.remove();
    };
}
