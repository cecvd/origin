#!/usr/bin/env bash
set -euo pipefail

INPUT_DIR="${INPUT_DIR:-input}"
MEDIA_DIR="${MEDIA_DIR:-media}"
CHUNK_DURATION="${CHUNK_DURATION:-4}"
BITRATES=(500 1000 2000 4000)

if ! command -v ffmpeg >/dev/null 2>&1; then
  echo "error: ffmpeg is required but not installed" >&2
  exit 1
fi

if ! command -v ffprobe >/dev/null 2>&1; then
  echo "error: ffprobe is required but not installed" >&2
  exit 1
fi

if [[ ! -d "$INPUT_DIR" ]]; then
  echo "error: input directory '$INPUT_DIR' does not exist" >&2
  exit 1
fi

# Collect supported video files in deterministic lexical order.
mapfile -t inputs < <(
  find "$INPUT_DIR" -maxdepth 1 -type f \
    \( -iname '*.mp4' -o -iname '*.mkv' -o -iname '*.mov' -o -iname '*.avi' \
       -o -iname '*.webm' -o -iname '*.m4v' -o -iname '*.ts' \) \
    | sort
)

if [[ ${#inputs[@]} -eq 0 ]]; then
  echo "error: no input video files found in '$INPUT_DIR'" >&2
  exit 1
fi

width_for_bitrate() {
  case "$1" in
    500) echo 640 ;;
    1000) echo 854 ;;
    2000) echo 1280 ;;
    4000) echo 1920 ;;
    *) echo "error: unsupported bitrate $1" >&2; exit 1 ;;
  esac
}

audio_kbps_for_bitrate() {
  case "$1" in
    500) echo 64 ;;
    1000) echo 96 ;;
    2000) echo 128 ;;
    4000) echo 128 ;;
    *) echo 96 ;;
  esac
}

mkdir -p "$MEDIA_DIR"

idx=0
for src in "${inputs[@]}"; do
  idx=$((idx + 1))
  video_id=$(printf "v%03d" "$idx")
  echo "Encoding ${src} -> ${MEDIA_DIR}/${video_id}"

  has_audio=0
  if [[ -n "$(ffprobe -v error -select_streams a:0 -show_entries stream=index -of csv=p=0 "$src" 2>/dev/null)" ]]; then
    has_audio=1
  fi

  for bitrate in "${BITRATES[@]}"; do
    out_dir="${MEDIA_DIR}/${video_id}/${bitrate}"
    mkdir -p "$out_dir"

    max_w=$(width_for_bitrate "$bitrate")
    buf_k=$((bitrate * 2))

    # Avoid upscaling while keeping even width/height required by libx264 + yuv420p.
    vf="scale='trunc(min(${max_w},iw)/2)*2':-2"

    audio_args=(-an)
    if [[ "$has_audio" -eq 1 ]]; then
      ab=$(audio_kbps_for_bitrate "$bitrate")
      audio_args=(-c:a aac -b:a "${ab}k" -ac 2)
    fi

    echo "  -> ${bitrate} kbps (max width ${max_w})"
    ffmpeg -hide_banner -loglevel error -y \
      -i "$src" \
      -map 0:v:0 \
      $(if [[ "$has_audio" -eq 1 ]]; then echo "-map 0:a:0"; fi) \
      -vf "$vf" \
      -c:v libx264 \
      -preset veryfast \
      -profile:v main \
      -pix_fmt yuv420p \
      -b:v "${bitrate}k" \
      -maxrate "${bitrate}k" \
      -bufsize "${buf_k}k" \
      -sc_threshold 0 \
      -force_key_frames "expr:gte(t,n_forced*${CHUNK_DURATION})" \
      "${audio_args[@]}" \
      -f hls \
      -hls_time "$CHUNK_DURATION" \
      -hls_playlist_type vod \
      -hls_segment_type fmp4 \
      -hls_flags independent_segments \
      -hls_fmp4_init_filename "init.mp4" \
      -hls_segment_filename "${out_dir}/chunk_%d.m4s" \
      "${out_dir}/playlist.m3u8"
  done
done

echo "Done. Encoded ${idx} video(s) into ${MEDIA_DIR}."
