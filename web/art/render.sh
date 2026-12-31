#!/usr/bin/env bash
# Renders every picture of neZha on the website.
set -euo pipefail
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

render() { blender -b --factory-startup -P nezha.py -- "$@" >/dev/null; }

render stand smirk 1100 32 "$work/stand.png"
render throw grin 1100 32 "$work/throw.png"
render ride grin 1100 32 "$work/ride.png"
render hoop smirk 1000 32 "$work/hoop.png"
render head grin 420 32 "$work/grin.png"
render head lost 420 32 "$work/lost.png"
render wheel smirk 500 32 "$work/wheel.png"
for name in stand throw ride hoop wheel grin lost; do
    magick "$work/$name.png" -define webp:method=6 -quality 88 "$name.webp"
done

# the head from every side he looks to, five across and three down
looks=()
for pitch in -16 0 16; do
    for yaw in -34 -17 0 17 34; do looks+=("$yaw,$pitch"); done
done
render head smirk 420 32 "$work/look.png" "${looks[@]}"
magick montage "$work"/look-{0..14}.png -tile 5x3 -geometry 420x420+0+0 -background none -define webp:method=6 -quality 88 look.webp

# the films he plays as the page scrolls
for film in throw:15:31 ride:17:35; do
    IFS=: read -r name half last <<< "$film"
    mkdir -p "$work/$name" "$name"
    render "film:$name" "0:$half" 1200 20 "$work/$name" &
    first=$!
    render "film:$name" "$((half + 1)):$last" 1200 20 "$work/$name"
    wait "$first"
    for frame in "$work/$name"/*.png; do
        magick "$frame" -define webp:method=6 -define webp:alpha-quality=80 -quality 74 "$name/$(basename "$frame" .png).webp"
    done
done
