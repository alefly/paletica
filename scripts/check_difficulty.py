#!/usr/bin/env python3
"""Check the authoring policy in docs/DIFFICULTY.md; one level is a picture."""
import argparse
import json
import math
from pathlib import Path

def limits(number):
    if number == 1: return 6, 2, 3, 10
    if number <= 3: return 10, 2, 3, 30
    if number <= 7: return 15, 3, 4, 30
    if number <= 12: return 25, 4, 5, 30
    if number <= 20: return 35, 4, 5, 30
    return 50, 4, 5, 30

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--levels', type=Path, default=Path(__file__).resolve().parent.parent/'resources/levels.json')
    args = parser.parse_args()
    levels = json.loads(args.levels.read_text(encoding='utf-8'))['levels']
    for level in levels:
        image_path = args.levels.parent / level['image']['url']
        image = json.loads(image_path.read_text(encoding='utf-8'))
        for region in image['regions']:
            for field in ('strokeAngle', 'strokeWidth'):
                value = region.get(field)
                assert type(value) in (int, float) and math.isfinite(value), f"{level['id']}/{region['id']}: missing or invalid {field}"
            assert region['strokeWidth'] > 0, f"{level['id']}/{region['id']}: brush width"
        count, minimum, maximum, portions = limits(level['number'])
        assert 2 <= len(level['colors']) <= count, f"{level['id']}: too many shades"
        for color in level['colors']:
            paints = color['pigments']; recipe = color['recipe']
            if level['number'] == 1 and len(paints) == 3:
                assert 'white' in paints, f"{level['id']}/{color['id']}: third pigment must be white"
            assert minimum <= len(paints) <= maximum and len(set(paints)) == len(paints), f"{level['id']}/{color['id']}: pigment count"
            assert len(paints) == len(recipe) and all(type(n) is int and n > 0 for n in recipe) and sum(recipe) <= portions, f"{level['id']}/{color['id']}: recipe portions"
    print(f'PASS: {len(levels)} pictures satisfy the difficulty policy')

if __name__ == '__main__':
    main()
