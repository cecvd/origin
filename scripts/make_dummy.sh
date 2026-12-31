#!/usr/bin/env bash
set -euo pipefail

MEDIA_DIR="${MEDIA_DIR:-media}"
NUM_VIDEOS="${NUM_VIDEOS:-5}"
NUM_CHUNKS="${NUM_CHUNKS:-30}"
CHUNK_DURATION="${CHUNK_DURATION:-4}"
INIT_SIZE_BYTES="${INIT_SIZE_BYTES:-1024}"
BITRATES=(500 1000 2000 4000)

mkdir -p "$MEDIA_DIR"

echo "Generating dummy catalog in $MEDIA_DIR (${NUM_VIDEOS} videos x ${#BITRATES[@]} bitrates x ${NUM_CHUNKS} chunks, ${CHUNK_DURATION}s each)..."

for ((v = 1; v <= NUM_VIDEOS; v++)); do
  video_id=$(printf "v%03d" "$v")

  for bitrate in "${BITRATES[@]}"; do
    out_dir="${MEDIA_DIR}/${video_id}/${bitrate}"
    mkdir -p "$out_dir"

    # Exact byte size for a chunk: (bitrate_kbps * 1000 bits/s * duration_s) / 8 bits/byte
    # 500 -> 250000, 1000 -> 500000, 2000 -> 1000000, 4000 -> 2000000 bytes
    chunk_bytes=$((bitrate * 1000 * CHUNK_DURATION / 8))

    # Generate dummy init segment for fragmented MP4 contract compatibility
    head -c "$INIT_SIZE_BYTES" /dev/zero > "${out_dir}/init.mp4"

    playlist="${out_dir}/playlist.m3u8"
    {
      echo "#EXTM3U"
      echo "#EXT-X-VERSION:7"
      echo "#EXT-X-TARGETDURATION:${CHUNK_DURATION}"
      echo "#EXT-X-MEDIA-SEQUENCE:0"
      echo "#EXT-X-PLAYLIST-TYPE:VOD"
      echo "#EXT-X-MAP:URI=\"init.mp4\""
    } > "$playlist"

    for ((c = 0; c < NUM_CHUNKS; c++)); do
      chunk_name="chunk_${c}.m4s"
      head -c "$chunk_bytes" /dev/zero > "${out_dir}/${chunk_name}"
      printf "#EXTINF:%d.000000,\n%s\n" "$CHUNK_DURATION" "$chunk_name" >> "$playlist"
    done

    echo "#EXT-X-ENDLIST" >> "$playlist"
  done
done

echo "Done. Generated ${NUM_VIDEOS} videos under ${MEDIA_DIR}."
