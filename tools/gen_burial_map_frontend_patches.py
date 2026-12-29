import os, sys

A = os.environ.get("FT_A") or "/vol1/@appcenter/familytree/web/assets"
IDX = os.environ.get("FT_IDX") or "/vol1/@appcenter/familytree/web/index.html"
OLD = "p16.js"
NEW = "p47.js"

AUTH = 'headers:{Authorization:"Bearer "+(localStorage.getItem("token")||"")}'

# ============================================================
# 1) 统一葬地解析器（注入 index 分块尾部）
# ============================================================
RESOLVER = r'''
;window.__ftBP=async function(){var c=window.__ftBPC||null;if(c&&Date.now()-c.t<6e4)return c.l;
var H={headers:{Authorization:"Bearer "+(localStorage.getItem("token")||"")}};
var rr=await fetch("/api/burial-places",H),dj=await rr.json(),l=dj.list||dj.data||[];
window.__ftBPC={t:Date.now(),l:l};return l};
window.__ftRoot=function(x){var m=String((x&&x.alias)||"").match(/→\s*([^;；,，、]+)/);if(m)return m[1].replace(/[\s\u3000]+/g,"");return String((x&&x.name)||"").replace(/[\s\u3000]+/g,"")};
window.__ftMatch=async function(txt){try{
var raw=String(txt==null?"":txt).replace(/[\s\u3000]+/g,"");if(!raw)return null;
var alt=raw.replace(/^(?:合葬于|葬于|葬在|改葬于|迁葬于|附葬于|葬|改葬|迁葬|改迁|移葬|附葬)/,"");
var list=await window.__ftBP(),bn={};list.forEach(function(x){if(x&&x.name)bn[x.name]=x});
var rt=window.__ftRoot,cand=[],seen={};
var push=function(nm,row){if(!nm||seen[nm])return;seen[nm]=1;cand.push({name:nm,row:row||bn[nm]||null,root:row?rt(row):nm})};
list.forEach(function(x){if(!x||!x.name)return;if(raw.indexOf(x.name)===0||alt.indexOf(x.name)===0)push(x.name,x)});
if(!cand.length)list.forEach(function(x){if(!x||!x.name||x.name.length<3)return;if(raw.indexOf(x.name)>0||alt.indexOf(x.name)>0)push(x.name,x)});
if(!cand.length){var rs={};list.forEach(function(x){var r=rt(x);if(r)rs[r]=1});
var arr=Object.keys(rs).sort(function(a,b){return b.length-a.length});
arr.forEach(function(r){if(r.length<2)return;if(raw.indexOf(r)===0||alt.indexOf(r)===0||raw.indexOf(r)>0||alt.indexOf(r)>0)push(r,null)})}
cand.sort(function(a,b){return b.name.length-a.name.length});
if(!cand.length)return null;
var c0=cand[0],rn=c0.root||c0.name;
var grpOf=function(x){return rt(x)===rn?(bn[rn]||x):x};
return {row:c0.row,group:bn[rn]||c0.row,name:rn,matched:c0.name,cands:cand,list:list,grpOf:grpOf}}catch(e){return null}};
window.__ftResolveBurial=async function(txt){try{
var m=await window.__ftMatch(txt);if(!m)return null;
var list=m.list,cs=m.cands,rt=window.__ftRoot;
var ok=function(x){return !!(x&&Number(x.lng)&&Number(x.lat))};
var fine=function(x){return ok(x)&&(Number(x.verified)||x.source==="manual")};
for(var i=0;i<cs.length;i++){var c0=cs[i],rn=c0.root||c0.name;
var same=list.filter(function(y){return rt(y)===rn});
if(c0.row&&same.indexOf(c0.row)<0)same.unshift(c0.row);
var pick=(c0.row&&fine(c0.row))?c0.row:(same.filter(fine)[0]||null);
if(pick)return {name:rn,lng:Number(pick.lng),lat:Number(pick.lat),src:pick.name,exact:!!(c0.row&&pick===c0.row),matched:c0.name};
var any=same.filter(ok)[0];
if(any)return {name:rn,lng:Number(any.lng),lat:Number(any.lat),src:any.name,exact:false,matched:c0.name}}
return null}catch(e){return null}};
window.__ftOpenSpouseBurial=async function(spBp,memberId){
var w=window.open("about:blank","_blank");
try{var it=null,bp=String(spBp||"").trim();
if(bp&&window.__ftResolveBurial)it=await window.__ftResolveBurial(bp);
if(!it&&memberId){var H={headers:{Authorization:"Bearer "+(localStorage.getItem("token")||"")}};
var rr=await fetch("/api/members/"+memberId+"/detail",H),mj=await rr.json(),mb=String(mj.burial_place||"").trim();
if(mb&&window.__ftResolveBurial)it=await window.__ftResolveBurial(mb)}
if(!it){if(w)w.close();alert("该配偶与本人均无已打点的葬地，请先到「📍 葬地地名」页对应地名打点。");return}
var u="https://uri.amap.com/marker?position="+it.lng+","+it.lat+"&name="+encodeURIComponent(it.name)+"&coordinate=gaode&callnative=0";
if(w)w.location.href=u;else window.open(u,"_blank")}catch(e){if(w)w.close();alert("查询葬地坐标失败："+e.message)}};
'''

# ============================================================
# 2) 成员编辑：本页内打点（MapPicker 弹窗）+ 直接输入经纬度
# ============================================================
AC_OLD = 'r(d,{label:"葬地"},{default:i(()=>[r(a,{modelValue:e.burial_place,"onUpdate:modelValue":t[37]||(t[37]=l=>e.burial_place=l)},null,8,["modelValue"])]),_:1})'

AC_BTN_PICK = (
    'f("button",{class:"el-button el-button--small",type:"button",style:{marginLeft:"6px"},'
    'onClick:()=>{ftPickOpen(e.burial_place)}},"📍 地图打点")'
)
AC_NEW = AC_OLD.replace(']),_:1})', ',' + AC_BTN_PICK + ']),_:1})')

PICK_COMMON = r"""
function __ftCssOnce(){try{if(document.getElementById("ft-mp-css"))return;["/assets/HeatmapView-BO2karvZ.css","/assets/basemap-CIGW-MKW.css","/assets/MapPicker-DP2Caohy.css"].forEach(function(u,i){var _l=document.createElement("link");_l.id="ft-mp-css-"+i;_l.rel="stylesheet";_l.href=u;document.head.appendChild(_l)})}catch(e){}}
function __ftMountMap(elId,sLng,sLat,onPick){
var box=document.getElementById(elId);if(!box)return null;__ftCssOnce();box.innerHTML="";
var lng=Number(sLng)||116.4,lat=Number(sLat)||39.9;
var start=function(L){try{
if(!L||!box||!box.isConnected)return null;
var m=L.map(box,{center:[lat,lng],zoom:15,zoomControl:!0,attributionControl:!1,zoomAnimation:!1,fadeAnimation:!1,markerZoomAnimation:!1});
var opt={subdomains:"1234",maxZoom:18,minZoom:3};
var sat=L.tileLayer("https://webst0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=6&x={x}&y={y}&z={z}",opt).addTo(m);
var lab=L.tileLayer("https://webst0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}",opt).addTo(m);
var rd=L.tileLayer("https://webrd0{s}.is.autonavi.com/appmaptile?lang=zh_cn&size=1&scale=1&style=8&x={x}&y={y}&z={z}",opt);
var isSat=!0;
var sw=document.createElement("button");sw.type="button";sw.textContent="街道图";sw.title="切换卫星图/街道图";
sw.style.cssText="position:absolute;right:8px;top:8px;z-index:800;height:26px;padding:0 8px;font-size:12px;border:1px solid #dcdfe6;border-radius:4px;background:#fff;cursor:pointer;box-shadow:0 1px 4px rgba(0,0,0,.2)";
try{L.DomEvent.disableClickPropagation(sw);L.DomEvent.disableScrollPropagation(sw)}catch(e){}
sw.onclick=function(ev){try{ev&&ev.preventDefault&&ev.preventDefault();if(isSat){m.removeLayer(sat);m.removeLayer(lab);rd.addTo(m);isSat=!1;sw.textContent="卫星图"}else{m.removeLayer(rd);sat.addTo(m);lab.addTo(m);isSat=!0;sw.textContent="街道图"}}catch(e){}};
box.appendChild(sw);
var mk=L.marker([lat,lng],{icon:L.divIcon({className:"ft-mp-pin",iconSize:[18,18],iconAnchor:[9,9],html:'<div style="width:14px;height:14px;border-radius:50%;background:#e74c3c;border:2px solid #fff;box-shadow:0 0 4px rgba(0,0,0,.45)"></div>'})}).addTo(m);
var put=function(la,ln){lat=la;lng=ln;try{mk.setLatLng([la,ln]);m.setView([la,ln],Math.max(m.getZoom(),14),{animate:!1})}catch(e){};if(onPick)onPick(ln,la)};
m.on("click",function(ev){put(ev.latlng.lat,ev.latlng.lng)});
window.__ftPickPut=put;window.__ftPickMap=m;
setTimeout(function(){try{m.invalidateSize();m.setView([lat,lng],15,{animate:!1})}catch(e){}},60);
return m}catch(e){box.innerHTML='<div style="padding:16px;color:#909399">地图初始化失败，可直接输入经纬度</div>';return null}};
if(window.__ftL){return start(window.__ftL)}
import("/assets/@@MPF@@").then(function(){start(window.__ftL)}).catch(function(){box.innerHTML='<div style="padding:16px;color:#909399">地图组件加载失败，可直接输入经纬度</div>'});
return null}
function __ftPickMove(lng,lat){try{if(window.__ftPickPut)window.__ftPickPut(Number(lat),Number(lng))}catch(e){}}
"""

AC_HELPERS = r'''
function ftToast(msg){try{var d=document.createElement("div");d.textContent=String(msg);d.style.cssText="position:fixed;left:50%;top:12%;transform:translateX(-50%);background:rgba(0,0,0,.8);color:#fff;padding:9px 18px;border-radius:5px;font-size:13px;line-height:1.5;z-index:4000;max-width:70vw";document.body.appendChild(d);setTimeout(function(){d.parentNode&&d.parentNode.removeChild(d)},2800)}catch(e){}}
function ftMpCss(){try{if(document.getElementById("ft-mp-css"))return;var l=document.createElement("link");l.id="ft-mp-css";l.rel="stylesheet";l.href="/assets/MapPicker-DP2Caohy.css";document.head.appendChild(l)}catch(e){}}
async function ftPickOpen(bpTxt){var bp=String(bpTxt||"").trim();
if(!bp){alert("请先在葬地字段里填写葬地");return}
ftMpnm.value=bp;ftMprow.value=null;ftMplng.value=105.000000;ftMplat.value=35.000000;
var root=bp,m0=null;
try{m0=window.__ftMatch?await window.__ftMatch(bp):null;if(m0&&m0.name){ftMprow.value=m0;root=m0.name}
var it=window.__ftResolveBurial?await window.__ftResolveBurial(bp):null;if(it&&it.lng){ftMplng.value=it.lng;ftMplat.value=it.lat}}catch(e){}
var esc=function(v){return String(v==null?"":v).replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;")};
var old=document.getElementById("ft-pick");if(old&&old.parentNode)old.parentNode.removeChild(old);
var ov=document.createElement("div");ov.id="ft-pick";
ov.style.cssText="position:fixed;left:0;top:0;right:0;bottom:0;background:rgba(0,0,0,.35);z-index:3300;display:flex;align-items:center;justify-content:center";
var box=document.createElement("div");
box.style.cssText="background:#fff;border-radius:8px;width:560px;max-width:92vw;padding:18px 20px 14px;box-shadow:0 8px 30px rgba(0,0,0,.25);font-size:13px;color:#303133;font-family:inherit";
box.innerHTML='<div style="font-size:15px;font-weight:600;margin-bottom:6px">📍 地图打点</div>'
+'<div style="color:#606266;line-height:1.7;margin-bottom:10px">本人墓址：'+esc(bp)+'<br/>规范地名：<b>'+esc(root)+'</b>（保存时同组地名一起更新）</div>'
+'<div style="display:flex;align-items:center;gap:6px;margin-bottom:8px"><input id="ft-kw" placeholder="输入地名回车定位（如：乡镇或山岭名）" style="flex:1;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px;box-sizing:border-box"/><button id="ft-se" style="height:30px;padding:0 12px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">搜索</button></div>'
+'<div style="display:flex;align-items:center;gap:6px;margin-bottom:6px"><span>经度</span><input id="ft-lng" style="width:130px;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px"/><span>纬度</span><input id="ft-lat" style="width:130px;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px"/><button id="ft-go" style="height:30px;padding:0 12px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">定位</button></div>'
+'<div id="ft-map" style="width:100%;height:340px;border:1px solid #dcdfe6;border-radius:4px;margin:8px 0 6px"></div>'
+'<div id="ft-msg" style="color:#909399;font-size:12px;line-height:1.6;margin-bottom:4px;min-height:18px">&nbsp;</div>'
+'<div style="text-align:right;margin-top:10px"><button id="ft-c" style="height:30px;padding:0 14px;margin-right:8px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">取消</button><button id="ft-ok" style="height:30px;padding:0 16px;border:0;background:#409eff;color:#fff;border-radius:4px;cursor:pointer">确定</button></div>';
ov.appendChild(box);document.body.appendChild(ov);
var EL=box.querySelector("#ft-lng"),EA=box.querySelector("#ft-lat"),MG=box.querySelector("#ft-msg"),KW=box.querySelector("#ft-kw");
EL.value=Number(ftMplng.value||0).toFixed(6);EA.value=Number(ftMplat.value||0).toFixed(6);
var msg=function(t){MG.textContent=String(t||"")};
__ftMountMap("ft-map",EL.value,EA.value,function(ln,la){EL.value=Number(ln).toFixed(6);EA.value=Number(la).toFixed(6);msg("已选点："+EL.value+", "+EA.value)});
var num=function(v){var n=Number(String(v==null?"":v).replace(/[^\d.\-]/g,""));return isFinite(n)?n:0};
var okp=function(x,y){return isFinite(x)&&isFinite(y)&&x!==0&&y!==0&&Math.abs(x)<=180&&Math.abs(y)<=90};
var close=function(){if(ov&&ov.parentNode)ov.parentNode.removeChild(ov)};
box.querySelector("#ft-c").onclick=close;
ov.onclick=function(ev){if(ev.target===ov)close()};
box.querySelector("#ft-go").onclick=function(){var x=num(EL.value),y=num(EA.value);
if(!okp(x,y)){msg("经纬度无效：经度 -180~180、纬度 -90~90，且不能为 0");return}
msg("当前坐标："+x.toFixed(6)+", "+y.toFixed(6));__ftPickMove(x,y)};
var doSearch=async function(){var k=String(KW.value||"").trim();if(!k){msg("请输入地名");return}
msg("查询中…");
try{var m2=null,it2=null;
try{m2=window.__ftMatch?await window.__ftMatch(k):null}catch(e){}
try{it2=window.__ftResolveBurial?await window.__ftResolveBurial(k):null}catch(e){}
if(it2&&it2.lng&&it2.lat){EL.value=Number(it2.lng).toFixed(6);EA.value=Number(it2.lat).toFixed(6);__ftPickMove(it2.lng,it2.lat);
msg("已定位到："+String((m2&&m2.name)||k)+"（"+EL.value+", "+EA.value+"）")}
else if(m2&&m2.name){msg("匹配到地名「"+String(m2.name)+"」，但还没有坐标，请手动填写经纬度")}
else{msg("没有匹配到该地名，请换关键词或手动填写经纬度")}}catch(e){msg("查询失败："+(e&&e.message||""))}};
box.querySelector("#ft-se").onclick=doSearch;
KW.onkeydown=function(ev){if(ev.key==="Enter"){ev.preventDefault();doSearch()}};
box.querySelector("#ft-ok").onclick=function(){var x=num(EL.value),y=num(EA.value);
if(!okp(x,y)){msg("经纬度无效：经度 -180~180、纬度 -90~90，且不能为 0");return}
var bt=box.querySelector("#ft-ok");bt.disabled=true;bt.textContent="保存中…";
Promise.resolve(ftPickSave({lng:x,lat:y})).then(function(){setTimeout(close,300)}).catch(function(){bt.disabled=false;bt.textContent="确定"})};
EL.focus()}
async function ftPickSave(pp){try{
var m=ftMprow.value||null,rn=(m&&m.name)||ftMpnm.value;
var list=await window.__ftBP(),rt=window.__ftRoot;
var rows=list.filter(function(y){return rt(y)===rn});
if(!rows.length&&m&&m.row)rows=[m.row];
if(!rows.length){ftToast("没找到「"+rn+"」这条规范地名，请先到「📍 葬地地名」页新增");return}
var H=function(){return {Authorization:"Bearer "+(localStorage.getItem("token")||"")}};
for(var i=0;i<rows.length;i++){var o=rows[i];
var rs=await fetch("/api/burial-places",{method:"PUT",headers:Object.assign({"Content-Type":"application/json"},H()),body:JSON.stringify({name:o.name,alias:o.alias||"",level:o.level||"",lng:Number(pp.lng),lat:Number(pp.lat),source:"manual",verified:1,note:o.note||""})});
if(!rs.ok){var tx=await rs.text();throw new Error(String(tx).slice(0,120))}}
window.__ftBPC=null;ftMpv.value=!1;
ftToast("已为「"+rn+"」打点："+Number(pp.lng).toFixed(6)+","+Number(pp.lat).toFixed(6)+(rows.length>1?"（同组 "+rows.length+" 条一起更新）":""))
}catch(err){ftToast("打点失败："+err.message)}}
'''

AC_PATCHES = [
    (AC_OLD, AC_NEW),
    ('const Ve=R(0),xe=R(""),_e=R("")',
     'const ftMpv=R(!1),ftMplng=R(0),ftMplat=R(0),ftMpnm=R(""),ftMprow=R(null),Ve=R(0),xe=R(""),_e=R("")'),
    ('function qe(n){const t=we.value;t&&(e[t]=(e[t]||"")+n)}',
     'function qe(n){const t=we.value;t&&(e[t]=(e[t]||"")+n)}' + PICK_COMMON + AC_HELPERS),
    (',r(jt,{visible:H.value.visible,',
     ',r(jt,{visible:H.value.visible,'),
]
AC_TAIL = ''

# ============================================================
# 3) 地图选点：直接输入经纬度
# ============================================================
MP_FN = r'''async function doS(){const k=(sq.value||"").trim();if(!k){sn.value="";return}
sg.value=!0;sn.value="查询中…";
const KEY="YOUR_MAP_WEB_KEY";
const ctr=l?l.getCenter():null,blng=ctr?ctr.lng:118.1,blat=ctr?ctr.lat:25.9;
const dist=(a,b,d,e)=>{const R=6371,r=Math.PI/180,dl=(e-b)*r,dn=(d-a)*r,s=Math.sin(dl/2)*Math.sin(dl/2)+Math.cos(b*r)*Math.cos(e*r)*Math.sin(dn/2)*Math.sin(dn/2);return 2*R*Math.asin(Math.min(1,Math.sqrt(s)))};
try{
if(!window.__mpCity){try{const rr=await fetch("https://restapi.amap.com/v3/geocode/regeo?key="+KEY+"&location="+blng+","+blat);const rj=await rr.json();const ac=((rj.regeocode||{}).addressComponent)||{};window.__mpCity={city:(typeof ac.city=="string"?ac.city:"")||ac.province||"",prov:ac.province||""}}catch(e){window.__mpCity={city:"",prov:""}}}
const city=window.__mpCity.city||"";
const out=[],seen={};
const push=(nm,ad,L)=>{const p=String(L||"").split(",");if(p.length==2&&p[0]&&p[1]){const kk=nm+"|"+p[0]+","+p[1];if(seen[kk])return;seen[kk]=1;out.push({name:nm,addr:ad,lng:Number(p[0]),lat:Number(p[1])})}};
const u1="https://restapi.amap.com/v3/place/text?key="+KEY+"&offset=10&page=1&extensions=base"+(city?"&city="+encodeURIComponent(city):"")+"&keywords="+encodeURIComponent(k);
try{const r1=await fetch(u1);const j1=await r1.json();(j1.pois||[]).forEach(x=>push(x.name,(x.pname||"")+(x.cityname||"")+(x.adname||"")+(x.address||""),x.location))}catch(e){}
if(!out.length){try{const r2=await fetch("https://restapi.amap.com/v3/geocode/geo?key="+KEY+"&address="+encodeURIComponent((city||"")+k));const j2=await r2.json();(j2.geocodes||[]).forEach(x=>push(x.formatted_address,"",x.location))}catch(e){}}
if(!out.length){try{const r3=await fetch("https://restapi.amap.com/v3/place/text?key="+KEY+"&offset=10&page=1&extensions=base&keywords="+encodeURIComponent(k));const j3=await r3.json();(j3.pois||[]).forEach(x=>push(x.name,(x.pname||"")+(x.cityname||"")+(x.adname||"")+(x.address||""),x.location))}catch(e){}}
out.forEach(x=>{x.km=Math.round(dist(blng,blat,x.lng,x.lat)*10)/10});out.sort((a,b)=>a.km-b.km);
sr.value=out;
if(out.length){const x=out[0];D(x.lng,x.lat,!1);if(l)l.setView([x.lat,x.lng],16);
sn.value="已定位："+x.name+"（距当前视野中心约 "+x.km+" 公里）"+(out.length>1?"，共 "+out.length+" 个候选按距离排序":"")+(x.km>50?"；建议加上县/乡镇名再搜，如「XX镇XX村」":"")}
else{sn.value="没有查到「"+k+"」，换个说法或用更大地名试试"}
}catch(e){sn.value="查询失败："+e.message}finally{sg.value=!1}}
function __mpGo(){var i1=document.getElementById("mp-lng"),i2=document.getElementById("mp-lat");
if(!i1||!i2)return;var lo=Number(String(i1.value||"").replace(/[^\d.\-]/g,"")),la=Number(String(i2.value||"").replace(/[^\d.\-]/g,""));
if(!U(lo,la)){st.value="经纬度不合法：经度 -180~180、纬度 -90~90，且不能为 0";return}
st.value="";D(lo,la,!0)}
'''

MP_INPUTS = (
    ',v("span",{class:"mp-inp",style:{marginLeft:"8px",fontSize:"12px",whiteSpace:"nowrap"}},'
    '[k("经度"),v("input",{id:"mp-lng",value:n.value?String(n.value.lng):(N.lng?String(N.lng):""),placeholder:"经度",title:"直接输入经度，回车或点「定位」",'
    'onKeyup:q=>{(q.key||"")==="Enter"&&__mpGo()},style:{width:"100px",height:"24px",border:"1px solid #dcdfe6",borderRadius:"4px",padding:"0 6px",fontSize:"12px",margin:"0 4px"}}),'
    'k("纬度"),v("input",{id:"mp-lat",value:n.value?String(n.value.lat):(N.lat?String(N.lat):""),placeholder:"纬度",title:"直接输入纬度，回车或点「定位」",'
    'onKeyup:q=>{(q.key||"")==="Enter"&&__mpGo()},style:{width:"100px",height:"24px",border:"1px solid #dcdfe6",borderRadius:"4px",padding:"0 6px",fontSize:"12px",margin:"0 4px 0 6px"}}),'
    'y(L,{size:"small",onClick:()=>__mpGo()},{default:i(()=>[k("定位",-1)]),_:1}),'
    'st.value?v("span",{style:{marginLeft:"8px",color:"#f56c6c",fontSize:"12px"}},ge(st.value),1):A("",!0)])'
)

MP_LE = ('function le(){'
         'try{if(l){l.remove()}}catch(__e){}'
         'l=null;f=null;w=null;o=null;'
         'var __n=0,__pw=-1,__ph=-1;'
         'function __b(){'
         '  __n++;if(__n>50)return;'
         '  var el=I.value;'
         '  if(!el){setTimeout(__b,80);return}'
         '  var cw=el.clientWidth,ch=el.clientHeight;'
         '  if(cw>200&&ch>200&&cw===__pw&&ch===__ph){try{G()}catch(__e){}return}'
         '  __pw=cw;__ph=ch;setTimeout(__b,80)'
         '}'
         'setTimeout(__b,60)}')

MP_PATCHES = [
    ('l.attributionControl.setPrefix("")',
     'l.attributionControl.setPrefix(""),window.__mpN=0,window.__mpRO&&window.__mpRO.disconnect(),window.__mpRO=new ResizeObserver(()=>{try{if(!l||window.__mpN>12)return;window.__mpN++;l.invalidateSize(!1);var __c3=l.getCenter(),__z3=l.getZoom(),__t4=__z3<18?__z3+1:__z3-1;l.setView(__c3,__t4,{animate:!1});l.setView(__c3,__z3,{animate:!1})}catch(e){}}),window.__mpRO.observe(I.value)'),
    ('pe(()=>a.visible,t=>{t&&G()})',
     'pe(()=>a.visible,t=>{if(t){G(),[250,700,1300,2200].forEach(u=>setTimeout(()=>{if(l)try{l.invalidateSize(!1);var __c=l.getCenter(),__z=l.getZoom(),__t2=__z<18?__z+1:__z-1;l.setView(__c,__t2,{animate:!1});l.setView(__c,__z,{animate:!1})}catch(_e){}},u))}})'),
    ('l.attributionControl.setPrefix("")',
     'l.attributionControl.setPrefix(""),[200,900].forEach(u=>setTimeout(()=>{try{l.invalidateSize(!1);var __c=l.getCenter(),__z=l.getZoom(),__t=__z<18?__z+1:__z-1;l.setView(__c,__t,{animate:!1});l.setView(__c,__z,{animate:!1})}catch(e){}},u))'),
    ('l=C.map(I.value,{center:t[0],zoom:t[1],zoomControl:!0,attributionControl:!0,minZoom:3,maxZoom:18})',
     'l=C.map(I.value,{center:t[0],zoom:t[1],zoomControl:!0,attributionControl:!0,minZoom:3,maxZoom:18,zoomAnimation:!1,fadeAnimation:!1,markerZoomAnimation:!1}),l.invalidateSize({pan:!1,animate:!1})'),
    ('const a=N,T=O,H=[25.9,118.1],z=Ne(),I=d(null),c=d("amap"),n=d(null),V=d(!1),s=d(!1),b=d(""),M=d({});',
     'const a=N,T=O,H=[25.9,118.1],z=Ne(),I=d(null),c=d("amap"),n=d(null),V=d(!1),s=d(!1),b=d(""),M=d({}),sq=d(""),sr=d([]),sn=d(""),sg=d(!1),st=d("");'),
    ('function le(){G()}', MP_FN + MP_LE),
    ('y(L,{size:"small",text:"",onClick:ee},{default:i(()=>[...e[4]||(e[4]=[k("清除选点",-1)])]),_:1})',
     'y(L,{size:"small",text:"",onClick:ee},{default:i(()=>[...e[4]||(e[4]=[k("清除选点",-1)])]),_:1}),v("span",{class:"mp-coord",style:{marginLeft:"10px"}},[v("input",{value:sq.value,placeholder:"输入地名回车定位（如：乡镇或山岭名）",onInput:q=>sq.value=q.target.value,onKeyup:q=>{(q.key||"")==="Enter"&&doS()},style:{width:"200px",height:"24px",border:"1px solid #dcdfe6",borderRadius:"4px",padding:"0 8px",fontSize:"12px",marginRight:"6px"}}),y(L,{size:"small",onClick:doS,loading:sg.value},{default:i(()=>[k("搜索",-1)]),_:1},8,["loading"]),v("span",{style:{marginLeft:"8px",color:"#909399",fontSize:"12px"}},ge(sn.value),1)])'
     + MP_INPUTS + ',c.value!=="amap"&&c.value!=="amap_sat"?v("span",{style:{marginLeft:"8px",color:"#e6a23c",fontSize:"12px"}},"当前底图坐标系与高德跳转不一致，打点会偏几百米，建议切回高德街道图"):v("span")'),
    ('function Y(){if(l||!I.value)return;const t=W();l=C.map(I.value,{center:t[0],zoom:t[1],zoomControl:!0,attributionControl:!0,minZoom:3,maxZoom:18,zoomAnimation:!1,fadeAnimation:!1,markerZoomAnimation:!1}),l.invalidateSize({pan:!1,animate:!1}),l.attributionControl.setPrefix(""),[200,900].forEach(u=>setTimeout(()=>{try{l.invalidateSize(!1);var __c=l.getCenter(),__z=l.getZoom(),__t=__z<18?__z+1:__z-1;l.setView(__c,__t,{animate:!1});l.setView(__c,__z,{animate:!1})}catch(e){}},u)),window.__mpN=0,window.__mpRO&&window.__mpRO.disconnect(),window.__mpRO=new ResizeObserver(()=>{try{if(!l||window.__mpN>12)return;window.__mpN++;l.invalidateSize(!1);var __c3=l.getCenter(),__z3=l.getZoom(),__t4=__z3<18?__z3+1:__z3-1;l.setView(__c3,__t4,{animate:!1});l.setView(__c3,__z3,{animate:!1})}catch(e){}}),window.__mpRO.observe(I.value),l.on("click",e=>D(e.latlng.lng,e.latlng.lat,!0))}',
     'function Y(){if(l||!I.value)return;const t=W();l=C.map(I.value,{center:t[0],zoom:t[1],zoomControl:!0,attributionControl:!0,minZoom:3,maxZoom:18,zoomAnimation:!1,fadeAnimation:!1,markerZoomAnimation:!1});try{l.attributionControl&&l.attributionControl.setPrefix("")}catch(_a){}function __fix(){try{var _c=l.getCenter(),_z=l.getZoom();l.setView(_c,_z<18?_z+1:_z-1,{animate:!1});l.setView(_c,_z,{animate:!1})}catch(_b){}}try{l.on("click",e=>D(e.latlng.lng,e.latlng.lat,!0))}catch(_a){}setTimeout(__fix,320);setTimeout(__fix,900);setTimeout(__fix,1800);try{window.__mpRO&&window.__mpRO.disconnect();window.__mpRO=new ResizeObserver(function(){setTimeout(__fix,30)});window.__mpRO.observe(I.value)}catch(_a){}window.__mpOK=1}'),
]

# ============================================================
# 4) 配偶详情/编辑：葬地坐标与本人一致
# ============================================================
SP_HELPERS = r'''
function spToast(msg){try{var d=document.createElement("div");d.textContent=String(msg);d.style.cssText="position:fixed;left:50%;top:12%;transform:translateX(-50%);background:rgba(0,0,0,.8);color:#fff;padding:9px 18px;border-radius:5px;font-size:13px;line-height:1.5;z-index:4000;max-width:70vw";document.body.appendChild(d);setTimeout(function(){d.parentNode&&d.parentNode.removeChild(d)},2800)}catch(e){}}
async function spOwnBp(){try{var id=Number(Q.value)||0;if(!id)return spMpnm.value;
var H={headers:{Authorization:"Bearer "+(localStorage.getItem("token")||"")}};
var r=await fetch("/api/spouses/"+id,H);
if(r.ok){var j=await r.json();var b0=String((j&&j.burial_place)||"").trim();if(b0){spMpnm.value=b0;return b0}}
var r2=await fetch("/api/members/"+id+"/detail",H);var j2=await r2.json();
var bp=String((j2&&j2.burial_place)||"").trim();if(bp)spMpnm.value=bp;return bp}catch(e){return spMpnm.value}}
async function spResolve(){try{var bp=String(spMpnm.value||"").trim();if(!bp){spTxt.value="";return}
var it=window.__ftResolveBurial?await window.__ftResolveBurial(bp):null;
spTxt.value=it?("本人墓址："+it.name+"（"+Number(it.lng).toFixed(6)+", "+Number(it.lat).toFixed(6)+"）"):""}catch(e){spTxt.value=""}}
function spNum(v){var n=Number(String(v==null?"":v).replace(/[^\d.\-]/g,""));return isFinite(n)?n:0}
function spOk(lng,lat){return Number.isFinite(lng)&&Number.isFinite(lat)&&lng!==0&&lat!==0&&Math.abs(lng)<=180&&Math.abs(lat)<=90}
function spClose(){var o=document.getElementById("sp-pick");if(o&&o.parentNode)o.parentNode.removeChild(o)}
async function spPickOpen(bpTxt){
var bp=String(bpTxt||"").trim();
if(!bp){alert("请先在葬地字段里填写葬地，再来打点");return}
spMpnm.value=bp;spMproot.value=bp;
try{var mk=window.__ftMatch?await window.__ftMatch(bp):null;if(mk&&mk.name)spMproot.value=mk.name}catch(e){}
var it=null;try{it=window.__ftResolveBurial?await window.__ftResolveBurial(bp):null}catch(e){}
spClose();
var ov=document.createElement("div");ov.id="sp-pick";
ov.style.cssText="position:fixed;left:0;top:0;right:0;bottom:0;background:rgba(0,0,0,.35);z-index:3300;display:flex;align-items:center;justify-content:center";
var box=document.createElement("div");
box.style.cssText="background:#fff;border-radius:8px;width:560px;max-width:92vw;padding:18px 20px 14px;box-shadow:0 8px 30px rgba(0,0,0,.25);font-size:13px;color:#303133;font-family:inherit";
box.innerHTML='<div style="font-size:15px;font-weight:600;margin-bottom:6px">📍 地图打点</div>'
+'<div style="color:#606266;line-height:1.7;margin-bottom:10px">葬地：'+String(bp).replace(/</g,"&lt;")+'<br/>规范地名：<b>'+String(spMproot.value||bp).replace(/</g,"&lt;")+'</b>（保存时同组地名一起更新）</div>'
+'<div style="display:flex;align-items:center;gap:6px;margin-bottom:8px"><input id="sp-kw" placeholder="输入地名回车定位（如：乡镇或山岭名）" style="flex:1;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px;box-sizing:border-box"/><button id="sp-se" style="height:30px;padding:0 12px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">搜索</button></div>'
+'<div style="display:flex;align-items:center;gap:6px;margin-bottom:6px"><span>经度</span><input id="sp-lng" style="width:130px;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px"/><span>纬度</span><input id="sp-lat" style="width:130px;height:30px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:13px"/><button id="sp-go" style="height:30px;padding:0 12px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">定位</button></div>'
+'<div id="sp-map" style="width:100%;height:320px;border:1px solid #dcdfe6;border-radius:4px;margin:8px 0 6px"></div>'
+'<div id="sp-msg" style="color:#909399;font-size:12px;line-height:1.6;margin-bottom:4px">&nbsp;</div>'
+'<div style="text-align:right;margin-top:12px"><button id="sp-c" style="height:30px;padding:0 14px;margin-right:8px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">取消</button><button id="sp-ok" style="height:30px;padding:0 16px;border:0;background:#409eff;color:#fff;border-radius:4px;cursor:pointer">保存</button></div>';
ov.appendChild(box);document.body.appendChild(ov);
var eLng=box.querySelector("#sp-lng"),eLat=box.querySelector("#sp-lat"),eKw=box.querySelector("#sp-kw"),eMsg=box.querySelector("#sp-msg");
if(it&&spOk(Number(it.lng),Number(it.lat))){eLng.value=Number(it.lng).toFixed(6);eLat.value=Number(it.lat).toFixed(6);eMsg.textContent="当前已打点，可直接修改后保存"}
else{eMsg.textContent="还没有坐标：可搜索地名，或直接输入经纬度"}
__ftMountMap("sp-map",spOk(spNum(eLng.value),spNum(eLat.value))?spNum(eLng.value):105.000000,spOk(spNum(eLng.value),spNum(eLat.value))?spNum(eLat.value):35.000000,function(ln,la){eLng.value=Number(ln).toFixed(6);eLat.value=Number(la).toFixed(6);setMsg("已选点："+Number(ln).toFixed(6)+", "+Number(la).toFixed(6),!1)});
function setMsg(t,err){eMsg.textContent=t;eMsg.style.color=err?"#f56c6c":"#909399"}
async function search(){
var k=String(eKw.value||"").trim();if(!k){eKw.focus();return}
setMsg("查询中…",!1);
var key="YOUR_MAP_WEB_KEY",city="";
var l0=spNum(eLng.value),a0=spNum(eLat.value);
if(spOk(l0,a0)){try{var rr=await fetch("https://restapi.amap.com/v3/geocode/regeo?key="+key+"&location="+l0+","+a0);var rj=await rr.json();var ac=((rj.regeocode||{}).addressComponent)||{};city=(typeof ac.city=="string"?ac.city:"")||ac.province||""}catch(e){}}
function loc(L){var q=String(L||"").split(",");if(q.length!==2)return null;var x=Number(q[0]),y=Number(q[1]);return spOk(x,y)?[x,y]:null}
try{
var u="https://restapi.amap.com/v3/place/text?key="+key+"&offset=5&page=1&extensions=base"+(city?"&city="+encodeURIComponent(city):"")+"&keywords="+encodeURIComponent(k);
var r1=await fetch(u),j1=await r1.json(),p1=(j1.pois||[])[0];
if(p1&&loc(p1.location)){var c1=loc(p1.location);eLng.value=c1[0].toFixed(6);eLat.value=c1[1].toFixed(6);__ftPickMove(c1[0],c1[1]);setMsg("已定位："+(p1.name||k)+"（"+(p1.pname||"")+(p1.cityname||"")+(p1.adname||"")+"），如不对请直接改经纬度",!1);return}
var r2=await fetch("https://restapi.amap.com/v3/geocode/geo?key="+key+"&address="+encodeURIComponent((city||"")+k));
var j2=await r2.json(),g2=(j2.geocodes||[])[0];
if(g2&&loc(g2.location)){var c2=loc(g2.location);eLng.value=c2[0].toFixed(6);eLat.value=c2[1].toFixed(6);__ftPickMove(c2[0],c2[1]);setMsg("已定位："+(g2.formatted_address||k)+"，如不对请直接改经纬度",!1);return}
setMsg("没有查到「"+k+"」，换个说法或直接输入经纬度",!0)
}catch(e2){setMsg("查询失败："+e2.message,!0)}}
box.querySelector("#sp-se").onclick=search;
eKw.onkeydown=function(e3){if((e3.key||"")==="Enter")search()};
box.querySelector("#sp-go").onclick=function(){var l=spNum(eLng.value),a=spNum(eLat.value);if(!spOk(l,a)){setMsg("经纬度不合法：经度 -180~180、纬度 -90~90，且不能为 0",!0);return}eLng.value=l.toFixed(6);eLat.value=a.toFixed(6);__ftPickMove(l,a);setMsg("坐标已就绪："+l.toFixed(6)+", "+a.toFixed(6),!1)};
box.querySelector("#sp-c").onclick=spClose;
box.querySelector("#sp-ok").onclick=function(){var l=spNum(eLng.value),a=spNum(eLat.value);
if(!spOk(l,a)){setMsg("经纬度不合法：经度 -180~180、纬度 -90~90，且不能为 0",!0);return}
spPickSave({lng:l,lat:a})};
ov.onclick=function(e4){if(e4.target===ov)spClose()}}
async function spPickSave(pp){try{
var mk=window.__ftMatch?await window.__ftMatch(spMpnm.value):null,rn=spMproot.value||((mk&&mk.name)||spMpnm.value);
var list=await window.__ftBP(),rt=window.__ftRoot;
var rows=list.filter(function(y){return rt(y)===rn});
if(!rows.length)rows=list.filter(function(y){return y&&y.name===spMpnm.value});
if(!rows.length){spToast("地名库里找不到「"+rn+"」，请先到「📍 葬地地名」页新增");return}
var H=function(){return {Authorization:"Bearer "+(localStorage.getItem("token")||"")}};
for(var i=0;i<rows.length;i++){var o=rows[i];
var rs=await fetch("/api/burial-places",{method:"PUT",headers:Object.assign({"Content-Type":"application/json"},H()),body:JSON.stringify({name:o.name,alias:o.alias||"",level:o.level||"",lng:Number(pp.lng),lat:Number(pp.lat),source:"manual",verified:1,note:o.note||""})});
if(!rs.ok){var tx=await rs.text();throw new Error(String(tx).slice(0,120))}}
window.__ftBPC=null;spClose();
spToast("已为「"+rn+"」打点："+Number(pp.lng).toFixed(6)+","+Number(pp.lat).toFixed(6)+(rows.length>1?"（同组 "+rows.length+" 条一起更新）":""));
spResolve()
}catch(err){spToast("打点失败："+err.message)}}
'''

SP_BTN_DETAIL = (
    ',s("a",{class:"ft-map",style:{marginLeft:"6px",cursor:"pointer",color:"#409eff"},'
    'title:"在地图上查看葬地",onClick:()=>{const w=window.open("about:blank","_blank");(async()=>{try{'
    'const bp=String(m.burial_place||"").trim();'
    'if(!bp){if(w)w.close();alert("该配偶尚未填写葬地");return}'
    'const it=window.__ftResolveBurial?await window.__ftResolveBurial(bp):null;'
    'if(it&&w){w.location.href="https://uri.amap.com/marker?position="+it.lng+","+it.lat+"&name="+encodeURIComponent(it.name)+"&coordinate=gaode&callnative=0"}'
    'else{if(w)w.close();alert("该葬地还没有坐标，请到「📍 葬地地名」页对应地名打点，或在配偶编辑里点「📍 地图打点」。")}'
    '}catch(err){if(w)w.close();alert("查询葬地坐标失败："+err.message)}})()}},"📍")'
)
SP_BTN_EDIT = (
    ',s("a",{class:"ft-map",style:{marginLeft:"6px",cursor:"pointer",color:"#409eff",fontSize:"13px"},'
    'title:"给该葬地打点",onClick:()=>{spPickOpen(o.burial_place||"")}},"📍 地图打点")'
)

SP_PATCHES = [
    ('s("div",vt,[e[74]||(e[74]=s("span",{class:"label"},"葬地",-1)),s("span",null,p(m.burial_place||"—"),1)])',
     's("div",vt,[e[74]||(e[74]=s("span",{class:"label"},"葬地",-1)),s("span",null,p(m.burial_place||"—"),1)' + SP_BTN_DETAIL + '])'),
    ('t(V,{label:"葬地"},{default:n(()=>[t(y,{modelValue:o.burial_place,"onUpdate:modelValue":e[29]||(e[29]=l=>o.burial_place=l)},null,8,["modelValue"])]),_:1})',
     't(V,{label:"葬地"},{default:n(()=>[t(y,{modelValue:o.burial_place,"onUpdate:modelValue":e[29]||(e[29]=l=>o.burial_place=l)},null,8,["modelValue"])' + SP_BTN_EDIT + ']),_:1})'),
    ('const Q=f(0),m=fe({})',
     'const Q=f(0),spMpv=f(!1),spMplng=f(0),spMplat=f(0),spMpnm=f(""),spMproot=f(""),spTxt=f(""),m=fe({})'),
    ('const tl="1229.1452";', PICK_COMMON + SP_HELPERS + 'const tl="1229.1452";'),
    ('be.value=Number(e.gender)||0}catch{',
     'be.value=Number(e.gender)||0,spMpnm.value=(m&&m.burial_place)||""}catch{'),
]
SP_TAIL = ''

# ============================================================
# 5) 热力图：葬地按已打点坐标本地聚合（不再依赖地理编码）
# ============================================================
HM_FN = r'''const MM={t:0,m:{}};
async function HM(ps){try{if(Date.now()-MM.t>6e4){const r=await Q.get("/burial-places");const m={};(r.data.list||[]).forEach(o=>{const a=String(o.alias||"").split(/[,，、;；]/).map(s=>s.trim()).find(s=>s.indexOf("→")===0);if(a)m[o.name]=a.slice(1).trim()});MM.m=m;MM.t=Date.now()}}catch(e){}
const mp=new Map(),out=[];(ps||[]).forEach(o=>{const tg=MM.m[o.name]||o.name,k=tg+"|"+o.lng+","+o.lat;let g=mp.get(k);if(!g){g=Object.assign({},o,{name:tg});mp.set(k,g);out.push(g)}else{g.count=(Number(g.count)||0)+(Number(o.count)||0)}});return out}
var __ftMC={t:0,l:null};
async function __ftMembers(){if(__ftMC.l&&Date.now()-__ftMC.t<12e4)return __ftMC.l;
const r=await fetch("/api/members",{headers:{Authorization:"Bearer "+(localStorage.getItem("token")||"")}});const j=await r.json();
__ftMC={t:Date.now(),l:Array.isArray(j)?j:(j.list||[])};return __ftMC.l}
async function __ftHeatBurial(){var bp=await window.__ftBP(),ms=await __ftMembers();
var rt=window.__ftRoot,grp={},order=[];
bp.forEach(function(x){var r=rt(x);if(!grp[r]){grp[r]={name:r,lng:0,lat:0,count:0,names:[]};order.push(r)}
var g=grp[r];if(Number(x.lng)&&Number(x.lat)){if(!g.lng||Number(x.verified)){g.lng=Number(x.lng);g.lat=Number(x.lat)}}});
var bn={},names=[];bp.forEach(function(x){if(x&&x.name){bn[x.name]=x;names.push(x.name)}});
var cands=names.concat(order.filter(function(r){return !bn[r]}));cands.sort(function(a,b){return b.length-a.length});
var PRE=/^(?:合葬于|葬于|葬在|改葬于|迁葬于|附葬于|葬|改葬|迁葬|改迁|移葬|附葬)/;
ms.forEach(function(m){var t=String(m.burial_place||"").replace(/[\s\u3000]+/g,"");if(!t)return;
var alt=t.replace(PRE,""),hit="";
for(var i=0;i<cands.length;i++){var c=cands[i];if(t.indexOf(c)===0||alt.indexOf(c)===0){hit=c;break}}
if(!hit)for(var j=0;j<cands.length;j++){var c2=cands[j];if(c2.length<3)continue;if(t.indexOf(c2)>0||alt.indexOf(c2)>0){hit=c2;break}}
if(!hit)return;
var rn=bn[hit]?rt(bn[hit]):hit,g=grp[rn];if(!g)return;g.count++;
if(m.name)g.names.push(m.name);else if(m.surname||m.given_name)g.names.push((m.surname||"")+(m.given_name||""))});
var pts=[],pend=0,tot=0;
order.forEach(function(r){var g=grp[r];if(g.lng&&g.lat){pts.push({name:g.name,lng:g.lng,lat:g.lat,count:g.count,names:g.names});tot+=g.count}else if(g.count>0)pend++});
return {configured:true,points:pts,points_by_field:[{kind:"burial",label:"葬地",points:pts,total:tot}],visible_members:tot,pending:pend,failed:0,total_places:order.length,hint:""}}
'''

BANNER_OLD = '((e.geo||{})[te.value]||[]).length?"":"当前筛选下没有可用于该视图的数据（成员资料里需填写「籍贯 / 现居地 / 葬地」）"'
BANNER_NEW = '((e.geo||{})[te.value]||[]).length||(z.value&&N.value.length)?"":"当前筛选下没有可用于该视图的数据（成员资料里需填写「籍贯 / 现居地 / 葬地」）"'

HM_NEW_MARK = (
    '_.circleMarker([n,i],{radius:7,color:"#ffffff",weight:1,fillColor:"#8e2b20",fillOpacity:1,interactive:!0})'
    '.bindTooltip(__ftLbl()+"："+de(o.name||"")+"<br/><b>"+r+"</b> 人"'
    '+(o.names&&o.names.length?"<br/><span style=\'color:#999\'>"+de(o.names.slice(0,10).join("、"))+(o.names.length>10?" 等":"")+"</span>":""),{sticky:!0}).addTo(Y)'
)

HM_HELPER_JS = r'''function __ftInRing(lng,lat,ring){var c=!1,i=0,j=ring.length-1;for(;i<ring.length;j=i++){var xi=ring[i][0],yi=ring[i][1],xj=ring[j][0],yj=ring[j][1];if(((yi>lat)!=(yj>lat))&&(lng<(xj-xi)*(lat-yi)/(yj-yi)+xi))c=!c}return c};
function __ftMap(mode,base,fc){
if(mode!=='burial'||!N.value||!N.value.length||!fc||!fc.features)return null;
var fs=fc.features,boxes=[],out={},hitTotal=0;
fs.forEach(function(x){var b=[999,999,-999,-999];
(function w(rs){rs.forEach(function(r){if(typeof r[0]==='number'){if(r[0]<b[0])b[0]=r[0];if(r[1]<b[1])b[1]=r[1];if(r[0]>b[2])b[2]=r[0];if(r[1]>b[3])b[3]=r[1]}else w(r)})})((x.geometry&&x.geometry.coordinates)||[]);
boxes.push(b)});
N.value.forEach(function(p){var lng=Number(p.lng),lat=Number(p.lat);if(!isFinite(lng)||!isFinite(lat))return;
var nm='';
for(var k=0;k<fs.length;k++){var b=boxes[k];if(lng<b[0]||lng>b[2]||lat<b[1]||lat>b[3])continue;
var g=fs[k].geometry,hit=!1;
if(g&&g.type==='Polygon'){for(var r=0;r<g.coordinates.length;r++){if(__ftInRing(lng,lat,g.coordinates[r])){hit=!0;break}}}
else if(g&&g.type==='MultiPolygon'){for(var q=0;q<g.coordinates.length&&!hit;q++){var poly=g.coordinates[q];for(var r2=0;r2<poly.length;r2++){if(__ftInRing(lng,lat,poly[r2])){hit=!0;break}}}}
if(hit){nm=(fs[k].properties&&fs[k].properties.name)||'';break}}
if(nm){out[nm]=(out[nm]||0)+(Number(p.count)||1);hitTotal++}});
return hitTotal?out:null};
function __ftLbl(){var f=te.value;return f==="burial"?"葬地":f==="current"?"现居地":f==="native"?"祖籍":"落点"};
function __ftPickNames(regionName,fc){if(!regionName||!fc||!fc.features||!N.value||!N.value.length)return [];
var fs=fc.features,boxes=[],out=[];
fs.forEach(function(x){var b=[999,999,-999,-999];
(function w(rs){rs.forEach(function(r){if(typeof r[0]==='number'){if(r[0]<b[0])b[0]=r[0];if(r[1]<b[1])b[1]=r[1];if(r[0]>b[2])b[2]=r[0];if(r[1]>b[3])b[3]=r[1]}else w(r)})})((x.geometry&&x.geometry.coordinates)||[]);
boxes.push(b)});
N.value.forEach(function(p){var lng=Number(p.lng),lat=Number(p.lat);if(!isFinite(lng)||!isFinite(lat))return;
for(var k=0;k<fs.length;k++){var b=boxes[k];if(lng<b[0]||lng>b[2]||lat<b[1]||lat>b[3])continue;
var nm=(fs[k].properties&&fs[k].properties.name)||'';if(nm!==regionName)continue;
var g=fs[k].geometry,hit=!1;
if(g&&g.type==='Polygon'){for(var r=0;r<g.coordinates.length;r++){if(__ftInRing(lng,lat,g.coordinates[r])){hit=!0;break}}}
else if(g&&g.type==='MultiPolygon'){var pp=g.coordinates;for(var q=0;q<pp.length&&!hit;q++){for(var r2=0;r2<pp[q].length;r2++){if(__ftInRing(lng,lat,pp[q][r2])){hit=!0;break}}}}
if(hit){if(p.names&&p.names.length){p.names.forEach(function(x){out.push(x)})}else if(p.name){out.push(p.name)}break}}});
return out};'''

HM_TIP_OLD = '${t}：${f} 人'
HM_TIP_NEW = HM_TIP_OLD

HM_PATCHES = [
    ('const l=e.burial||[];a.push({key:"burial",field:"burial",list:l,total:l.reduce((o,n)=>o+(n.count||0),0)})',
     'const l=[],lb=e.burial||[];a.push({key:"burial",field:"burial",list:l,total:lb.reduce((o,n)=>o+(n.count||0),0)})'),
    ('_.circleMarker([n,i],{radius:4,color:"#ffffff",weight:1,fillColor:"#8e2b20",fillOpacity:1,interactive:!1}).addTo(Y)',
     HM_NEW_MARK),
    (HM_TIP_OLD, HM_TIP_NEW),
    ('${f||"无数据"}', '${f||(z.value&&N.value.length?("图上有 "+N.value.length+" 个落点，鼠标移到落点上看人数"):"无数据")}'),
    ('B.value=e.data}catch{}',
     'B.value=e.data,B.value.geo&&(B.value.geo.burial=[]),B.value.city&&(B.value.city.burial={})}catch{}'),
    ('.map(([m,p])=>`${m}：${p} 人`).join("<br/>")',
     '.filter(([m,p])=>p>0).map(([m,p])=>`${m}：${p} 人`).join("<br/>")'),
    (BANNER_OLD, BANNER_NEW),
    ('async function Fe(e=!1){if(!z.value){He.value=0;return}', HM_FN + 'async function Fe(e=!1){if(!z.value){He.value=0;return}'),
    ('function lt(){', HM_HELPER_JS + 'function lt(){'),
    ('async function Fe(e=!1){if(!z.value){He.value=0;return}',
     'async function Fe(e=!1){if(!z.value){He.value=0;return}\nif(te.value==="burial"){dt.value=!0;try{var _hb=await __ftHeatBurial();ie.value=!!_hb.configured,N.value=_hb.points,pe.value=_hb.points_by_field,He.value=_hb.visible_members,le.value=_hb.pending,oe.value=0,Ta.value=_hb.total_places,Ye.value=""}catch(_e3){ie.value=!1,N.value=[],pe.value=[],He.value=0}finally{dt.value=!1}return}'),
    ('ie.value=!!l.configured,N.value=l.points||[]', 'ie.value=!!l.configured,N.value=await HM(l.points||[])'),
    ('const o=(a.geo||{})[e]||[],n=Math.max(1,...o.map(r=>r.count));fe.value=o.length?Math.max(...o.map(r=>r.count||0)):0;const i={};o.forEach(r=>{i[r.province]=r.count||0}),l(st,i,n,!1)',
     'const o=(a.geo||{})[e]||[];let n=Math.max(1,...o.map(r=>r.count));fe.value=o.length?Math.max(...o.map(r=>r.count||0)):0;let i={};o.forEach(r=>{i[r.province]=r.count||0});if(e==="burial"&&z.value){const __pm=__ftMap(e,i,st);if(__pm){i=__pm;n=Math.max(1,...Object.values(__pm));fe.value=n}}l(st,i,n,!1)'),
    ('const o=((a.city||{})[e]||{})[$.prov]||[],n=Math.max(1,...o.map(u=>u.count));fe.value=o.length?Math.max(...o.map(u=>u.count||0)):0;const i={};o.forEach(u=>{i[u.name]=u.count||0});const r=l(se,i,n,!0)',
     'const o=((a.city||{})[e]||{})[$.prov]||[];let n=Math.max(1,...o.map(u=>u.count));fe.value=o.length?Math.max(...o.map(u=>u.count||0)):0;let i={};o.forEach(u=>{i[u.name]=u.count||0});if(e==="burial"&&z.value){const __cm=__ftMap(e,i,se);if(__cm){i=__cm;n=Math.max(1,...Object.values(__cm));fe.value=n}}const r=l(se,i,n,!0)'),
    ('const i=await Q.get("/heatmap/members",{params:n});Ce.value=i.data.list||[]}catch{Ce.value=[]}finally{je.value=!1}}',
     'const i=await Q.get("/heatmap/members",{params:n});Ce.value=i.data.list||[]}catch{Ce.value=[]}try{if(!Ce.value.length&&a==="burial"&&z.value&&N.value.length){var _fc=t?se:st,_pn=__ftPickNames(t||e,_fc);if(_pn.length){if(!window.__ftBurialRows){var _rr=await Q.get("/heatmap/members",{params:{field:"burial"}});window.__ftBurialRows=_rr.data.list||[]}var _set={};_pn.forEach(function(x){var k=String(x||"").trim();if(k)_set[k]=1});Ce.value=window.__ftBurialRows.filter(function(x){return _set[String(x.name||"").trim()]})}}}catch(_e){}finally{je.value=!1}}'),
]

# ============================================================
# 6) 详情页 📍（沿用，走新解析器）
# ============================================================
MD_ANCHOR = 'a("div",Oa,[e[78]||(e[78]=a("span",{class:"label"},"葬地",-1)),a("span",null,u(r.burial_place||"—"),1)])'
MD_LINK = (
    ',a("a",{class:"ft-map",style:{marginLeft:"6px",cursor:"pointer",color:"#409eff"},'
    'title:"在地图上查看葬地",onClick:()=>{const w=window.open("about:blank","_blank");(async()=>{try{'
    'const mr=await fetch("/api/members/"+r.id+"/detail",{' + AUTH + '});const mj=await mr.json();'
    'const bp=mj.burial_place||r.burial_place||"";if(!bp){if(w)w.close();alert("该成员尚未填写葬地");return}'
    'const it=window.__ftResolveBurial?await window.__ftResolveBurial(bp):null;'
    'if(it&&w){w.location.href="https://uri.amap.com/marker?position="+it.lng+","+it.lat+"&name="+encodeURIComponent(it.name)+"&coordinate=gaode&callnative=0"}'
    'else{if(w)w.close();alert("该葬地还没有坐标，请到「📍 葬地地名」页对应地名打点，或在成员编辑里点「📍 地图打点」。")}'
    '}catch(err){if(w)w.close();alert("查询葬地坐标失败："+err.message)}})()}},"📍")'
)
MD_NEW = MD_ANCHOR[:-2] + MD_LINK + "])"

# ============================================================
# 7) 地名库（归并/拆分/打点直存）
# ============================================================
BPV_GROUP_FN = r'''const BGG=t=>{const rs=(t||[]).map(o=>{const a=String(o.alias||""),sg=a.split(/[,，、;；]/).map(s=>s.trim()).filter(Boolean),mm=sg.find(s=>s.indexOf("→")===0);return Object.assign({},o,{_mg:mm?mm.slice(1).trim():"",_al:sg.filter(s=>s.indexOf("→")!==0)})});
const mp=new Map(),out=[];
rs.forEach(o=>{const k=o._mg||o.name;let g=mp.get(k);if(!g){g={name:k,alias:"",level:o.level,lng:0,lat:0,ref_count:0,raw_sample:"",variants:[],_tags:[],_raw:[]};mp.set(k,g);out.push(g)}
g.variants.push(o);g.ref_count+=(Number(o.ref_count)||0);if(o.level)g.level=o.level;
if(o._mg){if(o.name!==k)g._tags.push(o.name)}else{g._tags=g._tags.concat(o._al)}
if(o.raw_sample)g._raw.push(o.raw_sample);
if(Number(o.lng)&&Number(o.lat)){if(!g.lng||Number(o.verified)){g.lng=Number(o.lng);g.lat=Number(o.lat)}}});
out.forEach(g=>{g.alias=Array.from(new Set(g._tags.map(s=>String(s||"").trim()).filter(Boolean))).join("、");g.raw_sample=g._raw.join("；").slice(0,300);g.merged=g.variants.length>1});
return out};
const vv=r([]),gg=ne(()=>BGG(w.value)),ggA=ne(()=>BGG(tt.value));
async function doMerge(tg){const list=tt.value.filter(x=>x.name.indexOf(tg)===0);if(!list.length){v.warning("没有名称以「"+tg+"」开头的条目");return}
try{for(const x of list){const a=String(x.alias||"").split(/[,，、;；]/).map(s=>s.trim()).filter(s=>s&&s.indexOf("→")!==0);if(x.name!==tg)a.push("→"+tg);await U.put("/burial-places",{name:x.name,alias:a.join(","),level:x.level||"",lng:Number(x.lng)||0,lat:Number(x.lat)||0,source:Number(x.lng)?"manual":"",verified:Number(x.lng)?1:0,note:x.note||""})}
v.success("已归并 "+list.length+" 条到「"+tg+"」");await b()}catch(o){v.error("归并失败："+((o.response&&o.response.data&&o.response.data.error)||o.message))}}
function MGJ(t){const ov=document.createElement("div");
ov.style.cssText="position:fixed;left:0;top:0;right:0;bottom:0;background:rgba(0,0,0,.35);z-index:3000;display:flex;align-items:center;justify-content:center";
const box=document.createElement("div");
box.style.cssText="background:#fff;border-radius:8px;padding:18px 20px 14px;width:360px;box-shadow:0 6px 24px rgba(0,0,0,.2);font-family:inherit";
box.innerHTML='<div style="font-size:15px;font-weight:600;margin-bottom:6px;color:#303133">归并到哪个规范地名？</div><div style="font-size:12px;color:#909399;line-height:1.6;margin-bottom:10px">名称以它开头的条目会一起归并到该地名，打点坐标与引用人数合并显示；可用「拆分」撤销。</div><input id="mg-in" style="width:100%;height:32px;border:1px solid #dcdfe6;border-radius:4px;padding:0 8px;font-size:14px;box-sizing:border-box;outline:none"><div style="text-align:right;margin-top:14px"><button id="mg-c" style="height:30px;padding:0 14px;margin-right:8px;border:1px solid #dcdfe6;background:#fff;border-radius:4px;cursor:pointer">取消</button><button id="mg-ok" style="height:30px;padding:0 16px;border:0;background:#409eff;color:#fff;border-radius:4px;cursor:pointer">确定</button></div>';
ov.appendChild(box);document.body.appendChild(ov);
const inp=box.querySelector("#mg-in");inp.value=t.name;setTimeout(()=>{inp.focus();inp.select()},30);
const close=()=>{ov.remove()};
inp.onkeydown=e=>{if(e.key==="Enter")box.querySelector("#mg-ok").click();if(e.key==="Escape")close()};
box.querySelector("#mg-c").onclick=close;
box.querySelector("#mg-ok").onclick=async()=>{const tg=(inp.value||"").trim();if(!tg){inp.focus();return}close();await doMerge(tg)};
ov.onclick=e=>{if(e.target===ov)close()}}
async function CFJ(g){try{for(const x of g.variants){const a=String(x.alias||"").split(/[,，、;；]/).map(s=>s.trim()).filter(s=>s&&s.indexOf("→")!==0);await U.put("/burial-places",{name:x.name,alias:a.join(","),level:x.level||"",lng:Number(x.lng)||0,lat:Number(x.lat)||0,source:Number(x.lng)?"manual":"",verified:Number(x.lng)?1:0,note:x.note||""})}
v.success("已拆分，恢复为 "+g.variants.length+" 个独立地名");await b()}catch(o){v.error("拆分失败："+o.message)}}
'''

_JS_PICKINIT = (
 'function __pickInit(){var sp=new URLSearchParams(location.search);'
 'var kw=sp.get("kw")||"";if(!kw)return;if(sp.get("pick")==="1")window.__pickMode=1;'
 'if(M.value!==kw){M.value=kw;b();return}'
 'if(window.__pickDone)return;window.__pickDone=1;'
 'if(window.__pickMode&&gg.value.length){var g=gg.value[0];j(g);'
 'v.info("在地图上点选位置，确定后会把坐标写入「"+(g.name||kw)+"」"+(g.variants&&g.variants.length>1?"（同组 "+g.variants.length+" 条一起更新）":""))}}'
)

BPV_PATCHES = [
    ('w=r([]),$=r(!1)', 'w=r([]),tt=r([]),$=r(!1)'),
    ('G=ne(()=>w.value.filter(t=>t.lng&&t.lat).length)',
     'G=ne(()=>ggA.value.filter(t=>t.lng&&t.lat).length)'),
    ('w.value=o.list||[],P.value=o.total_refs||0,D.value=o.variants||0',
     'w.value=o.list||[],tt.value=w.value,P.value=o.total_refs||0,D.value=o.variants||0,M.value||E.value?(tt.value=((await U.get("/burial-places")).data.list||[])):0,__pickInit()'),
    ('d("b",null,p(w.value.length),1)', 'd("b",null,p(ggA.value.length),1)'),
    ('"init-lng":110.6361,"init-lat":26.8398,"init-zoom":12',
     '"init-lng":(Number(n.value&&n.value.lng)||(function(){var q=w.value.filter(function(t){return t.lng&&t.lat});if(!q.length)return 105.000000;var s=0;q.forEach(function(t){s+=Number(t.lng)});return s/q.length})()),"init-lat":(Number(n.value&&n.value.lat)||(function(){var q=w.value.filter(function(t){return t.lng&&t.lat});if(!q.length)return 35.000000;var s=0;q.forEach(function(t){s+=Number(t.lat)});return s/q.length})()),"init-zoom":(n.value&&Number(n.value.lng)?16:13)'),
    ('async function Q(){var t,e;B.value=!0;', BPV_GROUP_FN + 'async function Q(){var t,e;B.value=!0;'),
    ('function j(t){n.value={...t,alias:t.alias||"",note:t.note||""},x.value=!0}',
     _JS_PICKINIT + 'function j(t){vv.value=t.variants||[],n.value={...t,alias:t.alias||"",note:t.note||""},x.value=!0}'),
    ('function q(){f.value=!1,x.value=!0}',
     'function q(){vv.value=(gg.value.find(function(o){return o.name===n.value.name})||{}).variants||[],f.value=!1,x.value=!0}'),
    ('function A({lng:t,lat:e}){n.value.lng=t,n.value.lat=e,f.value=!0}',
     'async function A({lng:t,lat:e}){if(window.__pickMode&&!(vv.value.length>1)){try{await U.put("/burial-places",{name:n.value.name,alias:n.value.alias||"",level:n.value.level||"",lng:Number(t)||0,lat:Number(e)||0,source:"manual",verified:1,note:n.value.note||""});n.value.lng=t,n.value.lat=e;v.success("已为「"+(n.value.name||"")+"」打点："+Number(t).toFixed(6)+","+Number(e).toFixed(6));await b();setTimeout(function(){try{window.close()}catch(e){}},1500)}catch(o){v.error("打点失败："+((o.response&&o.response.data&&o.response.data.error)||o.message))}return}if(vv.value.length>1){try{for(const o of vv.value){await U.put("/burial-places",{name:o.name,alias:o.alias||"",level:o.level||"",lng:Number(t)||0,lat:Number(e)||0,source:"manual",verified:1,note:o.note||""})}n.value.lng=t,n.value.lat=e;v.success("已为 "+vv.value.length+" 条同组地名打点："+Number(t).toFixed(6)+","+Number(e).toFixed(6));await b();if(window.__pickMode){setTimeout(function(){try{window.close()}catch(e){}},1500)}}catch(o){v.error("打点失败："+((o.response&&o.response.data&&o.response.data.error)||o.message))}return}n.value.lng=t,n.value.lat=e,f.value=!0}'),
    ('async function J(){var t,e;if(!n.value.name)return v.warning("地名不能为空");',
     'async function J(){var t,e;if(vv.value.length>1){try{for(const o of vv.value){await U.put("/burial-places",{name:o.name,alias:o.alias||"",level:o.level||"",lng:Number(n.value.lng)||0,lat:Number(n.value.lat)||0,source:"manual",verified:1,note:n.value.note||""})}v.success("已同步 "+vv.value.length+" 条同组地名");f.value=!1;await b()}catch(o){v.error("保存失败："+((o.response&&o.response.data&&o.response.data.error)||o.message))}return}if(!n.value.name)return v.warning("地名不能为空");'),
    ('d("span",ve,p(l.name),1),l.level?',
     'd("span",ve,p(l.name),1),l.merged?(m(),_(F,{key:9,size:"small",type:"success",class:"bp-lv"},{default:s(()=>[u("已归并 "+p(l.variants.length)+" 条",-1)]),_:2},1024)):C("",!0),l.level?'),
    ('{data:w.value,border:""', '{data:gg.value,border:""'),
    ('a(c,{size:"small",onClick:S=>R(l)},{default:s(()=>[...e[21]||(e[21]=[u("编辑",-1)])]),_:1},8,["onClick"]),',
     'l.merged?C("",!0):(m(),_(c,{key:5,size:"small",onClick:S=>R(l)},{default:s(()=>[...e[21]||(e[21]=[u("编辑",-1)])]),_:1},8,["onClick"])),a(c,{size:"small",type:"success",plain:"",onClick:S=>MGJ(l)},{default:s(()=>[...e[26]||(e[26]=[u("归并",-1)])]),_:1},8,["onClick"]),l.merged?(m(),_(c,{key:4,size:"small",type:"warning",plain:"",onClick:S=>CFJ(l)},{default:s(()=>[...e[27]||(e[27]=[u("拆分",-1)])]),_:2},1032,["onClick"])):C("",!0),'),
    ('label:"操作",width:"190"', 'label:"操作",width:"264"'),
]

SZ_HELPER_JS = ('function __spn(o){var p=String((o&&o.personal_name)||"").replace(/\\s+/g,""),'
                'n=String((o&&o.name)||"").replace(/\\s+/g,"");'
                'if(p&&n&&Array.from(p).length<Array.from(n).length&&n.indexOf(p)===0)return n;'
                'return p||n||""}')
SZ_PATCHES = [
    ('function fs(e){const t=[];return e.birth_death&&t.push(e.birth_death)',
     SZ_HELPER_JS + '\nfunction fs(e){const t=[];return e.birth_death&&t.push(e.birth_death)'),
    ('const o=a.personal_name||a.name||""', 'const o=__spn(a)'),
    ('const g=be.value&&d.personal_name||d.name', 'const g=__spn(d)'),
]

# ============================================================
PATCHES = {
    "BurialPlacesView-DpU-11_0p2.js": BPV_PATCHES,
    "HeatmapView-CogRWzPqp2.js": HM_PATCHES,
    "MapPicker-DdRx__qmp2.js": MP_PATCHES,
    "MemberDetail-Co_mjd0cp2.js": [(MD_ANCHOR, MD_NEW)],
    "aiCheck-DNB0CLMlp2.js": AC_PATCHES,
    "SpouseDetail-Bii909unp2.js": SP_PATCHES,
    "SuZhuTiView-I1-Y5Ghip2.js": SZ_PATCHES,
}
TAILS = {
    "aiCheck-DNB0CLMlp2.js": AC_TAIL,
    "SpouseDetail-Bii909unp2.js": SP_TAIL,
}

names = sorted(f for f in os.listdir(A) if f.endswith("p2.js"))
out = {}
for f in names:
    s = open(os.path.join(A, f), encoding="utf-8").read()
    if f in PATCHES:
        for old, new in PATCHES[f]:
            if s.count(old) != 1:
                print("FAIL", f, s.count(old), old[:70])
                sys.exit(2)
            s = s.replace(old, new)
    if f in TAILS:
        s = s + TAILS[f]
    if f.startswith("index-") and f.endswith("p2.js"):
        s = s + RESOLVER
    if f.startswith("MapPicker-"):
        s = s + '\n;try{window.__ftL=C}catch(e){}'
    s = s.replace("p2.js", NEW)
    s = s.replace("@@MPF@@", "MapPicker-DdRx__qm" + NEW)
    out[f] = s

for f, s in out.items():
    open(os.path.join(A, f.replace("p2.js", NEW)), "w", encoding="utf-8").write(s)

h = open(IDX, encoding="utf-8").read()
for i in range(2, 48):
    h = h.replace("p%d.js" % i, NEW)
open(IDX, "w", encoding="utf-8").write(h)
print("done", len(out))
