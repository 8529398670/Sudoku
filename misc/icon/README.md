# App icon sources

- `icon.svg` -- the icon, used at every size: favicon.svg, favicon.ico (16/32/48) and the 192/512 PNGs.
- `icon-square.svg` -- the same without rounded corners, for `apple-touch-icon.png` (iOS rounds it).

Regenerate (from the repo root, needs rsvg-convert and ImageMagick):

```bash
for s in 16 32 48; do rsvg-convert -w $s -h $s misc/icon/icon.svg -o /tmp/f$s.png; done
magick /tmp/f16.png /tmp/f32.png /tmp/f48.png static/favicon.ico
cp misc/icon/icon.svg static/favicon.svg
rsvg-convert -w 180 -h 180 misc/icon/icon-square.svg -o static/apple-touch-icon.png
rsvg-convert -w 192 -h 192 misc/icon/icon.svg -o static/icon-192.png
rsvg-convert -w 512 -h 512 misc/icon/icon.svg -o static/icon-512.png
rsvg-convert -w 512 -h 512 misc/icon/icon.svg -o static/icon.png
```
