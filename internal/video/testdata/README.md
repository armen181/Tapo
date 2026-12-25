# Test media

`sample.ts` — 4 s of ffmpeg's test pattern as H.264 in MPEG-TS, 160x120,
15 fps, a keyframe every 15 frames, no B-frames (like the Tapo cameras):

    ffmpeg -f lavfi -i testsrc=size=160x120:rate=15 -t 4 -c:v libx264 \
      -profile:v high -pix_fmt yuv420p -g 15 -bf 0 -f mpegts sample.ts
