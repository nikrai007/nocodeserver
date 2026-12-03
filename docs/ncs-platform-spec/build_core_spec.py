from pathlib import Path
from PIL import Image,ImageDraw,ImageFont
import re,zipfile,html
from xml.sax.saxutils import escape
ROOT=Path(__file__).resolve().parent
md=ROOT/'NCS-Core-Architecture-and-Agent-Guardrails.md'
fontpath='/System/Library/Fonts/Supplemental/Arial.ttf'
boldpath='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
font=ImageFont.truetype(fontpath,28);bold=ImageFont.truetype(boldpath,30)
flows=[]
# Render the exact Mermaid node/edge declarations using a layered layout.
import math
blocks=re.findall(r'```mermaid\n(.*?)```',md.read_text(),re.S)
for idx,block in enumerate(blocks):
 nodes=dict(re.findall(r'(\w+)\["([^"\n]+)"\]',block))
 edges=[]
 for line in block.splitlines():
  if '-->' in line:
   left,right=line.split('-->')
   edges.append((re.match(r'\s*(\w+)',left).group(1),re.match(r'\s*(\w+)',right).group(1)))
 levels={n:0 for n in nodes}
 for _ in nodes:
  for x,y in edges:levels[y]=max(levels[y],levels[x]+1)
 rows={}
 for n,l in levels.items():rows.setdefault(l,[]).append(n)
 W=1500;H=100+(max(rows)+1)*150
 im=Image.new('RGB',(W,H),'#f7f9fc');d=ImageDraw.Draw(im);boxes={}
 title=f'Core architecture / {idx+1:02}'
 flows.append((title,list(nodes.values())))
 d.text((40,20),title,font=bold,fill='#123047')
 for level,row in rows.items():
  slot=W/len(row)
  for j,n in enumerate(row):
   width=min(1100,slot-40);cx=slot*(j+.5);y=90+level*150
   boxes[n]=(cx-width/2,y,cx+width/2,y+100)
 for x,y in edges:
  bx=boxes[x];by=boxes[y];x1=(bx[0]+bx[2])/2;y1=bx[3];x2=(by[0]+by[2])/2;y2=by[1]
  d.line((x1,y1,x2,y2),fill='#6a8094',width=4)
  angle=math.atan2(y2-y1,x2-x1)
  d.polygon([(x2,y2),(x2-15*math.cos(angle-.5),y2-15*math.sin(angle-.5)),(x2-15*math.cos(angle+.5),y2-15*math.sin(angle+.5))],fill='#6a8094')
 for n,box in boxes.items():
  x1,y1,x2,y2=box;d.rounded_rectangle(box,14,fill='white',outline='#bed0de',width=2)
  lines=[];line=''
  for word in nodes[n].split():
   test=(line+' '+word).strip()
   if d.textlength(test,font=font)>x2-x1-30:lines.append(line);line=word
   else:line=test
  lines.append(line)
  for j,line in enumerate(lines):d.text(((x1+x2-d.textlength(line,font=font))/2,(y1+y2-len(lines)*33)/2+j*33),line,font=font,fill='#123047')
 im.save(ROOT/'assets'/f'core-flow-{idx+1:02}.png')

# DOCX generated as standards-based OOXML, using only the local Python standard library.
NS='http://schemas.openxmlformats.org/wordprocessingml/2006/main'
rels=[]; media=[]
def clean(s):return s.replace('**','').replace('`','')
def runs(text,bold=False):
 return '<w:r>'+('<w:rPr><w:b/></w:rPr>' if bold else '')+'<w:t xml:space="preserve">'+escape(clean(text))+'</w:t></w:r>'
def para(text='',style=None,extra='',bold=False):
 props=(f'<w:pStyle w:val="{style}"/>' if style else '')+extra
 return '<w:p><w:pPr>'+props+'</w:pPr>'+runs(text,bold)+'</w:p>'
def br():return '<w:p><w:r><w:br w:type="page"/></w:r></w:p>'
def picture(i):
 path=ROOT/'assets'/f'core-flow-{i:02}.png';w,h=Image.open(path).size
 cx=5486400;cy=int(cx*h/w)
 rid=f'rIdImg{i}';rels.append((rid,'http://schemas.openxmlformats.org/officeDocument/2006/relationships/image',f'media/core-flow-{i:02}.png'));media.append(path)
 return f'''<w:p><w:pPr><w:spacing w:before="100" w:after="160"/></w:pPr><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="{cx}" cy="{cy}"/><wp:docPr id="{i}" name="Flow {i}" descr="{escape(flows[i-1][0])}"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:nvPicPr><pic:cNvPr id="{i}" name="flow-{i:02}.png"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="{rid}"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="{cx}" cy="{cy}"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>'''
def table(lines):
 rows=[[clean(c.strip()) for c in l.strip().strip('|').split('|')] for l in lines]
 rows=[r for r in rows if not all(re.fullmatch(r'[: -]+',c or '-') for c in r)]
 n=len(rows[0]);width=9360;widths=([2700,6660] if n==2 else [1800,3780,3780] if n==3 else [width//n]*n)
 x='<w:tbl><w:tblPr><w:tblW w:w="9360" w:type="dxa"/><w:tblLayout w:type="fixed"/><w:tblBorders>'+''.join(f'<w:{s} w:val="single" w:sz="4" w:color="D9E2EB"/>' for s in ['top','left','bottom','right','insideH','insideV'])+'</w:tblBorders><w:tblCellMar><w:top w:w="90" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="90" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>'+''.join(f'<w:gridCol w:w="{v}"/>' for v in widths)+'</w:tblGrid>'
 for j,row in enumerate(rows):
  x+='<w:tr><w:trPr><w:cantSplit/>'+('<w:tblHeader/>' if j==0 else '')+'</w:trPr>'
  for k,c in enumerate(row):
   x+=f'<w:tc><w:tcPr><w:tcW w:w="{widths[k]}" w:type="dxa"/><w:shd w:val="clear" w:fill="'+('E6EFF5' if j==0 else ('F7F9FC' if j%2==0 else 'FFFFFF'))+'"/></w:tcPr>'+para(c,'TableText',bold=j==0)+'</w:tc>'
  x+='</w:tr>'
 return x+'</w:tbl>'+para()
text=md.read_text();lines=text.splitlines()
body=para('NCS','Title')+para('Core Architecture &\nAgent Implementation Guardrails'.replace('\n',' '),'Subtitle')+para('Internal services • Server transports • Safe delivery','Subtitle')+para('Version 1.0  |  1 December 2026','Meta')+para('OWNER VISION → IMPLEMENTATION CONTRACT','Heading2')+para('A source-grounded blueprint for authentication, account isolation, deployment, AI integration and phased delivery.')+para('Planning document. Proposed architecture is not a claim of completed implementation. Existing repairs remain the first priority.')+para('Includes 7 internal diagrams, verified transport paths and mandatory delivery guardrails.','Meta')+br()+para('How to use this specification','Heading1')+para('Read the product specification first. Use this companion for code boundaries, transport behavior, non-regression checks and contributor responsibilities.')
heads=[l[3:] for l in lines if l.startswith('## ')]
for h in heads:body+=para(h,'Contents')
body+=br()
i=0;diagram=0;started=False
while i<len(lines):
 l=lines[i]
 if l.startswith('## '):
  if started:body+=br()
  started=True;body+=para(l[3:],'Heading1');i+=1;continue
 if not started:i+=1;continue
 if l.startswith('```mermaid'):
  diagram+=1;body+=picture(diagram);i+=1
  while i<len(lines) and not lines[i].startswith('```'):i+=1
  i+=1;continue
 if l.startswith('|'):
  chunk=[]
  while i<len(lines) and lines[i].startswith('|'):chunk.append(lines[i]);i+=1
  body+=table(chunk);continue
 if not l.strip():i+=1;continue
 if l.startswith('- '):body+=para(l[2:],'Body',extra='<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr>')
 else:body+=para(l,'Body')
 i+=1
sect='<w:sectPr><w:headerReference w:type="default" r:id="rIdHeader"/><w:footerReference w:type="default" r:id="rIdFooter"/><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1080" w:right="1440" w:bottom="1080" w:left="1440" w:header="480" w:footer="480"/></w:sectPr>'
doc='<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="'+NS+'" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>'+body+sect+'</w:body></w:document>'
styles=f'''<w:styles xmlns:w="{NS}"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:sz w:val="21"/><w:color w:val="243747"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="276" w:lineRule="auto"/><w:widowControl/></w:pPr></w:pPrDefault></w:docDefaults>'''
for name,size,color,bold in [('Normal',21,'243747',False),('Body',21,'243747',False),('Title',64,'123047',True),('Subtitle',28,'42657D',False),('Meta',19,'63798B',False),('Contents',20,'243747',False),('Heading1',32,'123047',True),('Heading2',24,'177D82',True),('TableText',19,'243747',False)]:
 heading=name.startswith('Heading');styles+=f'<w:style w:type="paragraph" w:styleId="{name}"><w:name w:val="{name}"/><w:pPr><w:spacing w:before="{180 if heading else 0}" w:after="{140 if heading else 90}"/>'+('<w:keepNext/><w:outlineLvl w:val="0"/>' if heading else '')+f'</w:pPr><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:sz w:val="{size}"/><w:color w:val="{color}"/>'+('<w:b/>' if bold else '')+'</w:rPr></w:style>'
styles+='</w:styles>'
relationships=[('rIdStyles','styles','styles.xml'),('rIdNum','numbering','numbering.xml'),('rIdHeader','header','header1.xml'),('rIdFooter','footer','footer1.xml')]
relsxml='<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'+''.join(f'<Relationship Id="{id}" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/{typ}" Target="{target}"/>' for id,typ,target in relationships)+''.join(f'<Relationship Id="{id}" Type="{typ}" Target="{target}"/>' for id,typ,target in rels)+'</Relationships>'
ct='<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>'+''.join(f'<Override PartName="/word/{part}.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.{typ}+xml"/>' for part,typ in [('document','document.main'),('styles','styles'),('numbering','numbering'),('header1','header'),('footer1','footer')])+'</Types>'
num=f'<w:numbering xmlns:w="{NS}"><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/><w:pPr><w:ind w:left="300" w:hanging="180"/></w:pPr></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num></w:numbering>'
header=f'<w:hdr xmlns:w="{NS}">'+para('NCS  /  CORE ARCHITECTURE & AGENT GUARDRAILS','Meta')+'</w:hdr>'
footer=f'<w:ftr xmlns:w="{NS}"><w:p><w:pPr><w:jc w:val="right"/></w:pPr>'+runs('NCS • v1.0    |    ')+ '<w:fldSimple w:instr="PAGE"/></w:p></w:ftr>'
out=ROOT/'NCS-Core-Architecture-and-Agent-Guardrails.docx'
with zipfile.ZipFile(out,'w',zipfile.ZIP_DEFLATED) as z:
 for path,data in {'[Content_Types].xml':ct,'_rels/.rels':'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>','word/document.xml':doc,'word/styles.xml':styles,'word/numbering.xml':num,'word/header1.xml':header,'word/footer1.xml':footer,'word/_rels/document.xml.rels':relsxml}.items():z.writestr(path,data)
 for p in media:z.write(p,'word/media/'+p.name)
print(out)
print('Diagrams:',diagram,'Sections:',len(heads),'Bytes:',out.stat().st_size)
