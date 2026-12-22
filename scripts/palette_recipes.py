#!/usr/bin/env python3
"""Select reference colors and verify recipes against the owner's CSV catalogs."""
import argparse
import csv
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ALLOWED = {'white','lemon','yellow','orange','red','magenta','violet','ultramarine','phthalo_blue','cerulean','phthalo_green','black'}
REFERENCES = {'sky':'#7291BD','moon_lavender':'#B09AC0','moon_shadow':'#9A98BF','rose_cloud':'#E6BCCA','crescent_peach':'#FCD5CE','crescent_light':'#FFF3E2'}


def lab(value):
    rgb = [int(value[i:i+2], 16)/255 for i in (1,3,5)]
    r,g,b = [c/12.92 if c <= .04045 else ((c+.055)/1.055)**2.4 for c in rgb]
    xyz = [(.4124564*r+.3575761*g+.1804375*b)/.95047,
           .2126729*r+.7151522*g+.0721750*b,
           (.0193339*r+.1191920*g+.9503041*b)/1.08883]
    x,y,z = [v**(1/3) if v>216/24389 else (24389/27*v+16)/116 for v in xyz]
    return (116*y-16, 500*(x-y), 200*(y-z))


def delta_e(a,b):
    """CIEDE2000, kL=kC=kH=1. Sharma/Wu/Dalal (2005)."""
    rad = math.pi/180
    c1,c2 = math.hypot(a[1],a[2]),math.hypot(b[1],b[2])
    cm=(c1+c2)/2;g=.5*(1-math.sqrt(cm**7/(cm**7+25**7)))
    a1,a2=(1+g)*a[1],(1+g)*b[1]
    cp1,cp2=math.hypot(a1,a[2]),math.hypot(a2,b[2])
    h1,h2=(math.degrees(math.atan2(a[2],a1))%360,math.degrees(math.atan2(b[2],a2))%360)
    dl=b[0]-a[0];dc=cp2-cp1;dh=h2-h1
    if cp1*cp2==0: dh=0
    elif dh>180+1e-12: dh-=360
    elif dh< -180-1e-12: dh+=360
    dH=2*math.sqrt(cp1*cp2)*math.sin(dh*rad/2)
    lm=(a[0]+b[0])/2;cm=(cp1+cp2)/2;hm=h1+h2
    if cp1*cp2:
        if abs(h1-h2)<=180+1e-12: hm/=2
        elif hm<360: hm=(hm+360)/2
        else: hm=(hm-360)/2
    t=1-.17*math.cos((hm-30)*rad)+.24*math.cos(2*hm*rad)+.32*math.cos((3*hm+6)*rad)-.20*math.cos((4*hm-63)*rad)
    sl=1+.015*(lm-50)**2/math.sqrt(20+(lm-50)**2);sc=1+.045*cm;sh=1+.015*cm*t
    theta=30*math.exp(-((hm-275)/25)**2)
    rt=-2*math.sqrt(cm**7/(cm**7+25**7))*math.sin(2*theta*rad)
    l,c,h=dl/sl,dc/sc,dH/sh
    return math.sqrt(max(0,l*l+c*c+h*h+rt*c*h))


def load_catalog():
    rows=[]
    for file in sorted((ROOT/'authoring/palettes').glob('colors_*.csv')):
        with file.open(encoding='utf-8-sig',newline='') as stream:
            for number,record in enumerate(csv.DictReader(stream),2):
                pigments=record['pigments'].split();recipe=[int(n) for n in record['recipe'].split()]
                target=record['HEX'].upper()
                if len(target)!=7 or target[0]!='#': raise ValueError(f'{file.name}:{number}: invalid HEX')
                int(target[1:],16)
                if not 2<=len(pigments)<=5 or len(pigments)!=len(recipe) or not set(pigments)<=ALLOWED or min(recipe)<1 or sum(recipe)>30:
                    raise ValueError(f'{file.name}:{number}: invalid API recipe')
                rows.append({'target':target,'pigments':pigments,'recipe':recipe,'source':file.name,'row':number,'lab':lab(target)})
    if not rows: raise ValueError('No recipe catalogs found')
    return rows


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--suggest',action='store_true',help='Print nearest CSV recipes for the moon reference palette; do not edit files')
    parser.add_argument('--levels',type=Path,default=ROOT/'resources/levels.json')
    args=parser.parse_args();rows=load_catalog()
    if args.suggest:
        result=[]
        for id,reference in REFERENCES.items():
            wanted=lab(reference)
            best=min(rows,key=lambda row:(delta_e(wanted,row['lab']),len(row['pigments']),sum(row['recipe']),row['source']))
            result.append({'id':id,'reference':reference,'deltaE00':round(delta_e(wanted,best['lab']),4),**{k:v for k,v in best.items() if k!='lab'}})
        print(json.dumps(result,indent=2))
        return
    available={(row['target'],tuple(row['pigments']),tuple(row['recipe'])) for row in rows}
    count=0
    for level in json.loads(args.levels.read_text(encoding='utf-8'))['levels']:
        for color in level['colors']:
            if (color['target'].upper(),tuple(color['pigments']),tuple(color['recipe'])) not in available:
                raise ValueError(f'{level["id"]}/{color["id"]}: HEX and recipe are not an exact row in the supplied CSV files')
            count+=1
    print(f'PASS: {count} level colors match exact HEX/pigments/recipe rows from {len(rows)} supplied records')


if __name__=='__main__':
    main()
