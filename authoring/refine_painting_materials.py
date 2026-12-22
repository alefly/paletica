#!/usr/bin/env python3
"""Preserve recognizable details after broad-colour tracing; use confirmed recipes."""
import json,sys,math
from pathlib import Path
ROOT=Path(__file__).resolve().parent.parent
sys.path.insert(0,str(ROOT/'scripts'))
from palette_recipes import load_catalog,lab,delta_e
rows=load_catalog();manifest=json.loads((ROOT/'resources/levels.json').read_text())
def write(path,data):path.write_text(json.dumps(data,indent=2)+'\n',encoding='utf-8',newline='\n')
def ellipse(x,y,rx,ry):
 k=.552285
 return f'M{x+rx} {y} C{x+rx} {y+k*ry} {x+k*rx} {y+ry} {x} {y+ry} C{x-k*rx} {y+ry} {x-rx} {y+k*ry} {x-rx} {y} C{x-rx} {y-k*ry} {x-k*rx} {y-ry} {x} {y-ry} C{x+k*rx} {y-ry} {x+rx} {y-k*ry} {x+rx} {y}Z'
for level in manifest['levels'][1:]:
 image=json.loads((ROOT/'resources'/level['image']['url']).read_text());colors={c['id']:c for c in level['colors']}
 def detail(color,id,d,angle,width):
  image['regions']=[reg for reg in image['regions'] if reg['id']!=id]
  if id not in colors[color]['regions']:colors[color]['regions'].append(id)
  image['regions'].append({'id':id,'d':d,'strokeAngle':angle,'strokeWidth':width})
 if level['number']==3:
  c=colors['shade_04'];row=next(row for row in rows if row['target']=='#005288' and len(row['pigments'])==2)
  c.update({k:row[k] for k in ['target','pigments','recipe']})
  c=colors['shade_08'];others=[lab(other['target']) for other in level['colors'] if other['id']!=c['id']]
  options=[row for row in rows if 2<=len(row['pigments'])<=3 and all(delta_e(row['lab'],old)>3.05 for old in others)]
  row=min(options,key=lambda row:delta_e(row['lab'],lab('#9CA9BC')))
  c.update({k:row[k] for k in ['target','pigments','recipe']})
  for i,(x,y,rx) in enumerate([(790,350,6),(644,96,3),(198,157,3)]):
   detail('shade_04',f'duck_eye_{i+1}',ellipse(x,y,rx,rx*1.08),90,3)
 if level['number']==5:
  # The reference's shaded tree belongs to the forest shadow, not a cobalt field.
  if 'shade_04' in colors:
   colors['shade_11']['regions']+=colors['shade_04']['regions']
   level['colors']=[c for c in level['colors'] if c['id']!='shade_04'];colors.pop('shade_04')
  detail('shade_11','lamp_post','M700 374 L710 374 L711 1000 L698 1000Z',90,6)
  detail('shade_11','lamp_cap','M620 242 L672 207 L728 203 L789 239 L780 249 L629 251Z',0,14)
  detail('shade_11','lamp_frame','M645 245 L767 242 L743 376 L669 375Z M657 254 L678 363 L734 363 L755 252Z',90,7)
  detail('shade_11','lamp_center_rail','M706 248 L715 248 L712 368 L704 368Z',90,4)
  for reg in image['regions']:
   if reg['id']=='shade_03_area_091':reg['label']=[691,285]
   if reg['id']=='shade_06_area_088':reg['label']=[645,282]
 # Keep the recipe provenance synchronized with the actual public catalogue.
 provenance=json.loads((ROOT/'authoring'/f'{level["id"]}_palette.json').read_text())
 provenance=[p for p in provenance if p['id'] in colors]
 for p in provenance:
  c=colors[p['id']];row=next(row for row in rows if row['target']==c['target'] and row['pigments']==c['pigments'] and row['recipe']==c['recipe'])
  p.update({k:row[k] for k in row if k!='lab'});p['deltaE00']=round(delta_e(lab(p['reference']),row['lab']),3)
 write(ROOT/'authoring'/f'{level["id"]}_palette.json',provenance)
 write(ROOT/'resources'/level['image']['url'],image)
 mapping={id:c['target'] for c in level['colors'] for id in c['regions']}
 svg='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000" width="1000" height="1000">'+''.join(f'<path d="{reg["d"]}" fill="{mapping[reg["id"]]}"/>' for reg in image['regions'])+'</svg>'
 (ROOT/'docs/previews'/f'{level["id"]}.svg').write_text(svg,encoding='utf-8')
write(ROOT/'resources/levels.json',manifest)
