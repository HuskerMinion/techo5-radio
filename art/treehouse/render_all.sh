#!/bin/sh
# Render every raw image for the treehouse art (GPU 0 only, OptiX), then post-process.
set -e
cd "$(dirname "$0")"
BL=${BLENDER:-$HOME/.local/opt/blender-5.3.1-linux-x64/blender}
SAMPLES=${SAMPLES:-512}
export CUDA_VISIBLE_DEVICES=0
mkdir -p out tex
../dial/.venv/bin/python make_textures.py
: > out/times.txt
for size in show5 show8 spot; do
  for variant in idle playing needle; do
    start=$(date +%s.%N)
    nice -n 10 "$BL" -b --factory-startup --python scene.py -- \
      --size $size --variant $variant --samples $SAMPLES --freq 88.0 \
      --out "$PWD/out/raw_${size}_${variant}.png" >"out/log_${size}_${variant}.txt" 2>&1
    end=$(date +%s.%N)
    echo "$size $variant $(echo "$end - $start" | bc) s" | tee -a out/times.txt
  done
done
nice -n 10 "$BL" -b --factory-startup --python scene.py -- --size show8 --variant playing --samples 1 \
  --blend "$PWD/treehouse.blend" --norender 1 --out "$PWD/out/x.png" >/dev/null 2>&1 || true
../dial/.venv/bin/python post.py
