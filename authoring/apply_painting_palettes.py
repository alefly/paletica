#!/usr/bin/env python3
"""Map original painting studies to confirmed in-game paint recipes."""
import json,sys,math,colorsys
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
sys.path.insert(0,str(ROOT/'scripts'))
from palette_recipes import load_catalog,lab,delta_e
rows=load_catalog()
manifest=json.loads((ROOT/'resources/levels.json').read_text())
for level in manifest['levels'][1:]:
 swatches=json.loads((ROOT/'authoring/masters'/f'{level["id"]}.quantized.json').read_text())
 candidates=[r for r in rows if (2 if level['number']<4 else 3)<=len(r['pigments'])<=(3 if level['number']<4 else 4)]
 selected=[];colors=[];provenance=[]
 for sw in sorted(swatches,key=lambda s:-s['pixels']):
  if not sw['regions']:continue
  reference=sw['reference'];ref=lab(reference);C=math.hypot(ref[1],ref[2])
  if level['number']==2 and sw['id']=='shade_08':reference='#BFA67E';ref=lab(reference);C=math.hypot(ref[1],ref[2])
  possible=[r for r in candidates if all(delta_e(r['lab'],old['lab'])>3.05 for old in selected)]
  def score(row):
   l=row['lab'];chroma=math.hypot(l[1],l[2]);return delta_e(ref,l)+.7*max(0,chroma-C)+.018*sum(row['recipe'])
  if level['number']==5 and ref[0]<43:
   # Keep deep forest / metal on a cool blue-green axis, not purple.
   restrained=[]
   for row in possible:
    h,s,v=colorsys.rgb_to_hsv(*[int(row['target'][i:i+2],16)/255 for i in (1,3,5)])
    if .25<h<.72 and row['lab'][0]<59:restrained.append(row)
   if restrained:possible=restrained
  row=min(possible,key=score);selected.append(row)
  colors.append({'id':sw['id'],'target':row['target'],'pigments':row['pigments'],'recipe':row['recipe'],'regions':sw['regions']})
  provenance.append({'id':sw['id'],'reference':sw['reference'],'designReference':reference,'deltaE00':round(delta_e(lab(sw['reference']),row['lab']),3),**{k:v for k,v in row.items() if k!='lab'}})
 level['colors']=colors
 (ROOT/'authoring'/f'{level["id"]}_palette.json').write_text(json.dumps(provenance,indent=2)+'\n',encoding='utf-8',newline='\n')
 im=json.loads((ROOT/'resources'/level['image']['url']).read_text());mapping={id:c['target'] for c in colors for id in c['regions']}
 # A full-canvas underpaint closes subpixel joins of independently smoothed areas.
 bg=max(swatches,key=lambda s:s['pixels']);bgcolor=next(c for c in colors if c['id']==bg['id'])
 if not any(reg['id']=='underpainting' for reg in im['regions']):
  im['regions'].insert(0,{'id':'underpainting','d':'M0 0H1000V1000H0Z','strokeAngle':0 if level['number']<4 else 90,'strokeWidth':54})
 bgcolor['regions'].insert(0,'underpainting');mapping['underpainting']=bgcolor['target']
 (ROOT/'resources'/level['image']['url']).write_text(json.dumps(im,indent=2)+'\n',encoding='utf-8',newline='\n')
 svg='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000" width="1000" height="1000">'+''.join(f'<path d="{reg["d"]}" fill="{mapping[reg["id"]]}"/>' for reg in im['regions'])+'</svg>'
 (ROOT/'docs/previews'/f'{level["id"]}.svg').write_text(svg,encoding='utf-8')
 print(level['number'],level['id'],len(colors),'shades',len(im['regions']),'regions')
(ROOT/'resources/levels.json').write_text(json.dumps(manifest,indent=2)+'\n',encoding='utf-8',newline='\n')
