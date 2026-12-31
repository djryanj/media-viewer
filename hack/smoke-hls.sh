#!/bin/sh
# smoke-hls.sh — check HLS transcoding on whatever encoder this machine has.
#
# Starts a throwaway server (temporary database, cache and generated videos, so
# nothing real is read or changed), then checks the lite rendition and a normal
# transcode: segment lengths, timestamps across encoder restarts, resolution,
# bit rate, and which encoder actually did the work.
#
# Run it where the server runs, so it sees the same GPU:
#   docker exec <container> sh -s < hack/smoke-hls.sh
#   kubectl exec -i <pod> -c media-viewer -- sh -s < hack/smoke-hls.sh
#
# Environment:
#   GPU_ACCEL  passed to the server (auto, nvidia, vaapi, none)
#   EXPECT     fail unless this encoder does the work: nvenc, vaapi or x264
#   APP_DIR    directory holding the media-viewer binary (default /app)
#   PORT_HLS   port for the throwaway server (default 18080)
set -u

APP_DIR=${APP_DIR:-/app}
PORT_HLS=${PORT_HLS:-18080}
BASE=http://127.0.0.1:$PORT_HLS
SECONDS_LONG=60
SEGMENTS=30
T=$(mktemp -d)
SERVER=""
FAILED=0

cleanup() {
    [ -n "$SERVER" ] && kill "$SERVER" 2>/dev/null
    [ -n "${KEEP:-}" ] && echo "kept $T" || rm -rf "$T"
}
trap cleanup EXIT INT TERM

ok() { echo "  ok    $*"; }
fail() {
    echo "  FAIL  $*"
    FAILED=1
}

mkdir -p "$T/media" "$T/db" "$T/cache" "$T/out"

echo "generating sample videos..."
# A heavy 1080x1080 H.264 file for the lite stream, and an MPEG-4 one that has
# to be transcoded at its own size.
ffmpeg -nostdin -v error -f lavfi -i testsrc2=size=1080x1080:rate=30 -f lavfi -i sine \
    -t $SECONDS_LONG -vf noise=alls=20:allf=t -c:v libx264 -preset ultrafast \
    -b:v 20M -pix_fmt yuv420p -c:a aac "$T/media/heavy.mp4" || exit 1
ffmpeg -nostdin -v error -f lavfi -i testsrc2=size=640x480:rate=30000/1001 -f lavfi -i sine \
    -t $SECONDS_LONG -c:v mpeg4 -q:v 5 -c:a aac "$T/media/old.mp4" || exit 1

(cd "$APP_DIR" && PORT=$PORT_HLS MEDIA_DIR="$T/media" DATABASE_DIR="$T/db" CACHE_DIR="$T/cache" \
    METRICS_ENABLED=false LOG_LEVEL=debug exec ./media-viewer) </dev/null >"$T/server.log" 2>&1 &
SERVER=$!

i=0
until wget -q -O /dev/null "$BASE/livez" 2>/dev/null; do
    i=$((i + 1))
    if [ $i -gt 60 ]; then
        echo "server did not start:"
        tail -20 "$T/server.log"
        exit 1
    fi
    sleep 1
done

CREDENTIALS='{"password":"smoke-test-only"}'
wget -q -O /dev/null --header 'Content-Type: application/json' --post-data "$CREDENTIALS" "$BASE/api/auth/setup" 2>/dev/null
COOKIE=$(wget -S -O /dev/null --header 'Content-Type: application/json' --post-data "$CREDENTIALS" \
    "$BASE/api/auth/login" 2>&1 | sed -n 's/^ *[Ss]et-[Cc]ookie: *\([^;]*\).*/\1/p' | head -1)
[ -n "$COOKIE" ] || { echo "login failed"; exit 1; }

get() { wget -q -T 90 -O "$2" --header "Cookie: $COOKIE" "$BASE$1"; }

# session <file> <extra JSON> -> session id
session() {
    wget -q -O - --header "Cookie: $COOKIE" --header 'Content-Type: application/json' \
        --post-data "{\"path\":\"$1\"$2}" "$BASE/api/hls/session" |
        sed -n 's/.*"sessionId":"\([^"]*\)".*/\1/p'
}

# packets <stream> <pts_time|dts_time> <file>: one number per line. Some
# ffprobe versions add blank lines and trailing commas.
packets() {
    ffprobe -v error -select_streams "$1" -show_entries "packet=$2" -of csv=p=0 "$3" |
        sed -n 's/^\([0-9][0-9.]*\).*/\1/p'
}

# timestamps <stream> <dir>: every segment, in order, must move forward.
timestamps() {
    n=0
    while [ $n -lt $SEGMENTS ]; do
        packets "$1" dts_time "$2/$n.ts" | sed "s/^/$n /"
        n=$((n + 1))
    done | awk 'NR > 1 && $2 <= prev { bad++; if (!at) at = $1; if (prev - $2 > by) by = prev - $2 }
                { prev = $2 }
                END { printf "%d %d %.3f", bad, at, by }'
}

# check <name> <file> <extra JSON> <expected width>
check() {
    echo "$1"
    out="$T/out/$2"
    mkdir -p "$out"
    id=$(session "$2" "$3")
    [ -n "$id" ] || { fail "no session"; return; }

    get "/api/hls/$id/playlist.m3u8" "$out/playlist.m3u8"
    listed=$(grep -c '^#EXTINF' "$out/playlist.m3u8")
    [ "$listed" = $SEGMENTS ] && ok "playlist lists all $SEGMENTS segments at once" ||
        fail "playlist lists $listed segments, want $SEGMENTS"

    start=$(date +%s)
    # Start, jump near the end, then go back: each jump restarts the encoder,
    # so the finished set of segments joins several runs.
    missing=0
    for n in 0 1 25 26 12 13 $(seq 0 $((SEGMENTS - 1))); do
        [ -s "$out/$n.ts" ] && continue
        get "/api/hls/$id/seg$n.ts" "$out/$n.ts" || missing=$((missing + 1))
    done
    took=$(($(date +%s) - start))
    [ $missing = 0 ] && ok "all segments served" || { fail "$missing segments missing"; return; }

    restarts=$(grep -c "restarting session $id" "$T/server.log")
    [ "$restarts" -gt 0 ] && ok "encoder restarted on seek ($restarts times)" ||
        echo "  note  the encoder was too quick for a seek to restart it"

    worst=$(for n in $(seq 0 $((SEGMENTS - 2))); do
        packets v pts_time "$out/$n.ts" | sort -n | head -1
    done | awk 'NR > 1 { d = $1 - prev - 2; if (d < 0) d = -d; if (d > w) w = d } { prev = $1 } END { printf "%.3f", w }')
    awk -v w="$worst" 'BEGIN { exit !(w < 0.05) }' && ok "segments are 2 s apart (off by ${worst}s at most)" ||
        fail "segment spacing is off by up to ${worst}s"

    for stream in v a; do
        set -- "$1" "$2" "$3" "$4" $(timestamps $stream "$out")
        if [ "$5" = 0 ]; then
            ok "$stream timestamps move forward across every join"
        # A restarted AAC encoder starts with a priming frame, and the previous
        # run's last segment may run one frame over, about 23 ms each. hls.js
        # drops overlapping audio; more than two frames is a fault.
        elif [ $stream = a ] && awk -v by="$7" 'BEGIN { exit !(by <= 0.05) }'; then
            echo "  note  audio overlaps by ${7}s at $5 join(s) between encoder runs"
        else
            fail "$stream timestamps go backwards $5 times, by up to ${7}s, first in segment $6"
        fi
    done

    width=$(ffprobe -v error -select_streams v -show_entries stream=width -of csv=p=0 "$out/0.ts" | head -1 | tr -d ',')
    [ "$width" = "$4" ] && ok "width $width" || fail "width $width, want $4"

    mbit=$(cat "$out"/*.ts | wc -c | awk -v s=$SECONDS_LONG '{ printf "%.1f", $1 * 8 / s / 1000000 }')
    if [ -n "$3" ]; then
        awk -v m="$mbit" 'BEGIN { exit !(m < 5) }' && ok "bit rate $mbit Mbit/s" ||
            fail "bit rate $mbit Mbit/s, want under 5"
    else
        ok "bit rate $mbit Mbit/s"
    fi

    # x264 signs its output, which tells software encoding from hardware.
    # Search the raw video stream: MPEG-TS packet headers can split the string.
    if ffmpeg -nostdin -v error -i "$out/0.ts" -map 0:v -c copy -f h264 - 2>/dev/null |
        LC_ALL=C tr -d '\000' | LC_ALL=C tr '\001-\037\200-\377' '\n' | grep -q "x264 - core"; then
        used=x264
    else
        used=hardware
    fi
    ok "encoded by $used, ${SECONDS_LONG}s of video in about ${took}s"
    LAST_USED=$used
}

check "lite stream (heavy H.264 file)" heavy.mp4 ',"quality":"lite"' 720
check "normal transcode (MPEG-4 file)" old.mp4 '' 640

echo "server's view of the GPU:"
grep -Ei "GPU|NVENC|VA-API|retrying with CPU" "$T/server.log" | sed 's/^/        /' | head -12
if grep -q "retrying with CPU" "$T/server.log"; then
    fail "the hardware encoder failed and the server fell back to the CPU"
    grep -m1 -A8 "session .* failed" "$T/server.log" | sed 's/^/        /'
fi

case ${EXPECT:-} in
"") ;;
x264) [ "${LAST_USED:-}" = x264 ] || fail "expected software encoding" ;;
*)
    [ "${LAST_USED:-}" = hardware ] && grep -q "h264_$EXPECT" "$T/server.log" ||
        fail "expected the $EXPECT encoder"
    ;;
esac

[ $FAILED = 0 ] && echo PASS || echo FAIL
exit $FAILED
