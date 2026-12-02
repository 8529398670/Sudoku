# App icon sources

- `icon.svg` -- the full icon (192/512 PNGs).
- `icon-square.svg` -- the same without rounded corners, for `apple-touch-icon.png` (iOS rounds it).
- `icon-small.svg` -- a digit-free version for 16-48 px; served as `favicon.svg` and packed into `favicon.ico`.

Regenerate (from the repo root, needs rsvg-convert and ImageMagick):

```bash
for s in 16 32 48; do rsvg-convert -w $s -h $s misc/icon/icon-small.svg -o /tmp/f$s.png; done
magick /tmp/f16.png /tmp/f32.png /tmp/f48.png static/favicon.ico
cp misc/icon/icon-small.svg static/favicon.svg
rsvg-convert -w 180 -h 180 misc/icon/icon-square.svg -o static/apple-touch-icon.png
rsvg-convert -w 192 -h 192 misc/icon/icon.svg -o static/icon-192.png
rsvg-convert -w 512 -h 512 misc/icon/icon.svg -o static/icon-512.png
```
