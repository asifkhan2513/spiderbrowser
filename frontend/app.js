"use strict";
// Only this embedded document receives the WebView2 message bridge.
const $ = id => document.getElementById(id);
const bridge = window.chrome.webview;
const send = (action, value = "", id = 0, config) => bridge.postMessage({action, value, id, config});
let state, noticeTimer;
const paths = {
  bolt:"M14 2 4 14h7l-1 8 10-13h-7Z",spark:"M10 4Q10 12 2 13 10 14 10 22 11 14 19 13 11 12 10 4ZM18 2v6m-3-3h6",
  pin:"m15 3 6 6-3 1-4 5-1 4-8-8 4-1 5-4ZM9 15l-6 6",split:"M3 4h18v16H3zM12 4v16",
  key:"M13 9a5 5 0 1 1 3 4L8 21H3v-5l3-3h3l4-4ZM18 6v1",file:"M5 2h9l5 5v15H5zM14 2v6h5M8 13h8M8 17h5",
  wallet:"M20 9V6H5a2 2 0 0 1 0-4h13v4M3 4v14q0 2 2 2h15v-5m1-6h-5a3 3 0 1 0 0 6h5zM16 12h.5",
  side:"M3 4h18v16H3zM9 4v16",menu:"M4 6h16M4 12h16M4 18h16",
  addons:"M4 5h6a3 3 0 1 1 6 0h4v6a3 3 0 1 0 0 6v3H4v-5a3 3 0 1 0 0-6Z",
  play:"M4 5h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V7q0-2 2-2ZM10 9l5 3-5 3Z",
  expand:"M3 9V3h6m6 0h6v6M3 15v6h6m6 0h6v-6",exit:"M10 4H4v16h6m-1-8h12m-5-5 5 5-5 5",
  spider:"M12 2v3m-3 5a3 3 0 1 1 6 0m-3-1c-6 0-6 11 0 13 6-2 6-13 0-13ZM9 11 5 8 4 3m4 10-5-2-2-4m7 8-5 1-2 4m8-3-3 2-1 4m10-12 4-3 1-5m-4 10 5-2 2-4m-7 8 5 1 2 4m-8-3 3 2 1 4",
  plus:"M12 5v14M5 12h14",close:"M6 6l12 12M6 18 18 6",
  back:"M20 12H4m7-7-7 7 7 7", forward:"M4 12h16m-7-7 7 7-7 7",
  home:"M3 11l9-8 9 8v10h-7v-7h-4v7H3Z",
  reload:"M20 10a8.5 8.5 0 1 0-1 7M20 4v6h-6",
  globe:"M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M3 12h18M12 3c-5 5-5 13 0 18 5-5 5-13 0-18Z",
  star:"m12 3 2.9 5.8 6.4 1-4.6 4.5 1.1 6.4-5.8-3-5.8 3 1.1-6.4-4.6-4.5 6.4-1Z",
  shield:"m12 2 8 3v6q0 7-8 11-8-4-8-11V5Zm-4 10 3 3 5-6",
  download:"M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4",
  history:"M3 4v6h6M3 10a9 9 0 1 1 1 7m8-10v6l4 2",
  library:"M4 4v16m4-16v16m4-16v16m3-15 5 14",
  settings:"M4 6h4m4 0h8M4 12h9m4 0h3M4 18h3m4 0h9M8 4h4v4H8zm5 6h4v4h-4zm-6 6h4v4H7z",
  search:"M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0m-2 5 6 6"
};
function icon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg","svg");
  svg.setAttribute("viewBox","0 0 24 24");
  svg.setAttribute("aria-hidden","true");
  const path = document.createElementNS(svg.namespaceURI,"path");
  path.setAttribute("d",paths[name]);
  svg.append(path);
  return svg;
}
document.querySelectorAll("[data-icon]").forEach(el => el.append(icon(el.dataset.icon)));

// A pair of curved radial nets, drawn without an external image or font.
function drawWeb(x,y) {
  const point = (r,i) => [x+r*Math.cos(i*Math.PI/9), y+r*Math.sin(i*Math.PI/9)];
  let d = "";
  for (let i=0; i<18; i++) {
    d += "M"+[x,y]+"L"+point(600,i);
    for(let r=55; r<610; r+=65) d += "M"+point(r,i)+"Q"+point(r*.88,i+.5)+" "+point(r,i+1);
  }
  const path = document.createElementNS($("web").namespaceURI,"path");
  path.setAttribute("d",d);
  $("web").append(path);
}
drawWeb(-135,-120);
drawWeb(1590,890);

// Build all page-derived strings as text nodes, never as trusted markup.
function el(tag,text,cls) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (cls) node.className = cls;
  return node;
}
function button(title,fn,symbol) {
  const b=el("button");
  b.title=title;
  b.setAttribute("aria-label",title);
  b.onclick=fn;
  if(symbol) b.append(icon(symbol));
  return b;
}
function renderTabs(s) {
  const tabs=s.tabs.map(t=>{
    const row=el("div",undefined,"tab"+(t.id===s.active?" active":""));
    row.classList.toggle("pinned",!!t.pinned);
    row.classList.toggle("paired",s.split?.includes(t.id));
    const select=button(t.title,()=>send("switch","",t.id),t.pinned?"pin":t.loading?"reload":t.url==="spider:start"?"spider":"globe");
    select.setAttribute("role","tab");
    select.setAttribute("aria-selected",t.id===s.active);
    select.append(el("span",t.title));
    const close=()=>send("close","",t.id);
    row.onauxclick=e=>{if(e.button===1) close()};
    row.append(select,button("Close tab",close,"close"));
    return row;
  });
  $("tabs").replaceChildren(...tabs);
  if(state?.active!==s.active) $("tabs").querySelector(".active")?.scrollIntoView({inline:"nearest"});
}
function shortcuts(s) {
  const favorites=[...(s.bookmarks||[])];
  for(const name of ["Wikipedia","GitHub","Reddit","YouTube","DuckDuckGo"]){
    const url=name==="Wikipedia"?"https://www.wikipedia.org/":"https://"+name.toLowerCase()+".com/";
    if(!favorites.some(b=>b.url===url)) favorites.push({title:name,url});
  }
  $("shortcuts").replaceChildren(...favorites.slice(0,5).map(b=>{
    const item=button(b.url,()=>send("navigate",b.url));
    item.append(el("b",b.title.slice(0,1).toUpperCase()),el("span",b.title,"clip"));
    return item;
  }));
}
function bytes(n) {
  const i=Math.max(0,Math.min(3,Math.floor(Math.log2(n||1)/10)));
  return (n/1024**i).toFixed(i?1:0)+" "+["B","KB","MB","GB"][i];
}
function library() {
  const section=state.panel, downloads=section==="downloads";
  $("filter").hidden=downloads;
  const term=$("filter").value.trim().toLowerCase();
  const entries=(state[section]||[]).filter(b=>downloads||(b.title+" "+b.url).toLowerCase().includes(term));
  const rows=entries.slice(0,visibleCount).map(b=>{
    const row=el("div",undefined,"entry");
    if(downloads) {
      const info=el("div",undefined,"item");
      info.append(el("strong",b.path,"clip"),el("span",b.state+" · "+bytes(b.received)+(b.total>0?" of "+bytes(b.total):"")));
      info.title=b.path;
      const p=el("progress");
      if(b.total>0){p.max=b.total;p.value=b.received}
      row.append(info);
      if(b.state==="Downloading"){info.append(p);row.append(button("Cancel download",()=>send("cancel","",b.id),"close"))}
    } else {
      const open=button(b.url,()=>send("navigate",b.url));
      open.className="item";
      open.append(el("strong",b.title,"clip"),el("span",b.url,"clip"));
      row.append(open);
      if(section==="bookmarks") row.append(button("Remove bookmark",()=>send("bookmark",b.url),"close"));
      else row.append(el("span",new Date(b.date).toLocaleString()));
    }
    return row;
  });
  if(entries.length>visibleCount){
    const more=button("Show more",()=>{visibleCount+=100;library()});
    more.textContent="Show more";rows.push(more);
  }
  $("results").replaceChildren(...(rows.length?rows:[el("p",term?"No matches.":"No "+(section==="history"?"visits":section)+" yet.")]));
}
function render(s) {
  const t=s.tabs.find(tab=>tab.id===s.active);
  if(!t)return;
  const previous=state, changed=previous?.panel!==s.panel;
  document.documentElement.classList.toggle("light",s.config.theme==="light");
  if(s.active!==previous?.active||String(s.split)!==String(previous?.split)||JSON.stringify(s.tabs)!==JSON.stringify(previous?.tabs)) renderTabs(s);
  state=s;
  renderNavigation(s,previous);
  renderFeatures(s,t,changed);
  if(changed || previous?.active!==s.active) dismiss();
  const start=t.url==="spider:start";
  $("start").hidden=!!s.panel||!start;
  $("panel").hidden=!s.panel;
  if(s.active!==previous?.active||document.activeElement!==$("address")) $("address").value=start?"":t.url;
  $("query").placeholder="Search with "+s.config.engine+" or enter address";
  $("star").disabled=start;
  $("star").classList.toggle("saved",(s.bookmarks||[]).some(b=>b.url===t.url));
  $("count").textContent=s.blocked;
  $("shield").classList.toggle("enabled",s.config.block);
  $("shield").title=(s.config.block?"Disable":"Enable")+" ad blocking · "+s.blocked+" blocked this session";
  $("reload").dataset.do=t.loading?"stop":"reload";
  $("reload").title=t.loading?"Stop":"Reload (Ctrl+R)";
  $("reload").replaceChildren(icon(t.loading?"close":"reload"));
  document.querySelector('[data-do="back"]').disabled=!t.back;
  document.querySelector('[data-do="forward"]').disabled=!t.forward;
  if(s.notice){
    clearTimeout(noticeTimer);
    $("notice").textContent=s.notice;
    $("notice").hidden=false;
    noticeTimer=setTimeout(()=>$("notice").hidden=true,3600);
  }
  if(start&&!s.panel) {
    shortcuts(s);
    if(previous?.active!==s.active) {
      $("query").value="";
      focusAddress();
    }
  }
  if(changed) {
    visibleCount=100;
    $("filter").value="";
    document.querySelector(".content").scrollTop=0;
  }
  document.querySelectorAll("aside button").forEach(b=>b.classList.toggle("active",b.dataset.do===s.panel));
  if(!s.panel)return;
  $("heading").textContent=({privacy:"Privacy protections",passwords:"Passwords & autofill",wallet:"Wallet",studio:"PDF & media tools",manager:"Extensions"})[s.panel]||s.panel[0].toUpperCase()+s.panel.slice(1);
  const prefs=s.panel==="settings";
  $("preferences").hidden=!prefs;
  $("manager").hidden=s.panel!=="manager";
  $("library").hidden=!(["history","bookmarks","downloads"].includes(s.panel));
  const extra=document.querySelector(".extra:not([hidden])");
  if(extra)return;
  if(s.panel==="manager"){renderPackages(s);return}
  if(!prefs){library();return}
  if(changed||s.notice==="Settings saved"){
    const fields=$("settingsForm").elements;
    for(const key of ["theme","downloads","engine","home"])fields[key].value=s.config[key];
  }
  for(const key of ["block","sidebar","bookmarksBar","youtubeCompat","httpsOnly","lite","passwords","autofill"]){
    const field=$("settingsForm").elements[key];if(field&&(changed||previous?.config[key]!==s.config[key]||s.notice==="Settings saved"))field.checked=s.config[key];
  }
  $("extensionDir").textContent=s.dir+"\\extensions";
  $("ruleDir").textContent=s.dir+"\\rules.txt";
  $("ruleCount").textContent=s.ruleCount.toLocaleString()+" filter entries · "+s.blocked.toLocaleString()+" requests blocked this session";
}

// Native Ctrl+L transfers focus back from the active page.
function focusAddress(){ $("address").focus();$("address").select() }
$("address").onfocus=()=> $("address").select();
$("address").onblur=()=>{
  const tab=state?.tabs.find(t=>t.id===state.active);
  if(tab) $("address").value=tab.url==="spider:start"?"":tab.url;
};
$("address").onkeydown=e=>{if(e.key==="Escape"){$("address").blur();render({...state,notice:""})}};
for(const [form,input] of [["addressForm","address"],["searchForm","query"]]){
  $(form).onsubmit=e=>{
    e.preventDefault();
    const value=$(input).value.trim();
    if(value){dismiss();$(input).blur();$("query").value="";send("navigate",value)}
  };
}
let visibleCount=100;
$("filter").oninput=()=>{visibleCount=100;library()};
$("settingsForm").onsubmit=e=>{
  e.preventDefault();
  const config=Object.fromEntries(new FormData(e.target));
  for(const key of ["block","sidebar","bookmarksBar","youtubeCompat","httpsOnly","lite","passwords","autofill"])config[key]=e.target.elements[key]?.checked??state.config[key];
  send("save","",0,config);
};
document.addEventListener("click",e=>{
  const btn=e.target.closest("[data-do]");
  if(!btn)return;
  const action=btn.dataset.do;
  if(!action.startsWith("zoom"))dismiss();
  if(action.startsWith("clear")){
    if(!btn.dataset.confirm){
      const reset=()=>{btn.textContent=btn.dataset.original;delete btn.dataset.confirm};
      btn.dataset.original=btn.textContent;
      btn.dataset.confirm="yes";
      btn.textContent="Click again to confirm";
      setTimeout(reset,3000);
      return;
    }
    btn.textContent=btn.dataset.original;
    delete btn.dataset.confirm;
  }
  if(action==="new") $("query").value="";
  send(action);
});




// Only send a clipping update when the size of a visible popup changes.
// Both menus and history suggestions stay in the isolated browser UI.
let popup=null,selected=-1;
function positionPopup(){
  if(!popup)return;
  // Ask for the full viewport before measuring the dropdown. The resize
  // event runs this function again with its final, unclipped bounds.
  if(innerHeight<=120){
    bridge.postMessage({action:"popup",rect:{Right:1,Bottom:1}});
    return;
  }
  if(popup===$("suggestions")){
    const box=$("addressForm").getBoundingClientRect();
    popup.style.left=box.left+"px";
    popup.style.width=box.width+"px";
  }
  const b=popup.getBoundingClientRect(),d=devicePixelRatio;
  bridge.postMessage({action:"popup",rect:{Left:Math.floor(b.left*d),Top:Math.floor(b.top*d),Right:Math.ceil(b.right*d),Bottom:Math.ceil(b.bottom*d)}});
}
function dismiss(){
  if(!popup)return;
  popup.hidden=true;popup=null;selected=-1;
  $("address").setAttribute("aria-expanded","false");
  $("menuToggle").setAttribute("aria-expanded","false");
  bridge.postMessage({action:"popup",rect:{}});
}
function showPopup(box){
  if(popup!==box)dismiss();
  popup=box;popup.hidden=false;
  $(box===$("menu")?"menuToggle":"address").setAttribute("aria-expanded","true");
  positionPopup();
}
// The WebView can inherit a Windows text scale in addition to monitor DPI.
function syncScale(){
  bridge.postMessage({action:"scale",id:Math.round(devicePixelRatio*960)});
  positionPopup();
}
window.addEventListener("resize",syncScale);
$("menuToggle").onclick=()=>{
  if(popup===$("menu")){dismiss();return}
  showPopup($("menu"));popup.querySelector("button").focus();
};
document.addEventListener("pointerdown",e=>{
  if(popup&&!popup.contains(e.target)&&!$("menuToggle").contains(e.target)&&!(e.target===$("address")&&popup===$("suggestions")))dismiss();
});
document.addEventListener("keydown",e=>{
  if(e.key==="Escape"){
    if(popup){e.preventDefault();e.stopPropagation();const menu=popup===$("menu");dismiss();if(menu)$("menuToggle").focus()}
    else if(state?.panel)send("panel");
    return;
  }
  if(!popup)return;
  if(e.key==="Tab"){dismiss();return}
  const items=[...popup.querySelectorAll("button:not(:disabled)")];
  if(!items.length)return;
  if(e.key==="ArrowDown"||e.key==="ArrowUp"){
    e.preventDefault();
    const menu=popup===$("menu");
    if(menu)selected=items.indexOf(document.activeElement);
    selected=selected<0?(e.key==="ArrowDown"?0:items.length-1):(selected+(e.key==="ArrowDown"?1:-1)+items.length)%items.length;
    items.forEach((b,i)=>b.classList.toggle("highlight",!menu&&i===selected));
    if(menu)items[selected].focus();
    items[selected].scrollIntoView({block:"nearest"});
  }else if(e.key==="Enter"&&popup===$("suggestions")&&selected>=0){
    e.preventDefault();items[selected].click();
  }
},true);
function suggestions(){
  const term=$("address").value.trim().toLowerCase();
  if(!term||!state){dismiss();return}
  const seen=new Set(),rows=[];
  for(const item of [...(state.bookmarks||[]),...(state.recent||[])]){
    if(seen.has(item.url)||!(item.title+" "+item.url).toLowerCase().includes(term))continue;
    seen.add(item.url);
    const row=button(item.url,()=>{dismiss();$("address").blur();send("navigate",item.url)},"history");
    row.append(el("strong",item.title,"clip"),el("span",item.url,"clip"));rows.push(row);
    if(rows.length===7)break;
  }
  if(!rows.length){dismiss();return}
  selected=-1;$("suggestions").replaceChildren(...rows);showPopup($("suggestions"));
}
$("address").oninput=suggestions;
$("suggestions").onmousedown=e=>e.preventDefault();

function linkButton(b,symbol){
  const item=button(b.url,()=>send("navigate",b.url),symbol);
  item.append(el("span",b.title,"clip"));return item;
}
function renderNavigation(s,previous){
  const c=s.config;
  document.body.classList.toggle("showBar",c.bookmarksBar);
  document.body.classList.toggle("showRail",c.sidebar&&!s.panel&&!s.aiOpen);
  $("bar").hidden=!c.bookmarksBar;
  $("rail").hidden=!c.sidebar||!!s.panel||s.aiOpen;
  $("sideToggle").classList.toggle("active",c.sidebar);
  $("sidebarStatus").textContent=c.sidebar?"On":"Off";
  $("barStatus").textContent=c.bookmarksBar?"On":"Off";
  $("ytStatus").textContent=c.youtubeCompat?"On":"Off";
  const t=s.tabs.find(t=>t.id===s.active);
  $("menu").querySelectorAll("[data-do^=zoom],[data-do=fullscreen]").forEach(btn=>btn.disabled=t.url==="spider:start");
  if(c.sidebar){
    $("vertical").replaceChildren(...s.tabs.map(tab=>{
      const item=button(tab.title,()=>send("switch","",tab.id),"globe");
      item.append(el("span",tab.title,"clip"));
      item.classList.toggle("active",tab.id===s.active);return item;
    }));
  }
  if(previous&&previous.config.bookmarksBar===c.bookmarksBar&&previous.config.sidebar===c.sidebar&&JSON.stringify(previous.bookmarks)===JSON.stringify(s.bookmarks))return;
  const list=s.bookmarks||[];
  for(const id of ["bar","pinned"]){
    const buttons=list.slice(0,id==="bar"?30:12).map(b=>linkButton(b,"star"));
    if(!buttons.length){
      const empty=button("Open bookmarks",()=>send("bookmarks"),"library");
      empty.append(el("span","All bookmarks"));buttons.push(empty);
    }
    $(id).replaceChildren(...buttons);
  }
}

// Installation is always reviewed after the package has been parsed by Go.
$("packageForm").onsubmit=e=>{e.preventDefault();send("fetch",$("packageURL").value)};
$("browseFile").onclick=()=>$("packageFile").click();
$("packageFile").onchange=()=>{
  const file=$("packageFile").files[0];if(!file)return;
  $("packageFile").value="";
  if(file.size>4194304){$("packageStatus").textContent="Choose a file smaller than 4 MB.";return}
  const reader=new FileReader();
  reader.onerror=()=>{$("packageStatus").textContent="Could not read file."};
  reader.onload=()=>send("upload",reader.result.split(",")[1]);
  reader.readAsDataURL(file);
};
let installedSnapshot="";
function renderPackages(s){
  $("extensionDir").textContent=s.dir+"\\extensions";
  $("packageStatus").textContent=s.installing?"Checking package…":"";
  $("packageForm").querySelector("button").disabled=$("browseFile").disabled=s.installing;
  $("review").hidden=!s.pending;
  if(s.pending){
    $("packageName").textContent=s.pending.name;
    $("packageSource").textContent=s.pending.source;
    $("scope").textContent=s.pending.scope.join("\n");
  }
  const snapshot=JSON.stringify(s.extensions);
  if(snapshot===installedSnapshot)return;
  installedSnapshot=snapshot;
  const rows=(s.extensions||[]).map(ext=>{
    const row=el("div",undefined,"entry"),info=el("div",undefined,"item");
    info.append(el("strong",ext.name,"clip"),el("span",ext.scope.join(", "),"clip"));
    info.title=ext.scope.join("\n");
    const toggle=button("Toggle extension",()=>send("toggleExtension",ext.id));
    toggle.textContent=ext.disabled?"Enable":"Disable";
    const remove=button("Remove extension",()=>{
      if(remove.dataset.confirm){send("removeExtension",ext.id);return}
      remove.dataset.confirm="true";remove.textContent="Confirm removal";
      setTimeout(()=>{remove.textContent="Remove";delete remove.dataset.confirm},3500);
    });
    remove.textContent="Remove";row.append(info,toggle,remove);return row;
  });
  $("installed").replaceChildren(...(rows.length?rows:[el("p","No extensions installed.")]));
}
bridge.addEventListener("message",e=>{
  if(e.data.asset){deliverAsset(e.data);return}
  if(e.data.pairing){pendingPair=e.data;return}
  render(e.data);
});


function renderFeatures(s,t,changed){
  const c=s.config;
  $("enginePick").value=c.engine;
  $("address").placeholder="Search "+c.engine+" or enter address";
  $("pinLabel").textContent=t.pinned?"Unpin tab":"Pin tab";
  $("splitLabel").textContent=s.split[0]?"Exit split view":"Split view";
  $("liteStatus").textContent=c.lite?"On":"Off";
  $("aiPanel").hidden=!s.aiOpen||!!s.panel;
  $("aiToggle").classList.toggle("active",s.aiOpen);
  $("aiIntro").hidden=s.aiLoaded;
  document.body.classList.toggle("withAI",s.aiOpen&&!s.panel);
  document.body.classList.toggle("editing",s.panel==="studio");
  for(const node of document.querySelectorAll(".extra"))node.hidden=node.id!==s.panel;
  if(s.panel!=="studio")$("media").pause();
  if(s.panel==="privacy"){
    $("memoryValue").textContent=s.ram?s.ram+" MiB private RAM":"Memory reading unavailable on this system";
    $("loadValue").textContent=t.loadMS&&t.url!=="spider:start"?"Active page navigation took "+t.loadMS.toLocaleString()+" ms.":"Open a webpage to measure its load time.";
    for(const [id,v] of Object.entries({adsStat:s.blocked,tlsStat:s.privacy.upgrades,unsafeStat:s.privacy.insecure,liteStat:s.privacy.skipped}))$(id).textContent=v.toLocaleString();
    $("blockToggle").textContent="Ad blocker · "+(c.block?"On":"Off");
    $("httpsToggle").textContent="HTTPS only · "+(c.httpsOnly?"On":"Off");
    $("liteToggle").textContent="Lite mode · "+(c.lite?"On":"Off");
  }
  if(s.panel==="passwords"){
    $("passToggle").disabled=$("fillToggle").disabled=!s.profileReady;
    $("passStatus").textContent=s.profileReady?"Your SpiderBrowser profile handles login and form suggestions.":"Update WebView2 for native password saving.";
    $("passToggle").textContent="Offer to save logins · "+(c.passwords?"On":"Off");
    $("fillToggle").textContent="Form autofill · "+(c.autofill?"On":"Off");
  }
  if(changed)clearWallet();
  if(s.panel==="wallet"){
    if(pendingPair){
      const {origin,pairing}=pendingPair;pendingPair=null;
      showQR(pairing,"WalletConnect request from "+origin+" · Verify this site on your phone.");
    }
    let origin="";
    try{const u=new URL(t.url);if(u.protocol==="https:"&&!u.username&&!u.password)origin=u.origin}catch{}
    $("walletSite").textContent=origin||"Open an HTTPS website first.";
    $("metamask").disabled=$("trust").disabled=!origin;
    $("metamask").onclick=()=>showQR("https://link.metamask.io/dapp/"+origin.slice(8));
    $("trust").onclick=()=>showQR("https://link.trustwallet.com/open_url?coin_id=60&url="+encodeURIComponent(origin));
  }
}
$("enginePick").onchange=e=>send("engine",e.target.value);
$("aiForm").onsubmit=e=>{e.preventDefault();send("aiSearch",$("aiQuery").value)};

// Vendor modules arrive from the executable only when requested, compressed.
// No untrusted source or document content is evaluated as JavaScript.
const modules=new Map(),waiters=new Map();
function asset(name){
  if(!modules.has(name))modules.set(name,new Promise((resolve,reject)=>{
    waiters.set(name,{resolve,reject});send("toolAsset",name);
  }));
  return modules.get(name);
}
async function deliverAsset({asset:name,data}){
  const waiting=waiters.get(name);if(!waiting)return;
  waiters.delete(name);
  try{
    const compressed=Uint8Array.from(atob(data),c=>c.charCodeAt(0));
    const stream=new Blob([compressed]).stream().pipeThrough(new DecompressionStream("gzip"));
    const body=await new Response(stream).arrayBuffer();
    const url=URL.createObjectURL(new Blob([body],{type:"text/javascript"}));
    if(name==="worker"){waiting.resolve(url);return}
    try{waiting.resolve(await import(url))}finally{URL.revokeObjectURL(url)}
  }catch(error){modules.delete(name);waiting.reject(error)}
}
let pendingPair=null,qrTimer,qrRevision=0;
function clearWallet(){
  qrRevision++;clearTimeout(qrTimer);
  $("pairLink").value="";$("pairStatus").textContent="";
  $("walletResult").hidden=true;$("walletQR").removeAttribute("src");
  $("walletLink").textContent="";$("receiveAddress").value="";
}
async function showQR(value,description=""){
  const revision=++qrRevision;
  clearTimeout(qrTimer);
  try{
    const qr=(await asset("qr")).default(0,"M");
    if(qrRevision!==revision)return;
    qr.addData(value);qr.make();
    $("walletQR").src=qr.createDataURL(5,20);
    $("walletLink").textContent=description||value;$("walletResult").hidden=false;
    if(description)qrTimer=setTimeout(clearWallet,120000);
    $("walletResult").scrollIntoView({block:"nearest"});
  }catch(error){$("walletSite").textContent=error.message||"Could not create QR code"}
}
$("clearWallet").onclick=clearWallet;
$("pairForm").onsubmit=e=>{
  e.preventDefault();
  const raw=$("pairLink").value.trim();clearWallet();
  const query=new URLSearchParams(raw.split("?")[1]||"");
  if(raw.length>1800||!/^wc:[a-f0-9]{64}@2\?/i.test(raw)||query.get("relay-protocol")!=="irn"||!/^[a-f0-9]{64}$/i.test(query.get("symKey")||"")){
    $("pairStatus").textContent="Use a fresh WalletConnect v2 pairing link from your site.";return;
  }
  showQR(raw,"WalletConnect · Check the requesting domain and approve on your phone only if it matches.");
};
$("receiveForm").onsubmit=e=>{
  e.preventDefault();const address=$("receiveAddress").value.trim();
  if(/^0x[0-9a-fA-F]{40}$/.test(address))showQR(address)
};

// The studio retains one rendered page and a compact list of edits per page.
// Export preserves PDF pages and form fields, adding transparent ink layers.
const studio={page:1,count:0,edits:new Map(),values:new Map(),generation:0};
function docStatus(text){$("docStatus").textContent=text}
function reportDoc(error){docStatus("Could not process this file. "+(error.message||error))}
function closeDoc(){
  studio.generation++;
  studio.renderTask?.cancel();
  studio.pdf?.destroy().catch(()=>{});
  const media=$("media");media.pause();media.removeAttribute("src");media.load();
  if(studio.url)URL.revokeObjectURL(studio.url);
  studio.image?.close?.();
  Object.assign(studio,{page:1,count:0,pdf:null,bytes:null,image:null,url:"",renderTask:null,current:null});
  studio.edits.clear();studio.values.clear();
  $("fields").replaceChildren();
  for(const id of ["sheet","marks"])$(id).width=$(id).height=1;
  $("paperBox").hidden=$("mediaBox").hidden=true;
  $("saveDoc").disabled=$("closeDoc").disabled=true;
  $("docText").value="";$("pen").value="form";syncTool();
  docStatus("Choose a local PDF, image, video or audio file.");
}
function exportBlob(bytes,type,name){
  const link=el("a");const url=URL.createObjectURL(new Blob([bytes],{type}));
  link.download=name;link.href=url;document.body.append(link);link.click();link.remove();
  setTimeout(()=>URL.revokeObjectURL(url),30000);
  docStatus("Export requested. Check Downloads for the saved copy.");
}
async function openDocument(file){
  if(!file)return;
  closeDoc();
  const gen=studio.generation;
  studio.name=file.name.replace(/\.[^.]+$/,"").replace(/[^\w .-]/g,"_").slice(0,70)||"Document";
  $("closeDoc").disabled=false;docStatus("Opening "+file.name+"…");
  if(file.type.startsWith("video/")||file.type.startsWith("audio/")){
    studio.url=URL.createObjectURL(file);$("media").src=studio.url;
    $("mediaBox").hidden=false;$("capture").hidden=!file.type.startsWith("video/");
    $("speed").value="1";docStatus(file.name);return;
  }
  if(file.type.startsWith("image/")){
    const image=await createImageBitmap(file);
    if(gen!==studio.generation){image.close();return}
    if(image.width*image.height>32000000){image.close();throw Error("Choose an image below 32 megapixels.")}
    studio.image=image;studio.count=1;
  }else{
    if(file.size>67108864)throw Error("Choose a PDF smaller than 64 MiB.");
    const [renderer,worker]=await Promise.all([asset("render"),asset("worker")]);
    if(gen!==studio.generation)return;
    renderer.GlobalWorkerOptions.workerSrc=worker;
    studio.renderer=renderer;
    const bytes=new Uint8Array(await file.arrayBuffer());
    const pdf=await renderer.getDocument({data:bytes.slice(),isEvalSupported:false,useWorkerFetch:false,useSystemFonts:true,enableXfa:false}).promise;
    if(gen!==studio.generation){pdf.destroy();return}
    studio.pdf=pdf;studio.bytes=bytes;studio.count=pdf.numPages;
  }
  await showPage(1);
}

function syncTool(){
  const mode=$("pen").value;
  $("docText").hidden=!["note","text"].includes(mode);
  $("fields").classList.toggle("inactive",mode!=="form");
  $("marks").style.pointerEvents=mode==="form"?"none":"auto";
  $("ink").disabled=["sign","highlight","form","note"].includes(mode);
  $("undoDoc").disabled=!studio.edits.get(studio.page)?.ops.length;
}
function widget(field,viewport){
  if(!field.fieldName||field.readOnly||field.subtype!=="Widget")return;
  const key=field.fieldName;
  let input,kind;
  if(field.fieldType==="Tx"&&!field.password){
    input=el(field.multiLine?"textarea":"input");kind="text";
    if(field.maxLen>0)input.maxLength=field.maxLen;
  }else if(field.checkBox||field.radioButton){
    kind=field.checkBox?"checkbox":"radio";input=el("input");input.type=kind;input.name=key;
  }else if(field.fieldType==="Ch"&&field.options&&!field.multiSelect){
    input=el("select");kind="choice";
    for(const item of field.options)input.add(new Option(item.displayValue,item.displayValue));
  }else return;
  input.title=field.alternativeText||key;input.autocomplete="off";
  const value=studio.values.get(key)?.value??field.fieldValue;
  if(kind==="checkbox")input.checked=!!value&&value!=="Off";
  else if(kind==="radio")input.checked=value===field.buttonValue;
  else input.value=Array.isArray(value)?value[0]||"":value??"";
  input.oninput=()=>studio.values.set(key,{kind,value:kind==="checkbox"?input.checked:kind==="radio"?field.buttonValue:input.value});
  const [x,y,r,b]=viewport.convertToViewportRectangle(field.rect);
  Object.assign(input.style,{left:100*Math.min(x,r)/viewport.width+"%",top:100*Math.min(y,b)/viewport.height+"%",width:100*Math.abs(r-x)/viewport.width+"%",height:100*Math.abs(b-y)/viewport.height+"%",fontSize:Math.max(10,Math.min(16,Math.abs(b-y)*.48))+"px"});
  $("fields").append(input);
}

async function showPage(n){
  if(n<1||n>studio.count)return;
  const gen=studio.generation;
  $("saveDoc").disabled=$("nextDoc").disabled=$("prevDoc").disabled=true;
  $("fields").replaceChildren();$("paperBox").hidden=true;
  studio.current=null;
  const sheet=$("sheet"),marks=$("marks");
  let page,viewport,fields=[];
  if(studio.pdf){
    page=await studio.pdf.getPage(n);
    if(gen!==studio.generation)return;
    const raw=page.getViewport({scale:1});
    viewport=page.getViewport({scale:Math.min(2,1900/Math.max(raw.width,raw.height))});
    fields=await page.getAnnotations({intent:"display"});
  }
  if(gen!==studio.generation)return;
  const w=sheet.width=marks.width=Math.ceil(viewport?.width||studio.image.width);
  const h=sheet.height=marks.height=Math.ceil(viewport?.height||studio.image.height);
  if(page){
    studio.renderTask=page.render({canvasContext:sheet.getContext("2d"),viewport,annotationMode:studio.renderer.AnnotationMode.ENABLE_FORMS});
    await studio.renderTask.promise;
    if(gen!==studio.generation)return;
    fields.forEach(f=>widget(f,viewport));page.cleanup();
  }else sheet.getContext("2d").drawImage(studio.image,0,0);
  studio.page=n;
  if(!studio.edits.has(n))studio.edits.set(n,{w,h,ops:[]});
  $("paper").style.maxWidth=w+"px";
  $("paperBox").hidden=false;
  $("pageNo").textContent=n+" / "+studio.count;
  $("prevDoc").disabled=n===1;$("nextDoc").disabled=n===studio.count;$("saveDoc").disabled=false;
  if(!page&&$("pen").value==="form")$("pen").value="draw";
  docStatus(page?"Fill supported fields or place text, notes and ink. Sign draws a visible signature.":"Draw or annotate, then save a PNG copy.");
  redraw();
}
function paint(ctx,data){
  const unit=Math.max(1,data.w/860);
  ctx.save();ctx.lineJoin=ctx.lineCap="round";
  for(const op of data.ops){
    const [x,y]=op.points[0], [r,b]=op.points.at(-1);
    ctx.strokeStyle=ctx.fillStyle=op.color;
    if(op.mode==="highlight"){
      ctx.fillStyle="rgba(255,207,0,.4)";ctx.fillRect(x,y,r-x,b-y);
    }else if(op.mode==="note"||op.mode==="text"){
      ctx.font=(15*unit)+"px sans-serif";ctx.textBaseline="top";
      const maxWidth=Math.min(data.w-x,op.mode==="note"?260*unit:data.w-x);
      const lines=[];let buffer="";
      for(const char of op.text){
        if(buffer&&ctx.measureText(buffer+char).width>maxWidth){lines.push(buffer);buffer=""}
        buffer+=char;
      }
      lines.push(buffer);
      if(op.mode==="note"){
        ctx.fillStyle="#fff1a5";ctx.fillRect(x-4*unit,y-4*unit,maxWidth+6*unit,unit*(lines.length*19+6));
        ctx.fillStyle="#282119";
      }
      lines.forEach((line,i)=>ctx.fillText(line,x,y+19*unit*i));
    }else{
      if(op.mode==="sign")ctx.strokeStyle="#17191c";
      ctx.lineWidth=unit*(op.mode==="sign"?2:3);
      ctx.beginPath();ctx.moveTo(x,y);
      for(const point of op.points)ctx.lineTo(...point);
      ctx.stroke();
    }
  }
  ctx.restore();
}
function redraw(){
  const canvas=$("marks"),ctx=canvas.getContext("2d");
  ctx.clearRect(0,0,canvas.width,canvas.height);
  paint(ctx,studio.edits.get(studio.page));syncTool();
}
function locationOnPaper(e){
  const box=$("marks").getBoundingClientRect();
  return [(e.clientX-box.x)*$("marks").width/box.width,(e.clientY-box.y)*$("marks").height/box.height];
}
$("marks").onpointerdown=e=>{
  if(e.button!==0||!e.isPrimary)return;
  const mode=$("pen").value,text=$("docText").value.trim();
  if(["text","note"].includes(mode)&&!text){$("docText").focus();docStatus("Type the text above the page first.");return}
  const op={mode,text,color:$("ink").value,points:[locationOnPaper(e)]};
  studio.edits.get(studio.page).ops.push(op);
  if(mode==="text"||mode==="note")$("docText").value="";
  else{studio.current=op;$("marks").setPointerCapture(e.pointerId)}
  redraw();
};
$("marks").onpointermove=e=>{
  const op=studio.current;if(!op||!e.isPrimary)return;
  if(op.mode==="highlight")op.points[1]=locationOnPaper(e);else op.points.push(locationOnPaper(e));
  redraw();
};
$("marks").onpointerup=$("marks").onpointercancel=()=>{studio.current=null};
$("undoDoc").onclick=()=>{studio.edits.get(studio.page)?.ops.pop();redraw()};
$("pen").onchange=syncTool;
$("chooseDoc").onclick=()=>$("docFile").click();
$("docFile").onchange=e=>{const f=e.target.files[0];e.target.value="";openDocument(f).catch(reportDoc)};
$("prevDoc").onclick=()=>showPage(studio.page-1).catch(reportDoc);
$("nextDoc").onclick=()=>showPage(studio.page+1).catch(reportDoc);
$("closeDoc").onclick=closeDoc;
$("speed").onchange=e=>{$("media").playbackRate=Number(e.target.value)};
$("media").onerror=()=>docStatus("This media file or codec could not be opened.");
$("capture").onclick=async()=>{
  const v=$("media");if(!v.videoWidth)return;
  v.pause();studio.image?.close();studio.image=await createImageBitmap(v);
  studio.edits.clear();studio.count=1;await showPage(1);
};
function asPNG(c){return new Promise((resolve,reject)=>c.toBlob(b=>b?resolve(b):reject(Error("PNG encoding failed")),"image/png"))}
async function saveDocument(){
  const canvas=el("canvas");
  if(!studio.pdf){
    canvas.width=$("sheet").width;canvas.height=$("sheet").height;
    const ctx=canvas.getContext("2d");ctx.drawImage($("sheet"),0,0);ctx.drawImage($("marks"),0,0);
    return exportBlob(await asPNG(canvas),"image/png",studio.name+"-marked.png");
  }
  const lib=await asset("edit"),doc=await lib.PDFDocument.load(studio.bytes);
  if(studio.values.size){
    const form=doc.getForm();
    for(const [key,{kind,value}] of studio.values){
      const field=form.getField(key);
      if(kind==="text")field.setText(value);
      else if(kind==="checkbox")value?field.check():field.uncheck();
      else field.select(value);
    }
    form.updateFieldAppearances();
  }
  for(const [n,data] of studio.edits){
    if(!data.ops.length)continue;
    const page=doc.getPage(n-1),source=await studio.pdf.getPage(n);
    const viewport=source.getViewport({scale:1});
    canvas.width=data.w;canvas.height=data.h;paint(canvas.getContext("2d"),data);
    const png=await doc.embedPng(await (await asPNG(canvas)).arrayBuffer());
    const [x,y]=viewport.convertToPdfPoint(0,viewport.height);
    page.drawImage(png,{x,y,width:viewport.width/viewport.scale,height:viewport.height/viewport.scale,rotate:lib.degrees(viewport.rotation)});
    for(const op of data.ops.filter(o=>o.mode==="note")){
      const [u,v]=op.points[0];
      const [px,py]=viewport.convertToPdfPoint(u*viewport.width/data.w,v*viewport.height/data.h);
      const comment=doc.context.obj({Type:"Annot",Subtype:"Text",Name:"Comment",Rect:[px-14,py-14,px,py],Contents:lib.PDFHexString.fromText(op.text),Open:false});
      page.node.addAnnot(doc.context.register(comment));
    }
  }
  exportBlob(await doc.save(),"application/pdf",studio.name+"-marked.pdf");
}
$("saveDoc").onclick=async()=>{
  $("saveDoc").disabled=true;
  try{await saveDocument()}catch(e){reportDoc(e)}finally{$("saveDoc").disabled=!studio.count}
};
syncScale();
send("ready");
