package web

// flclashHTML is the new FlClash-style desktop theme served at /.
// It reproduces the FlClash desktop layout: left navigation with brand name,
// dashboard, shop, user, support; developer mode unlocks connections,
// requests, tools, logs, and resources.
const flclashHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="icon" type="image/png" href="/api/brand-logo">
<link rel="shortcut icon" href="/api/brand-logo">
<title>Router</title>
<style>
:root{
  --bg:#0e1311; --surface:#141b18; --surface2:#1a2420; --border:#24322c;
  --text:#e6efe8; --muted:#8ba398; --accent:#4fd1a5; --accent-dim:#2f7f63;
  --danger:#e2696e; --warn:#e0b34c; --radius:12px; --input-bg:#0f1613;
}
html[data-theme="light"]{
  --bg:#f2f5f3; --surface:#ffffff; --surface2:#eef2ef; --border:#d6ded9;
  --text:#172420; --muted:#5d7268; --accent:#0f9d74; --accent-dim:#2f9d7c;
  --danger:#cf4c52; --warn:#b3871f; --input-bg:#ffffff;
}
*{box-sizing:border-box;margin:0;padding:0}
html,body{height:100%}
body{background:var(--bg);color:var(--text);font-family:system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;font-size:14px;overflow:hidden}
button{font-family:inherit;cursor:pointer;color:inherit}
input,select,textarea{font-family:inherit;font-size:13px;background:var(--input-bg);color:var(--text);border:1px solid var(--border);border-radius:8px;padding:8px 10px;width:100%}
input:focus,select:focus,textarea:focus{outline:none;border-color:var(--accent-dim)}
/* 还原 radio/checkbox 原生外观：全局 input 通配样式会把它们拉宽成大色块 */
input[type="radio"],input[type="checkbox"]{width:auto;padding:0;border:none;background:none;appearance:auto;accent-color:var(--accent)}
a{color:var(--accent);text-decoration:none}
.hidden{display:none!important}
#app{display:flex;height:100vh}

/* Sidebar */
#sidebar{width:220px;min-width:220px;background:var(--surface);border-right:1px solid var(--border);display:flex;flex-direction:column;padding:14px 10px}
#brand{display:flex;align-items:center;gap:10px;padding:8px 10px 16px;border-bottom:1px solid var(--border);margin-bottom:10px;user-select:none}
#brand-logo{width:34px;height:34px;min-width:34px;border-radius:9px;background:linear-gradient(135deg,#4fd1a5,#2f7f63);display:flex;align-items:center;justify-content:center;font-weight:800;font-size:17px;color:#0e1311;overflow:hidden}
#brand-logo img{width:100%;height:100%;object-fit:contain;background:#fff;border-radius:9px}
#brand-logo .fallback{display:flex;align-items:center;justify-content:center;width:100%;height:100%}
#brand-name{font-weight:700;font-size:15px;letter-spacing:.3px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:150px}
#brand-sub{font-size:10px;color:var(--muted);margin-top:2px}
#nav{flex:1;display:flex;flex-direction:column;gap:4px;overflow-y:auto}
.nav-item{display:flex;align-items:center;gap:11px;padding:10px 12px;border-radius:9px;color:var(--muted);border:none;background:none;text-align:left;font-size:13.5px;transition:background .15s,color .15s}
.nav-item:hover{background:var(--surface2);color:var(--text)}
.nav-item.active{background:var(--accent-dim);color:#fff;font-weight:600}
.nav-item svg{width:18px;height:18px;flex-shrink:0}
.nav-section{margin:14px 12px 4px;font-size:10.5px;text-transform:uppercase;letter-spacing:1px;color:var(--muted)}
#sidebar-foot{padding:10px 12px;border-top:1px solid var(--border);color:var(--muted);font-size:11px;line-height:1.7}
#sidebar-foot .version{color:var(--accent)}

/* Main */
#main{flex:1;display:flex;flex-direction:column;min-width:0}
#topbar{height:52px;border-bottom:1px solid var(--border);display:flex;align-items:center;justify-content:space-between;padding:0 18px;background:var(--surface)}
#page-title{font-size:16px;font-weight:700}
#top-actions{display:flex;gap:8px;align-items:center}
.icon-btn{background:var(--surface2);border:1px solid var(--border);border-radius:8px;width:34px;height:34px;display:flex;align-items:center;justify-content:center;color:var(--text)}
.icon-btn:hover{border-color:var(--accent-dim)}
.icon-btn svg{width:16px;height:16px}
#content{flex:1;overflow-y:auto;padding:18px}
.view{display:none}
.view.active{display:block}

/* Cards */
.card{background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);padding:16px;margin-bottom:14px}
.card h2{font-size:14px;margin-bottom:12px;display:flex;align-items:center;justify-content:space-between}
.card h2 .muted{font-weight:400;font-size:12px}
.grid2{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:12px}
.metric{background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);padding:14px;display:grid;grid-template-rows:auto 1fr}
.metric small{color:var(--muted);font-size:11px;display:block;margin-bottom:6px;text-align:left}
.metric .metric-body{align-self:center;min-width:0;width:100%}
.metric strong{font-size:20px;font-weight:700}
.metric .sub{color:var(--muted);font-size:12px;margin-top:4px}
.btn{background:var(--accent);color:#fff;border:none;border-radius:8px;padding:9px 16px;font-weight:600;font-size:13px}
.btn:hover{filter:brightness(1.08)}
.btn.secondary{background:var(--surface2);color:var(--text);border:1px solid var(--border)}
.btn.danger{background:var(--danger);color:#fff}
.btn.quiet{background:none;border:1px solid var(--border);color:var(--muted)}
.btn:disabled{opacity:.5;cursor:not-allowed}
.btn.sm{padding:6px 10px;font-size:12px;border-radius:7px}
.btn.slim{padding-left:2px;padding-right:2px}
/* 用户中心：所有按钮左右紧贴文字（仅按钮，不影响卡片） */
#view-user .btn{padding-left:2px;padding-right:2px}
dialog.user-dialog .btn{padding-left:2px;padding-right:2px}
.row{display:flex;gap:10px;align-items:end;margin-bottom:12px}
.row>*{flex:1}
label{display:block;font-size:12px;color:var(--muted);margin-bottom:5px}
.switch{position:relative;display:inline-block;width:40px;height:22px;flex:none}
.switch input{opacity:0;width:0;height:0}
.switch .track{position:absolute;inset:0;background:#2c3a33;border-radius:22px;transition:.2s}
.switch .track:before{content:"";position:absolute;width:16px;height:16px;left:3px;top:3px;background:#9db3a8;border-radius:50%;transition:.2s}
.switch input:checked+.track{background:var(--accent-dim)}
.switch input:checked+.track:before{transform:translateX(18px);background:#fff}
table{width:100%;border-collapse:collapse;font-size:13px}
th{color:var(--muted);text-align:left;font-weight:500;padding:8px 10px;border-bottom:1px solid var(--border);font-size:12px}
td{padding:9px 10px;border-bottom:1px solid #1c2722;vertical-align:middle}
tr:last-child td{border-bottom:none}
.empty{color:var(--muted);text-align:center;padding:28px 0;font-size:13px}
.badge{display:inline-block;padding:2px 9px;border-radius:20px;font-size:11px;font-weight:600}
.badge.ok{background:#173b2c;color:#6fe3b2}
.badge.bad{background:#43201f;color:#ef888c}
.badge.warn{background:#3d3218;color:#eccb79}
/* 安装进度日志：等宽、可滚动，用户可整段复制反馈 */
.upd-log{background:var(--surface2);border:1px solid var(--border);border-radius:8px;padding:10px;font-size:11.5px;line-height:1.55;max-height:44vh;overflow:auto;white-space:pre-wrap;word-break:break-all;margin:0}
.muted{color:var(--muted)}
.error-text{color:#ef888c;font-weight:600}
.money{font-weight:700;color:var(--accent)}
.mono{font-family:ui-monospace,Menlo,Consolas,monospace;font-size:12px}
.notice{position:fixed;right:18px;bottom:18px;max-width:min(440px,calc(100vw - 36px));background:#172721;color:#eafff3;border-left:3px solid var(--accent);padding:12px 16px;border-radius:8px;box-shadow:0 8px 30px rgba(0,0,0,.4);z-index:99;opacity:0;transform:translateY(6px);transition:.2s;font-size:13px}
.notice.show{opacity:1;transform:none}
dialog{border:none;border-radius:12px;background:var(--surface);color:var(--text);padding:0;max-width:min(520px,60vw);width:min(520px,60vw);box-shadow:0 20px 60px rgba(0,0,0,.5);margin:auto;inset:20%;max-height:60vh;overflow:auto}
dialog::backdrop{background:rgba(0,0,0,.55)}
/* 右侧滑入面板（FlClash 页面滑动体验） */
.slide-mask{position:fixed;inset:0;background:rgba(0,0,0,.45);opacity:0;transition:opacity .22s;z-index:60}
.slide-mask.show{opacity:1}
.slide-mask.hide{opacity:0}
.slide-panel{position:fixed;top:0;right:0;bottom:0;height:100vh;background:var(--surface);border-left:1px solid var(--border);box-shadow:-12px 0 40px rgba(0,0,0,.4);transform:translateX(100%);transition:transform .22s;z-index:61;display:flex;flex-direction:column}
.slide-panel.show{transform:none}
.slide-panel.hide{transform:translateX(100%)}
.slide-head{display:flex;align-items:center;gap:6px;padding:12px 12px;border-bottom:1px solid var(--border);flex:none}
.slide-back,.slide-close{background:none;border:none;color:var(--muted);font-size:20px;line-height:1;padding:4px 8px;border-radius:6px;cursor:pointer}
.slide-back:hover,.slide-close:hover{background:rgba(127,127,127,.15);color:var(--text)}
.slide-title{flex:1;font-size:15px;font-weight:600;text-align:center;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.slide-body{flex:1;overflow-y:auto;padding:16px 20px}
.slide-body .dialog-actions{position:static}
@media (max-width:760px){.slide-panel{width:100vw!important;max-width:100vw}}
.dialog-body{position:relative;padding:18px 20px}
.dialog-body h2{font-size:15px;margin-bottom:14px}
/* 须知正文遵循 EZ-THEME-R：正文用主题文字色，<strong> 强调用主题色 + 600 */
.dialog-body p{color:var(--text);line-height:1.6}
.dialog-body p strong{color:var(--accent);font-weight:600}
.dialog-body p strong[style*="danger"],.dialog-body p strong[style*="red"]{color:var(--danger)}
.dialog-actions{display:flex;justify-content:flex-end;gap:8px;margin-top:16px}
.dialog-x{position:absolute;top:10px;right:14px;width:28px;height:28px;line-height:1;border:none;background:transparent;color:var(--muted);font-size:20px;cursor:pointer;border-radius:6px;padding:0}
.dialog-x:hover{background:rgba(127,127,127,.15);color:var(--text)}
.auth-boot{display:none;align-items:center;justify-content:center;gap:8px;color:var(--muted);padding:48px 0;font-size:13px}
body.boot .auth-boot{display:flex}
body.boot #view-login>div{display:none}
.spinner{display:inline-block;width:14px;height:14px;border:2px solid rgba(127,127,127,.3);border-top-color:var(--accent,#4a9eff);border-radius:50%;animation:spin .8s linear infinite;vertical-align:middle;margin-right:6px}
@keyframes spin{to{transform:rotate(360deg)}}

/* Dashboard */
#dash-hero{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:12px;margin-bottom:16px}
.state-row{display:flex;align-items:center;justify-content:space-between;gap:10px}
.notice-banner{display:flex;align-items:center;gap:10px;background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);padding:11px 14px;margin-bottom:14px;cursor:pointer;overflow:hidden}
/* 订阅到期/流量用尽警示条（对齐 FlClash 到期提醒，文案不带「商店」字样） */
.quota-warning{display:flex;align-items:center;gap:8px;background:color-mix(in srgb,var(--danger) 12%,var(--surface));border:1px solid var(--danger);border-radius:var(--radius);padding:10px 14px;margin-bottom:14px;font-size:13px;color:var(--danger);font-weight:600}
.quota-warning.warn{border-color:color-mix(in srgb,var(--danger) 55%,var(--border));color:inherit}
.quota-warning .icon{flex:none}
.notice-banner .icon{color:var(--accent);flex:none}
.notice-banner .title{flex:1;font-size:13px;font-weight:500;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.notice-banner .chevron{color:var(--muted);flex:none}
/* 右上角账户信息卡片（主题按钮左侧） */
.top-account{display:flex;align-items:center;gap:8px;background:var(--surface2);border:1px solid var(--border);border-radius:999px;padding:4px 12px 4px 5px;font-size:12.5px;color:var(--text);max-width:220px;cursor:default}
.top-account .acc-avatar{width:24px;height:24px;border-radius:50%;background:var(--accent-dim);display:flex;align-items:center;justify-content:center;flex:none}
.top-account span:last-child{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 侧栏：版本分隔符上方 操作/内网IP/端口/负载 */
#side-actions{display:flex;flex-direction:column;gap:6px;padding:10px 12px;border-top:1px solid var(--border);margin-bottom:6px}
#side-actions .side-row{font-size:11.5px;line-height:1.5;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
#side-actions #side-lan,#side-actions #side-ports{white-space:normal;word-break:break-all}
#side-actions .side-tools{display:flex;gap:8px;flex-wrap:wrap}
#side-actions .btn{padding:5px 10px;font-size:12px}
.notice-body a{color:var(--accent);text-decoration:underline}
.group-box .node-scroll{max-height:148px;overflow:hidden}
.group-box.expanded .node-scroll{max-height:none}
.delay{font-size:10px;color:var(--accent);line-height:1}
.delay.bad{color:var(--danger)}
.power{width:74px;height:74px;border-radius:50%;border:3px solid var(--accent);background:var(--accent);color:#fff;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;margin:0 auto;font-weight:800;transition:.2s}
.power.off{border-color:#4a5a52;background:var(--surface2);color:var(--muted)}
.power svg{width:26px;height:26px}
.node-list{display:flex;flex-wrap:wrap;gap:8px;margin-top:8px;max-height:150px;overflow:hidden}
.node-list.expanded{max-height:none;overflow:visible}
.node-chip{background:var(--surface2);border:1px solid var(--border);border-radius:12px;padding:5px 13px;font-size:12.5px;color:var(--text);display:flex;flex-direction:column;align-items:center;gap:1px;text-align:center}
/* 节点卡片：单块内两行均可点击（第一行选择节点，第二行延迟=测速） */
.node-line{background:none;border:none;color:inherit;font:inherit;padding:0;width:100%;cursor:pointer;line-height:1.4}
.node-name{font-weight:600}
.node-delay{font-size:10px;color:var(--accent);line-height:1;min-height:14px}
.node-delay.bad{color:var(--danger)}
.unlock-filter{width:100%;margin-bottom:8px}
.unlock-head{display:flex;gap:10px;padding:8px;background:var(--surface2);border-radius:6px;margin-bottom:2px}
.unlock-head .unlock-node,.unlock-head .unlock-services{font-size:11px;font-weight:700;color:var(--muted)}
.unlock-row{display:flex;gap:10px;padding:10px 8px;border-bottom:0.5px solid var(--border);min-height:56px;align-items:flex-start}
.unlock-row .unlock-node{flex:none;width:120px;font-size:13px;font-weight:600;padding-top:6px;line-height:1.4;word-break:break-all}
.unlock-row .unlock-services{flex:1;min-width:0}
.unlock-head .unlock-node{flex:none;width:120px}
.unlock-head .unlock-services{flex:1}
.node-chip.active{background:var(--accent-dim);color:#fff;border-color:var(--accent-dim)}
.mode-seg{display:flex;background:var(--surface2);border-radius:9px;padding:3px;gap:3px;width:max-content}
.mode-seg button{background:none;border:none;color:var(--muted);padding:7px 16px;border-radius:7px;font-size:12.5px}
.mode-seg button.active{background:var(--accent);color:#fff;font-weight:700}
/* 档位多（含"自定义"）时允许换行，否则最后一个按钮会被挤出面板看不见也无法点 */
.mode-seg.wrap{flex-wrap:wrap;width:100%}
.mode-seg.wrap button{flex:1 1 auto;padding:7px 10px}

/* Dashboard tools / node summary */
.dash-cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:12px;margin-bottom:14px}
.mem-grid{display:grid;grid-template-columns:minmax(110px,max-content) 1fr;gap:8px 10px;align-items:center;margin-top:6px}
.mem-grid label{font-size:12px;color:var(--muted)}
.mem-field{margin-top:12px}
.mem-field label{display:block;font-size:12px;color:var(--muted);margin-bottom:4px}
.mem-field input{width:100%;box-sizing:border-box}
.mem-help{font-size:11px;line-height:1.55;margin-top:5px}
.dcard .metric-value{font-size:17px;font-weight:700;color:var(--accent);word-break:break-all}
.dcard .metric-sub{font-size:12px;color:var(--muted);margin-top:4px}
#node-mode-title{font-weight:600}
#node-summary{display:flex;flex-direction:column;gap:8px}
#node-summary .ns-rows{display:flex;gap:24px;overflow-x:auto;padding-bottom:4px}
#node-summary .ns-col{min-width:170px}
#node-summary .ns-name{font-size:12px;color:var(--muted);margin-bottom:3px}
#node-summary .ns-node{font-size:13.5px;font-weight:600}
.node-picker-group{margin-bottom:14px}
.node-picker-group .pg-title{font-size:16px;font-weight:700;margin:14px 0 10px;display:flex;align-items:center;gap:10px;padding-bottom:8px;border-bottom:2px solid var(--accent)}
.node-picker-group .pg-title .muted{font-size:12px;font-weight:400}
/* 实时速度：下载/上传紧凑同行；第三行为本地连接累计用量 */
.speed-row{display:flex;justify-content:flex-start;align-items:baseline;gap:10px;font-size:20px;font-weight:700}
.speed-row .spd{white-space:nowrap}
.speed-only-toggle{display:flex;align-items:center;gap:4px}
.mem-lines{display:flex;flex-direction:column;gap:5px;font-size:13px;line-height:1.5}
.mem-lines span{color:var(--text)}
.mem-lines .muted{color:var(--muted)}
#mem-info{font-size:13.5px;font-weight:600;line-height:1.6;white-space:normal}
/* 网络检测：IP 居左，具体地区右对齐不撑宽 */
#net-detect .nd-main{white-space:nowrap}
#net-detect .nd-country{font-size:12px;color:var(--muted);max-width:45%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
/* 第三行：网络检测(IP) + 访问检查 两个卡片并排一行 */
.dash-detect-row{display:grid;grid-template-columns:1fr 1fr;gap:12px;grid-column:1/-1}
/* IP 地址 两行布局（OpenClash 风格，无内背景）：UpaiYun/IPIP.NET 上排，IP.SB/IPIFY 下排 */
.ip-grid{display:grid;grid-template-columns:1fr 1fr;gap:6px 12px}
.ip-cell{display:flex;flex-direction:column;gap:2px;text-align:center;min-width:0;padding:2px 0}
.ip-cell .ip-name{font-size:11px;color:var(--muted)}
.ip-cell .ip-addr{font-size:12.5px;font-weight:600;color:var(--text);word-break:break-all;font-family:ui-monospace,Menlo,Consolas,monospace}
.ip-cell .ip-region{font-size:10.5px;color:var(--muted);min-height:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:100%}
/* 访问检查 两行布局（OpenClash 风格，无内背景） */
.conn-grid{display:grid;grid-template-columns:1fr 1fr;gap:6px 12px}
.conn-item{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;font-size:11px;min-width:0;text-align:center;padding:2px 0}
.conn-item .conn-name{color:var(--text);font-weight:600}
.conn-item .conn-status{color:var(--green)}
.conn-item.fail .conn-status{color:var(--red)}
.conn-item .conn-lat{color:var(--muted);font-size:10.5px}
/* 重新检测时只把「值」置灰，行结构保持不变 —— 不再整块换成转圈/「检测中…」，
   否则卡片每次刷新都要先空一下再出结果（切换节点时尤其明显）。 */
.ip-cell.pending .ip-addr,.ip-cell.pending .ip-region,
.conn-item.pending .conn-status,.conn-item.pending .conn-lat{opacity:.35}
.conn-item.pending .conn-status{color:var(--muted)}
.accent-grid{display:flex;flex-wrap:wrap;gap:12px;padding:6px 0}
.accent-swatch{width:34px;height:34px;border-radius:50%;border:2px solid rgba(255,255,255,.25);cursor:pointer;padding:0}
.accent-swatch:hover{transform:scale(1.12)}
/* 账户安全：功能行 */
.sec-item{display:flex;align-items:center;gap:12px;background:var(--surface2);border:1px solid var(--border);border-radius:10px;padding:12px 14px;margin-bottom:8px;cursor:pointer;text-align:left;width:100%}
.sec-item:hover{border-color:var(--accent-dim)}
.sec-item .sec-icon{color:var(--accent);width:20px;text-align:center}
.sec-item .sec-chev{color:var(--muted);margin-left:auto}
/* 切换节点弹窗：四周各留 10%，手机端满屏 */
.np-dialog{max-width:80vw;width:80vw;max-height:80vh;height:80vh}

/* Shop */
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(260px,1fr));gap:12px}
.plan-card{background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);padding:16px;display:flex;flex-direction:column;gap:8px}
.plan-card h3{font-size:15px}
.plan-card .price{color:var(--accent);font-weight:800;font-size:18px}
.plan-card .per{color:var(--muted);font-size:11px}
.plan-card .desc{color:var(--muted);font-size:12px;line-height:1.7}
.plan-card .btn{margin-top:auto}

/* dialog-specific */
.warn-box{background:#3d3218;border:1px solid #6b5726;border-radius:8px;padding:10px 12px;font-size:12.5px;color:#ecd9a0;margin:10px 0}
.msg-list{max-height:300px;overflow-y:auto;margin-bottom:10px;display:flex;flex-direction:column;gap:8px}
.slide-body.fill{display:flex;flex-direction:column}
.slide-body.fill>.card{flex:1;min-height:0;display:flex;flex-direction:column;overflow:hidden}
.slide-body.fill .table-wrap{flex:1;min-height:0;overflow-y:auto}
.list-full{flex:1;min-height:0;overflow-y:auto}
.msg{max-width:82%;padding:9px 12px;border-radius:10px;font-size:13px;line-height:1.6;white-space:pre-wrap}
.msg.me{align-self:flex-end;background:var(--accent-dim);color:#fff}
.msg.them{align-self:flex-start;background:var(--surface2)}
.msg small{display:block;opacity:.65;font-size:10px;margin-top:4px}
.session-item,.device{display:flex;justify-content:space-between;gap:12px;padding:10px 0;border-top:1px solid #1c2722;font-size:13px}
.session-item:first-child,.device:first-child{border-top:none}
.fact{border-left:3px solid var(--accent-dim);padding:6px 10px;margin-bottom:8px;background:var(--surface2);border-radius:0 8px 8px 0}
.meter{background:var(--surface2);border-radius:8px;height:10px;overflow:hidden}
.meter>div{height:100%;background:var(--accent);border-radius:8px;width:0}
#view-user{max-width:1200px;margin:0 auto}
.menu-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:12px;margin:14px 0 20px}
.menu-tile{background:var(--surface2);border:none;border-radius:12px;padding:14px 12px;display:flex;flex-direction:column;align-items:center;gap:6px;color:var(--text);font-size:13px;font-weight:500}
.tool-group-title{font-size:12px;font-weight:600;color:var(--muted);text-transform:uppercase;letter-spacing:.4px;margin:2px 0 8px}
.tool-item{display:flex;align-items:center;gap:11px;width:100%;background:var(--surface2);border:none;border-radius:10px;padding:11px 12px;margin-bottom:8px;color:var(--text);font-size:13.5px;text-align:left;cursor:pointer;transition:background .15s}
.tool-item:hover{background:var(--surface1)}
.tool-ico{font-size:16px;width:20px;text-align:center;flex:none}
.tool-txt{flex:1;display:flex;flex-direction:column;gap:2px;min-width:0}
.tool-name{font-size:13.5px;font-weight:500}
.tool-sub{font-size:11.5px;color:var(--muted)}
.tool-arrow{color:var(--muted);flex:none;font-size:15px}
.menu-tile:hover{background:var(--border)}
.menu-tile svg{width:24px;height:24px;color:var(--accent)}
.menu-tile .tile-desc{color:var(--muted);font-size:11px;font-weight:400;max-width:100%;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.user-hero{background:var(--surface2);border:none;border-radius:14px;padding:16px}
.user-hero .hero-name{font-size:16px;font-weight:600}
.user-hero .hero-plan{font-size:12px;color:var(--accent)}
.btn.logout{background:none;border:1px solid rgba(226,105,110,.5);color:var(--danger);border-radius:16px}
.btn.logout:hover{background:rgba(226,105,110,.12)}
.plan-head{display:flex;align-items:center;justify-content:space-between;gap:10px}
.plan-head h3{margin:0}
.fact small{color:var(--muted);display:block;font-size:11px}
.facts{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:8px;margin-bottom:12px}
#logs-box{background:#0b100e;border:1px solid var(--border);border-radius:8px;padding:10px;font-family:ui-monospace,Menlo,Consolas,monospace;font-size:11.5px;height:300px;overflow-y:auto;line-height:1.7;color:#9fd6b9}
/* Dev 视图：连接/请求/日志直接占满右侧内容区（无全屏按钮） */
#content.dev-fill{display:flex;flex-direction:column;overflow:hidden}
#content.dev-fill>.view.active{flex:1;min-height:0;display:flex;flex-direction:column}
#content.dev-fill>.view.active>.card{flex:1;min-height:0;display:flex;flex-direction:column;margin-bottom:0}
#content.dev-fill>.view.active>.card .table-wrap{flex:1;min-height:0;overflow:auto}
#content.dev-fill>.view.active #logs-box{height:auto;flex:1;min-height:0;overflow-y:auto}
.dev-filter{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin:-2px 0 10px}
.dev-filter input{flex:1 1 240px;min-width:180px}
.dev-filter select{flex:0 1 150px;min-width:130px}
.dev-filter .filter-count{font-size:12px;color:var(--muted);margin-left:auto;white-space:nowrap}
.unlock-table td:first-child{font-weight:600}
.dot{width:8px;height:8px;border-radius:50%;display:inline-block;margin-right:6px}
.dot.on{background:var(--accent)}
.dot.off{background:#5a6a62}
@media (max-width:760px){
  #sidebar{width:64px;min-width:64px;padding:10px 6px}
  #brand-name,#brand-sub,#sidebar-foot,#nav .nav-item span{display:none}
  #side-actions{display:none}
  .nav-item{justify-content:center}
  #nav-section-label{display:none}
  dialog{width:100vw;max-width:100vw;height:100vh;max-height:100vh;margin:0;border-radius:0;inset:0}
  .np-dialog{width:100vw;max-width:100vw;height:100vh;max-height:100vh;margin:0;border-radius:0}
}
/* 自适应：窄屏检测两卡单列堆叠（内部保持两列“两个为一行”） */
@media (max-width:900px){
  .dash-detect-row{grid-template-columns:1fr}
}
/* 极窄屏（<430）：顶栏标题与左侧菜单只留图标，不显示文字 */
@media (max-width:430px){
  #page-title{display:none}
  #brand-name,#brand-sub,#sidebar-foot,#side-actions,#nav .nav-item span,#nav-section-label{display:none}
  .nav-item{justify-content:center}
}
/* 移动端：检测网格保持两列，缩小字号/允许地区换行；顶栏账户压缩 */
@media (max-width:520px){
  .ip-name{font-size:10px}
  .ip-addr{font-size:11px}
  .ip-region{white-space:normal;font-size:10px;min-height:0;line-height:1.3}
  .conn-item .conn-name{font-size:10.5px}
  .conn-item .conn-lat{font-size:9.5px}
  .top-account{max-width:150px;padding:3px 10px 3px 4px}
  #top-actions{gap:6px}
  #top-actions .icon-btn{padding:6px}
}
</style>
</head>
<body class="boot">
<div id="app">
  <aside id="sidebar">
    <div id="brand">
      <div id="brand-logo"><span class="fallback">…</span></div>
      <div>
        <div id="brand-name">…</div>
        <div id="brand-sub" class="muted">PRIVATE ROUTER CONTROL</div>
      </div>
    </div>
    <nav id="nav">
      <button class="nav-item hidden" data-view="dashboard" title="仪表盘"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 13h8V3H3zM13 21h8V11h-8zM3 21h8v-5H3zM13 3v6h8V3z"/></svg><span>仪表盘</span></button>
      <button class="nav-item hidden" data-view="shop" title="商店"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4zM3 6h18M16 10a4 4 0 0 1-8 0"/></svg><span>商店</span></button>
      <button class="nav-item hidden" data-view="user" title="用户"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg><span>用户中心</span></button>
      <button class="nav-item hidden" data-view="support" title="在线客服 / Live chat"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8z"/></svg><span>在线客服</span></button>
      <div class="nav-section hidden" id="nav-section-label">验证</div>
      <button class="nav-item dev-only hidden" data-view="connections" title="连接"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg><span>连接</span></button>
      <button class="nav-item dev-only hidden" data-view="requests" title="请求"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M16 13H8M16 17H8M10 9H8"/></svg><span>请求</span></button>
      <button class="nav-item dev-only hidden" data-view="tools" title="工具"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg><span>工具</span></button>
      <button class="nav-item dev-only hidden" data-view="logs" title="日志"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 17l6-6-6-6M12 19h8"/></svg><span>日志</span></button>
      <button class="nav-item dev-only hidden" data-view="resources" title="资源"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg><span>资源</span></button>
    </nav>
    <div id="side-actions">
      <div class="side-row side-tools hidden">
        <button class="btn sm secondary" id="q-restart-core">重启内核</button>
        <button class="btn sm secondary" id="q-check-update">更新订阅</button>
      </div>
      <div class="side-row muted" id="side-lan">内网 IP -</div>
      <div class="side-row muted" id="side-ports">端口 -</div>
      <div class="side-row muted" id="side-load">负载 -</div>
    </div>
    <div id="sidebar-foot">
      <div>Router <span id="foot-version" class="version">…</span></div>
      <div class="muted dev-only hidden">内核 <span id="foot-core" class="version">检测中</span></div>
    </div>
  </aside>
  <div id="main">
    <header id="topbar">
      <div id="page-title">仪表盘</div>
      <div id="top-actions">
        <div class="top-account" id="top-account" title="账户"><span class="acc-avatar">👤</span><span id="top-account-name">-</span></div>
        <button class="icon-btn" id="btn-accent" title="主题颜色"><span style="font-size:15px">🎨</span></button>
        <button class="icon-btn" id="btn-theme" title="白天/黑夜"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/></svg></button>
        <button class="icon-btn" id="btn-lang" title="Language / 语言">EN</button>
        <button class="icon-btn" id="btn-logout" title="退出"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/></svg></button>
      </div>
    </header>
    <main id="content">

      <!-- Login view -->
      <div id="view-login" class="view active">
        <div class="auth-boot"><span class="spinner"></span>正在验证登录状态…</div>
        <div style="max-width:420px;margin:8vh auto 0">
          <div class="card" id="login-card">
            <h2 id="login-title">登录</h2>
            <div id="login-guest-hint" class="muted" style="font-size:12px;margin-bottom:12px"></div>
            <div class="row" style="margin-top:6px"><div><label>邮箱</label><input id="lg-email" type="email" autocomplete="username"></div></div>
            <div class="row"><div><label>密码</label><input id="lg-password" type="password" autocomplete="current-password"></div></div>
            <div style="display:flex;justify-content:space-between;margin-bottom:12px">
              <button class="quiet btn sm" id="lg-goto-register" type="button">注册</button>
              <button class="quiet btn sm" id="lg-goto-forget" type="button">忘记密码</button>
            </div>
            <button class="btn" id="lg-submit" style="width:100%">登录</button>
          </div>
          <div id="register-card" class="card hidden">
            <h2>注册</h2>
            <div class="row"><div><label>邮箱前缀</label><input id="rg-user" autocomplete="off"></div><div style="flex:0 0 110px"><label>后缀</label><select id="rg-suffix"></select></div></div>
            <div class="row"><div><label>密码（至少 <span id="rg-min">8</span> 位）</label><input id="rg-password" type="password"></div></div>
            <div class="row"><div><label>确认密码</label><input id="rg-confirm" type="password"></div></div>
            <div class="row"><div><label>邀请码（可选/必填）</label><input id="rg-invite" autocomplete="off"></div></div>
            <div id="rg-code-row" class="row"><div><label>邮箱验证码</label><input id="rg-code" autocomplete="one-time-code"></div><div style="flex:0 0 auto;align-self:end"><button class="secondary btn sm" id="rg-send-code">发送</button></div></div>
            <div style="display:flex;justify-content:space-between;margin-bottom:12px">
              <button class="quiet btn sm" id="rg-goto-login" type="button">返回登录</button>
            </div>
            <button class="btn" id="rg-submit" style="width:100%">注册</button>
          </div>
          <div id="forget-card" class="card hidden">
            <h2>忘记密码</h2>
            <div class="row" style="margin-top:6px"><div><label>邮箱</label><input id="fg-email" type="email"></div></div>
            <div class="row"><div><label>邮箱验证码</label><input id="fg-code" autocomplete="one-time-code"></div><div style="flex:0 0 auto;align-self:end"><button class="secondary btn sm" id="fg-send-code">发送</button></div></div>
            <div class="row"><div><label>新密码（至少 8 位）</label><input id="fg-password" type="password"></div></div>
            <div class="row"><div><label>确认新密码</label><input id="fg-confirm" type="password"></div></div>
            <div style="display:flex;justify-content:space-between;margin-bottom:12px">
              <button class="quiet btn sm" id="fg-goto-login" type="button">返回登录</button>
            </div>
            <button class="btn" id="fg-submit" style="width:100%">重置密码</button>
          </div>
        </div>
      </div>

      <!-- Dashboard -->
      <div id="view-dashboard" class="view">
        <div id="quota-warning" class="quota-warning hidden"></div>
        <div id="notice-banner" class="notice-banner hidden"><span class="icon">📢</span><span class="title" id="notice-title">加载中…</span><span class="chevron">›</span></div>
        <div id="dash-hero">
          <div class="metric"><small style="display:flex;align-items:center;justify-content:space-between;gap:8px"><span>实时速度</span><span class="speed-only-toggle"><label class="switch" style="transform:scale(.75);transform-origin:center"><input id="speed-proxy-only" type="checkbox" checked><span class="track"></span></label><span class="muted" style="font-size:11px;white-space:nowrap">仅代理</span></span></small><div class="metric-body"><div class="speed-row"><span class="spd">↓ <span id="dash-down-speed">0 B/s</span></span><span class="spd">↑ <span id="dash-up-speed">0 B/s</span></span></div><div class="sub" title="核心启动至今的累计流量；重启内核或设备后清零">本次运行累计：下载 <span id="dash-down-total">0 B</span> · 上传 <span id="dash-up-total">0 B</span></div></div></div>
          <div class="metric"><small>订阅流量</small><div class="metric-body"><strong id="dash-quota">-</strong><div class="sub" id="dash-quota-sub"></div></div></div>
          <div class="metric">
            <small>内存信息</small>
            <div class="metric-body"><div id="mem-info" class="metric-value">-</div></div>
          </div>
          <div class="metric">
            <small>代理控制 <span class="muted" id="mode-hint"></span></small>
            <div class="metric-body"><div class="mode-seg" id="mode-seg">
              <button data-mode="simple">简单</button>
              <button data-mode="split" class="active">分流</button>
              <button data-mode="global">全局</button>
            </div></div>
          </div>
          <div class="metric">
            <small>代理状态</small>
            <div class="metric-body"><div class="state-row"><strong id="dash-state">-</strong><label class="switch"><input id="proxy-toggle" type="checkbox"><span class="track"></span></label></div>
            <div class="sub">内核 <span id="dash-core">-</span></div>
            <div class="proxy-scope" style="display:flex;align-items:center;justify-content:flex-end;gap:10px;margin-top:4px">
              <label class="muted" style="font-size:11px;display:flex;align-items:center;gap:4px;cursor:pointer"><input id="proxy-ipv4" type="checkbox" checked> IPv4</label>
              <label class="muted" style="font-size:11px;display:flex;align-items:center;gap:4px;cursor:pointer"><input id="proxy-ipv6" type="checkbox" checked> IPv6</label>
            </div></div>
          </div>
        </div>
        <div class="dash-cards">
          <div class="dash-detect-row">
            <div class="card dcard">
              <h2>网络检测 <button class="quiet btn sm" id="net-detect-refresh">检测</button></h2>
              <div id="net-detect" class="ip-grid"></div>
            </div>
            <div class="card dcard">
              <h2>访问检查 <button class="quiet btn sm" id="conn-check-refresh">检测</button></h2>
              <div id="conn-check" class="conn-grid"></div>
            </div>
          </div>
        </div>
        <div class="card">
          <h2><span id="node-mode-title">节点信息</span><button class="quiet btn sm" id="switch-node-btn">切换节点</button></h2>
          <div id="node-summary"><div class="empty">正在加载</div></div>
        </div>
      </div>

      <!-- Shop -->
      <div id="view-shop" class="view">
        <div class="card">
          <h2 style="display:flex;align-items:center;justify-content:space-between;gap:10px"><span>套餐商店</span><button class="quiet btn sm" id="shop-coupons">优惠券</button></h2>
          <div id="plans" class="cards"><div class="empty" style="grid-column:1/-1">正在加载套餐</div></div>
        </div>
      </div>

      <!-- User (1:1 FlClash UserCenterView) -->
      <div id="view-user" class="view">
        <div class="card user-hero">
          <div class="row" style="align-items:center">
            <div style="flex:1"><div id="user-email" class="hero-name"></div><div id="user-plan" class="hero-plan"></div></div>
            <button class="btn sm secondary slim" id="checkin">签到</button>
            <button class="btn sm secondary slim" id="checkin-lucky">运气签到</button>
            <button class="btn sm logout slim" id="user-logout">退出登录</button>
          </div>
          <div class="row" style="align-items:center;margin-bottom:6px">
            <span style="font-size:13px;font-weight:500;flex:none" id="user-traffic-line"></span>
            <span style="flex:1"></span>
            <span style="font-size:13px;font-weight:500;flex:none;text-align:right" id="user-expire-line"></span>
          </div>
          <div class="meter"><div id="traffic-bar"></div></div>
          <div class="row" style="margin-top:12px">
            <button class="btn sm secondary" id="open-devices">设备管理</button>
            <button class="btn sm secondary" id="open-security">账户安全</button>
          </div>
          <div class="row" id="user-actions" style="margin-top:10px;display:none">
            <button class="btn sm secondary" id="renew-plan" style="display:none">续费套餐</button>
            <button class="btn" id="reset-traffic" style="display:none">重置流量</button>
            <button class="btn sm secondary" id="new-period" style="display:none">提前开启周期</button>
          </div>
        </div>
        <div class="menu-grid">
          <button class="menu-tile" data-tile="orders"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2h12v20l-2-1.5L14 22l-2-1.5L10 22l-2-1.5L6 22z"/><path d="M9 7h6M9 11h6M9 15h4"/></svg><span>订单记录</span><span class="tile-desc">查看订单历史</span></button>
          <button class="menu-tile" data-tile="traffic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 20V10M12 20V4M19 20v-7"/></svg><span>流量明细</span><span class="tile-desc">查看流量使用</span></button>
          <button class="menu-tile" data-tile="tickets"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 5h16v10H8l-4 4z"/><path d="M8 9h8M8 12h5"/></svg><span>我的工单</span><span class="tile-desc">联系客服</span></button>
          <button class="menu-tile" data-tile="website"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a15 15 0 0 1 0 18M12 3a15 15 0 0 0 0 18"/></svg><span>官网</span><span class="tile-desc">访问官方网站</span></button>
          <button class="menu-tile" data-tile="join"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="9" cy="8" r="4"/><path d="M2 21c0-3.3 3.1-6 7-6s7 2.7 7 6"/><path d="M19 8v4M17 10h4"/></svg><span>加入群组</span><span class="tile-desc">加入交流群</span></button>
          <button class="menu-tile" data-tile="wallet"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="6" width="18" height="13" rx="2"/><path d="M16 12h2"/></svg><span>我的钱包</span><span class="tile-desc">查看余额</span></button>
          <button class="menu-tile" data-tile="invite"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="8" r="4"/><path d="M4 21c0-3.3 3.1-6 7-6s7 2.7 7 6"/><path d="M21 4v4M19 6h4"/></svg><span>邀请管理</span><span class="tile-desc">邀请好友</span></button>
          <button class="menu-tile" data-tile="unlock"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V7a4 4 0 0 1 7.5-2"/></svg><span>解锁检测</span><span class="tile-desc">流媒体解锁</span></button>
          <button class="menu-tile" data-tile="toolbox"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L4 17l3 3 5.3-5.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2-2z"/></svg><span>工具箱</span><span class="tile-desc">设置与工具</span></button>
          <button class="menu-tile" data-tile="update" style="display:none"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v10M8 10l4 4 4-4"/><path d="M4 20h16"/></svg><span>检查更新</span><span class="tile-desc">检查新版本</span></button>
        </div>
        <!-- 子视图（隐藏容器）：菜单点击时移入弹窗，关闭后归还 -->
        <div id="user-subviews" class="hidden">
          <div class="card" id="facts-card"><div class="facts" id="user-facts"></div></div>
          <div class="card" id="settings-card">
            <h2>提醒设置</h2>
            <div class="row" style="align-items:center">
              <label class="switch"><input id="auto-renewal" type="checkbox"><span class="track"></span></label><span>自动续费</span>
              <label class="switch"><input id="remind-expire" type="checkbox"><span class="track"></span></label><span>到期提醒</span>
              <label class="switch"><input id="remind-traffic" type="checkbox"><span class="track"></span></label><span>流量提醒</span>
            </div>
            <button class="btn sm secondary" id="save-settings">保存设置</button>
          </div>
          <div class="card" id="account-op-card">
            <h2>账户操作</h2>
            <div class="row">
              <div><label>签到流量（可选 MB/GB）</label><input id="checkin-input" placeholder="留空普通签到"></div>
              <div style="flex:none"><button class="btn sm" id="checkin-quota">签到</button></div>
            </div>
            <div class="row">
              <div><label>礼品卡</label><input id="giftcard" autocomplete="off"></div>
              <div style="flex:none"><button class="btn sm secondary" id="redeem">兑换</button></div>
            </div>
          </div>
          <div class="card" id="devices-card">
            <h2>设备 <span id="device-quota" class="muted"></span></h2>
            <div id="devices"></div>
          </div>
          <div class="card" id="tickets-card">
            <h2>工单 <button class="quiet btn sm" id="ticket-refresh">刷新</button> <button class="btn sm" id="ticket-new">新建工单</button></h2>
            <div id="tickets" class="table-wrap"></div>
          </div>
          <div class="card" id="traffic-card">
            <h2>流量明细</h2>
            <div id="traffic-log" class="table-wrap"></div>
            <h2 style="margin-top:16px">签到记录</h2>
            <div id="checkin-log" class="table-wrap"></div>
          </div>
          <div class="card" id="unlock-card">
            <h2>节点解锁查询 <button class="quiet btn sm" id="unlock-refresh">刷新</button></h2>
            <div class="unlock-filter" id="unlock-filter"></div>
            <div id="unlock-table" class="table-wrap"></div>
          </div>
        </div>
      </div>

      <!-- Support -->
      <div id="view-support" class="view">
        <div class="card" style="text-align:center;padding:36px">
          <h2 style="justify-content:center">在线客服与知识库</h2>
          <p class="muted" style="margin-bottom:18px">客服与知识库将在浏览器新标签页中打开</p>
          <div style="display:flex;gap:10px;justify-content:center;flex-wrap:wrap">
            <button class="btn" id="open-chatwoot">在线客服</button>
          </div>
        </div>
      </div>

      <!-- Verification: Connections -->
      <div id="view-connections" class="view">
        <div class="card">
          <h2>活动连接 <span id="conn-count" class="muted"></span></h2>
          <div class="dev-filter">
            <input id="conn-search" type="search" placeholder="搜索目标、网络、规则" autocomplete="off">
            <select id="conn-network" aria-label="网络筛选"><option value="">全部网络</option></select>
            <span id="conn-filter-count" class="filter-count"></span>
          </div>
          <div id="connections" class="table-wrap"></div>
        </div>
      </div>

      <!-- Verification: Requests -->
      <div id="view-requests" class="view">
        <div class="card">
          <h2>请求记录 <span class="muted">最近连接元数据</span></h2>
          <div class="dev-filter">
            <input id="request-search" type="search" placeholder="搜索目标、网络、规则" autocomplete="off">
            <select id="request-network" aria-label="网络筛选"><option value="">全部网络</option></select>
            <span id="request-filter-count" class="filter-count"></span>
          </div>
          <div id="requests" class="table-wrap"></div>
        </div>
      </div>

      <!-- Verification: Tools -->
      <div id="view-tools" class="view">
        <div class="grid2">
          <div class="card">
            <h2>验证模式</h2>
            <label>修改验证密码</label>
            <input id="dev-old-password" type="password" placeholder="当前密码（已设自定义密码时必填）" style="display:none;margin-bottom:8px" autocomplete="off">
            <input id="dev-new-password" type="password" placeholder="新密码（至少 4 位）" autocomplete="new-password">
            <div style="margin-top:10px;display:flex;gap:8px"><button class="btn sm" id="dev-save-password">保存</button><button class="btn sm secondary" id="dev-disable">退出验证模式</button></div>
            <div class="muted" id="dev-status" style="margin-top:10px;font-size:12px"></div>
          </div>
          <div class="card">
            <h2>系统信息</h2>
            <div id="sys-info" class="muted"></div>
          </div>
          <div class="card">
            <h2>测试</h2>
            <button class="btn sm secondary" id="dev-test-notice">发送测试消息</button>
            <button class="btn sm secondary" id="dev-test-log" style="margin-top:8px">生成测试日志</button>
          </div>
        </div>
      </div>

      <!-- Verification: Logs -->
      <div id="view-logs" class="view">
        <div class="card">
          <h2>内核日志</h2>
          <div class="dev-filter">
            <input id="log-search" type="search" placeholder="搜索时间、级别、内容" autocomplete="off">
            <select id="log-level" aria-label="日志级别"><option value="">全部级别</option></select>
            <span id="log-filter-count" class="filter-count"></span>
          </div>
          <div id="logs-box"><div class="empty">暂无日志</div></div>
        </div>
      </div>

      <!-- Verification: Resources -->
      <div id="view-resources" class="view">
        <div class="card">
          <h2>资源状态</h2>
          <div id="resources"><div class="empty">加载中…</div></div>
        </div>
      </div>

    </main>
  </div>
</div>

<!-- Notice dialog -->
<dialog id="notice-dialog"><div class="dialog-body">
  <h2 id="notice-dialog-title">公告</h2>
  <div id="notice-dialog-body" class="notice-body" style="font-size:13px;line-height:1.7;white-space:pre-wrap"></div>
</div></dialog>

<!-- Payment dialog -->
<dialog id="payment-dialog"><div class="dialog-body">
  <h2>发起支付</h2>
  <div id="payment-body" class="muted">…</div>
  <div class="dialog-actions"><button class="btn sm" id="payment-submit">继续支付</button></div>
</div></dialog>

<!-- Dev mode dialog -->
<dialog id="dev-dialog"><div class="dialog-body">
  <h2 id="dev-dialog-title">验证模式</h2>
  <div id="dev-dialog-body">
    <label>请输入验证密码</label><input id="dev-password" type="password" autocomplete="off">
  </div>
  <div class="dialog-actions"><button class="btn sm" id="dev-confirm">确认</button></div>
</div></dialog>

<div id="notice" class="notice"></div>

<script>
/* ============ helpers ============ */
var CSRF = '';
function $(id){return document.getElementById(id)}
function esc(s){if(s==null)return '';return String(s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function money(v){var n=Number(v)||0;if(n%100===0)return n/100;return (n/100).toFixed(2)}
var BYTE_UNITS=['B','KB','MB','GB','TB','PB'];
/* 数值格式：<10 两位、<100 一位、≥100 整数 —— 保证不会出现 4 位数。 */
function fmtFixed(v){return v.toFixed(v<10?2:(v<100?1:0))}
/* 单位快换：当前单位下达到 4 位就换下一级，不必等到 1024。阈值用 999.5
   而不是 1000 —— 否则 999.9 KB 会被四舍五入显示成 "1000 KB"（又是 4 位）。
   按 1000 进制换算，换级后一定 ≥1.00（不会出现 0.98 GB 这种）。 */
function fmtBytes(b){
  b=Number(b)||0;
  if(!isFinite(b)||b<=0)return '0 B';
  var i=0;
  while(b>=999.5&&i<BYTE_UNITS.length-1){b/=1000;i++}
  return i===0?(Math.round(b)+' B'):(fmtFixed(b)+' '+BYTE_UNITS[i]);
}
/* 内存/存储类输入是 MB（内核与系统都按 MiB 报数）：同样 4 位就换级，
   但按 1024 换算（1009.6 MB → 0.99 GB，而不是等到 1024 MB 才换）。 */
function fmtSize(mb){
  var v=Number(mb)||0;
  if(v<=0)return '-';
  if(v<999.5)return fmtFixed(v)+' MB';
  v=v/1024;if(v<999.5)return fmtFixed(v)+' GB';
  v=v/1024;if(v<999.5)return fmtFixed(v)+' TB';
  return fmtFixed(v/1024)+' PB';
}
/* 比值显示（已用 / 总量）：两侧各自按量级选单位。128 TB 的套餐不能再写成
   128000.00 GB；而量级差很大时（1.5 GB / 125 TB）各自换算也是唯一诚实的写法。 */
function fmtPair(a,b){return fmtBytes(a)+' / '+fmtBytes(b)}
/* 仅代理显示开关：localStorage 持久化（默认仅代理），切换立即生效 */
function speedProxyOnly(){try{return localStorage.getItem('router_speed_proxy_only')!=='0'}catch(_){return true}}
function fmtSpeed(b){return fmtBytes(b)+'/s'}
function dateText(t){if(!t)return '-';if(typeof t==="number"){var d=new Date(t<100000000000?t*1000:t);if(isNaN(d))return String(t);return d.getFullYear()+'-'+String(d.getMonth()+1).padStart(2,'0')+'-'+String(d.getDate()).padStart(2,'0')}var d2=new Date(t);if(isNaN(d2))return String(t);if(String(t).length<=10&&String(t).indexOf('-')<0){d2=new Date((Number(t)||0)*1000)}return d2.getFullYear()+'-'+String(d2.getMonth()+1).padStart(2,'0')+'-'+String(d2.getDate()).padStart(2,'0')}
/* 订单时间：YYYY-MM-DD HH:mm（与 FlClash _fmtTime 对齐） */
function orderTimeText(t){var ds=dateText(t);if(ds==='-')return '-';var d=new Date(typeof t==="number"?(t<100000000000?t*1000:t):t);if(typeof t==="string"&&String(t).length<=10&&String(t).indexOf('-')<0)d=new Date((Number(t)||0)*1000);if(isNaN(d))return ds;return ds+' '+String(d.getHours()).padStart(2,'0')+':'+String(d.getMinutes()).padStart(2,'0')}
function resetInDays(day){day=Number(day)||0;if(day<1||day>31)return 0;var now=new Date();var target=new Date(now.getFullYear(),now.getMonth(),day);if(target<now)target=new Date(now.getFullYear(),now.getMonth()+1,day);return Math.max(0,Math.ceil((target-now)/86400000))}
function resetText(days){
  days=resetInDays(days);
  return days<=0?t('今日重置流量'):t('于 ')+days+t(' 日后重置流量');
}
function notice(text){var el=$('notice');el.textContent=text||'';el.classList.add('show');clearTimeout(notice.timer);if(text)notice.timer=setTimeout(function(){el.classList.remove('show')},5000)}
/* 常驻提示：不自动消失，直到后续 notice() 替换（如订阅更新中） */
function noticeSticky(text){var el=$('notice');clearTimeout(notice.timer);notice.timer=0;el.textContent=text||'';el.classList.add('show')}
/* about:blank 占位窗口立即写入“加载中”提示，避免白屏直到目标页加载 */
function showWinLoading(win,label){
  if(!win)return;
  try{
    win.document.write('<!doctype html><html><head><meta charset="utf-8"><title>'+String(label).replace(/[<>&"]/g,function(c){return {'<':'&lt;','>':'&gt;','&':'&amp;','"':'&quot;'}[c]})+'</title></head><body style="margin:0;display:flex;align-items:center;justify-content:center;height:100vh;font-family:system-ui,sans-serif;background:#fff;color:#666;font-size:15px">'+String(label).replace(/[<>&"]/g,function(c){return {'<':'&lt;','>':'&gt;','&':'&amp;','"':'&quot;'}[c]})+'…</body></html>');
    win.document.close();
  }catch(_){}
}
function authHeaders(extra){var h=Object.assign({'X-CSRF-Token':CSRF},extra||{});return h}
/* Map backend error codes to friendly, localized messages. */
var ERR_ZH={'session_required':'登录已过期，请重新登录','login_required':'请先登录','subscription_not_ready':'订阅未就绪，请等订阅下载完成后再开启','account_bound':'该账号已被绑定','site_not_initialized':'站点未初始化','origin_not_allowed':'来源不被允许','invalid_login_request':'登录请求无效','too_many_login_attempts':'尝试次数过多，请稍后再试','method_not_allowed':'请求方法不允许','operation_failed':'操作失败，请重试','client_update_required':'客户端需要更新','invalid_credentials':'邮箱或密码错误','account_restricted':'您已经被限制，请联系管理员','account_suspended':'您的账户已被禁用','device_binding_limit':'设备数量已达上限，请先在客户端解绑其他设备，或联系管理员处理','device_name_not_allowed':'该设备名称不被允许登录，请联系管理员','ticket_message_too_short':'工单内容过短','elevation_required':'该操作需要二次验证','verify_password_required':'尚未设置管理验证密码，请先在「安全设置」中设置','invalid_verify_password':'管理验证密码错误','invalid_dev_password':'密码错误','invalid_dev_request':'请求无效','admin_password_required':'开启严格模式前请先设置管理验证密码','update_https_required':'已开启强制 HTTPS，面板/升级地址仍为 http，无法更新','strict_mode_disabled':'严格模式已开启，关闭需要二次验证','renewal_time_not_enough':'剩余订阅时长不足，无法提前开启下月流量周期','renewal_not_allowed':'当前不支持提前开启流量周期','operation_too_frequent':'操作过于频繁，请稍后再试','user_not_found':'用户不存在','save_failed':'保存失败，请稍后重试'};
var ERR_EN={'session_required':'Session expired, please sign in again','login_required':'Please sign in first','subscription_not_ready':'Subscription not ready — wait for it to finish downloading before enabling','account_bound':'This account is already bound','site_not_initialized':'Site not initialized','origin_not_allowed':'Origin not allowed','invalid_login_request':'Invalid login request','too_many_login_attempts':'Too many attempts, try again later','method_not_allowed':'Method not allowed','operation_failed':'Operation failed, please retry','client_update_required':'Client update required','invalid_credentials':'Invalid email or password','account_restricted':'Your account is restricted, please contact the administrator','account_suspended':'Your account has been suspended','device_binding_limit':'Device limit reached, please unbind other devices in the client or contact the administrator','device_name_not_allowed':'This device name is not allowed, please contact the administrator','ticket_message_too_short':'Ticket message is too short','elevation_required':'This action requires secondary verification','verify_password_required':'No management verification password set; configure it in Security Settings first','invalid_verify_password':'Wrong verification password','invalid_dev_password':'Incorrect password','invalid_dev_request':'Invalid request','admin_password_required':'Set a management verification password before enabling strict mode','update_https_required':'HTTPS is enforced but the panel/update address is still http','strict_mode_disabled':'Strict mode is on; turning it off requires verification','renewal_time_not_enough':'Not enough subscription time left to activate the next period ahead','renewal_not_allowed':'Activating a period ahead is not supported','operation_too_frequent':'Operation too frequent, please try again later','user_not_found':'The user does not exist','save_failed':'Save failed, please try again later'};
function apiMsg(data,status){
  var code=data.code||data.error||'';
  // 已知稳定错误码优先本地化：面板返回的 message 可能是英文，直接展示会串语言。
  var d=currentLang()==='en'?ERR_EN:ERR_ZH;
  if(code&&d[code])return d[code];
  if(data.message&&typeof data.message==='string'&&data.message.trim()&&String(data.message).trim()!==code)return data.message;
  if(code)return code;
  return 'HTTP '+status;
}
function fetchSignal(ms){var c=new AbortController();setTimeout(function(){try{c.abort()}catch(_){}},ms||15000);return c.signal}
async function getJSON(url,timeoutMs){var res=await fetch(url,{headers:authHeaders(),signal:fetchSignal(timeoutMs)});var data=await res.json().catch(function(){return{}});if(!res.ok){throw new Error(apiMsg(data,res.status))}return data}
/* postJSON：统一 POST 助手，内置「严格模式二次验证」重试。
   敏感端点在严格模式下返回 403 elevation_required / verify_password_required /
   invalid_verify_password —— 这里弹出管理验证密码输入框，带 X-Verify-Password
   重试；服务端验证通过后 10 分钟内免重复输入（与后端 elevation 缓存一致）。
   管理验证密码由使用者在「安全设置」里自行设置，与验证密码无关。 */
async function postJSON(url,body){return postJSONOnce(url,body,undefined,0)}
async function postJSONOnce(url,body,verifyPassword,attempts){
  var headers=Object.assign({'Content-Type':'application/json'},authHeaders());
  if(verifyPassword)headers['X-Verify-Password']=verifyPassword;
  var res=await fetch(url,{method:'POST',headers:headers,body:JSON.stringify(body||{}),signal:fetchSignal()});
  var data=await res.json().catch(function(){return{}});
  if(!res.ok){
    if(res.status===403&&attempts<3){
      var code=data.error||'';
      if(code==='elevation_required'||(code==='invalid_verify_password'&&verifyPassword)){
        var password=await promptVerifyPassword();
        if(password!=null&&password!=='')return postJSONOnce(url,body,password,attempts+1);
      }
    }
    throw new Error(apiMsg(data,res.status));
  }
  return data;
}
function promptVerifyPassword(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+esc(t('敏感操作验证'))+'</h2><p style="font-size:13px;line-height:1.7;color:var(--muted)">'+esc(t('严格模式已开启：请输入管理验证密码以继续（10 分钟内免重复输入）'))+'</p><input id="ep-password" type="password" autocomplete="off"><div class="dialog-actions"><button class="quiet btn sm" id="ep-cancel">'+esc(t('取消'))+'</button><button class="btn sm" id="ep-ok">'+esc(t('确认'))+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    var input=d.querySelector('#ep-password');try{input.focus()}catch(_){}
    function done(value){d.close();try{d.remove()}catch(_){};resolve(value)}
    d.querySelector('#ep-ok').onclick=function(){done(input.value)};
    d.querySelector('#ep-cancel').onclick=function(){done(null)};
    input.onkeydown=function(e){if(e.key==='Enter'){e.preventDefault();done(input.value)}};
    addDialogX(d,function(){done(null)});
  });
}
function setView(name){
  document.querySelectorAll('.nav-item').forEach(function(b){b.classList.toggle('active',b.dataset.view===name)});
  document.querySelectorAll('.view').forEach(function(v){v.classList.toggle('active',v.id==='view-'+name)});
  var titles={login:'登录',dashboard:'仪表盘',shop:'商店',user:'用户中心',support:'支持',connections:'连接',requests:'请求',tools:'工具',logs:'日志',resources:'资源'};
  $('page-title').textContent=t(titles[name]||name);
  stopDevPoll();
  if(resourcesTimer){clearInterval(resourcesTimer);resourcesTimer=null}
  // 连接/请求/日志视图：内容占满右侧窗口（对应 FlClash 全页视图）
  var content=document.getElementById('content');
  if(content)content.classList.toggle('dev-fill',name==='connections'||name==='requests'||name==='logs');
  if(name==='dashboard'){loadStatus();loadGroups();loadNotice()}
  if(name==='shop')loadPlans();
  if(name==='user')loadUserBrief(false);   // 10 秒内切回来不重复拉
  if(name==='connections'){loadConnections();startDevPoll()}
  if(name==='requests'){loadRequests();startDevPoll()}
  if(name==='logs'){loadLogs();startDevPoll()}
  if(name==='resources'){loadResources();resourcesTimer=setInterval(loadResources,10000)}
  if(name==='tools')loadDevStatus();
}

var lastNotices=[];
function linkify(html){
  return String(html||'').replace(/(https?:\/\/[^\s<"']+)/g,'<a href="$1" target="_blank" rel="noopener">$1</a>');
}
async function loadNotice(){
  try{
    if(!portal.user)portal=await getJSON('/api/portal/overview');
    lastNotices=portal.notices||[];
    var banner=$('notice-banner');
    if(lastNotices.length){
      $('notice-title').textContent=(lastNotices[0].title)||t('公告');
      banner.classList.remove('hidden');
    } else {
      banner.classList.add('hidden');
    }
  }catch(e){}
}
function openNoticeDialog(){
  if(!lastNotices.length)return;
  var n=lastNotices[0];
  $('notice-dialog-title').textContent=(n.title)||t('公告');
  $('notice-dialog-body').innerHTML=linkify(n.content||'');
  $('notice-dialog').showModal();
}

/* ============ session / login ============ */
var state={loggedIn:false,siteReady:false};
function applyBrand(s){
  state.brand=s;
  // 英文模式显示英文站名（site_name=remoteConfig.SiteName.en），否则中文
  var name=currentLang()==='en'?(s.site_name||s.site_name_zh||'Router'):(s.site_name_zh||s.site_name||'Router');
  $('brand-name').textContent=name;
  document.title=name;
  var logo=$('brand-logo');
  if(s.site_logo){
    logo.innerHTML='<img src="'+esc(s.site_logo)+'" alt="" onerror="this.parentNode.innerHTML=\'<span class=\&quot;fallback\&quot;>'+esc((name||'R').charAt(0).toUpperCase())+'</span>\'">';
  } else {
    logo.innerHTML='<span class="fallback">'+esc((name||'R').charAt(0).toUpperCase())+'</span>';
  }
}
function updateNavVisibility(){
  var logged=state.loggedIn;
  // Core feature views require login; hide them from the sidebar when logged out.
  ['dashboard','shop','user','support'].forEach(function(view){
    var item=document.querySelector('.nav-item[data-view="'+view+'"]');
    if(item)item.classList.toggle('hidden',!logged);
  });
  var section=$('nav-section-label');
  if(section)section.classList.toggle('hidden',!(logged&&devEnabled));
  // 左下角「重启内核 / 更新订阅」是登录后才允许的操作（未登录点了只会拿到
  // 401）：未登录时整行隐藏（初始 HTML 也带 hidden，避免状态回来前先闪一下）。
  var tools=document.querySelector('#side-actions .side-tools');
  if(tools)tools.classList.toggle('hidden',!logged);
  // Verification-only items require login AND the unlocked dev flag.
  document.querySelectorAll('.nav-item.dev-only').forEach(function(item){
    item.classList.toggle('hidden',!(logged&&devEnabled));
  });
}
/* 侧栏信息：内网 IP(v4/v6 两行) / 端口(每两个一行) / 负载 */
var sysSummary={lan:'-',lan6:'',mixed:'-',tproxy:'-',dns:'-',controller:'-',load:''};
function renderSysSummary(){
  var lan=$('side-lan');if(lan)lan.innerHTML=t('内网 IP')+' '+esc(sysSummary.lan)+(sysSummary.lan6?('<br>IPv6 '+esc(sysSummary.lan6)):'');
  var ports=$('side-ports');if(ports)ports.innerHTML=t('混合')+' '+sysSummary.mixed+' · TProxy '+sysSummary.tproxy+'<br>DNS '+sysSummary.dns;
  var load=$('side-load');if(load)load.textContent=t('负载')+' '+(sysSummary.load||'-');
}
async function loadStatus(){
  try{
    var s=await getJSON('/api/status');
    state.loggedIn=s.logged_in;state.siteReady=s.site_ready;state.csrf=s.csrf_token;
    // 远程站点延时显示优化（FlClash minLatencyThresholdMs / latencyReductionPct）
    LAT_THRESH=Number(s.min_latency_threshold_ms)||0;
    LAT_PCT=Number(s.latency_reduction_pct)||0;
    // Always keep the CSRF token in sync with the server session (survives
    // service restarts where localStorage may hold a stale token).
    if(s.csrf_token){CSRF=s.csrf_token;try{localStorage.setItem('router_csrf',CSRF)}catch(_){}}
    else{CSRF=localStorage.getItem('router_csrf')||''}
    applyBrand(s);
    if($('top-account-name'))$('top-account-name').textContent=s.logged_in?esc(s.bound_email||'-'):t('未登录');
    // 「订阅流量」卡**不在这里写**：本接口的 total/remaining 来自路由本地缓存的
    // 订阅快照（只在拉订阅时更新），而面板直查是实时的，两处一起写就会让卡片
    // 在老数据与新数据之间反复跳。该卡现在只由 renderQuota() 驱动。
    $('dash-state').textContent=s.proxy_enabled?t('运行中'):t('已关闭');
    // 内核版本属于内部信息：普通用户只看「运行中/未连接」。
    var coreText=s.core_reachable?((devEnabled&&s.core_version)?('v'+esc(s.core_version)):t('运行中')):t('未连接');
    $('dash-core').textContent=coreText;
    $('foot-core').textContent=coreText;
    // 刷新页面后如果安装还在进行，自动回到进度弹窗（弹窗已打开时不重复弹）。
    if(s.update_running&&!$('upd-log'))openUpdateProgress();
    $('foot-version').textContent=s.version?('v'+esc(s.version)):'';
    $('proxy-toggle').checked=!!s.proxy_enabled;
    if($('proxy-ipv4'))$('proxy-ipv4').checked=s.proxy_ipv4!==false;
    if($('proxy-ipv6'))$('proxy-ipv6').checked=s.proxy_ipv6!==false;
    var p=s.ports||{};
    sysSummary.mixed=p.mixed||'-';sysSummary.tproxy=p.tproxy||'-';sysSummary.dns=p.dns||'-';sysSummary.controller=p.controller||'-';
    renderSysSummary();
    if(s.outbound_mode){curMode=s.outbound_mode;document.querySelectorAll('#mode-seg button').forEach(function(b){b.classList.toggle('active',b.dataset.mode===s.outbound_mode)})}
    if(s.common_ports_only!==undefined)commonPortsOnly=!!s.common_ports_only;
    /* 有新版本时提醒一次（同一版本不重复弹，用户可在面板里忽略）。
       面板没给版本表时不提示 —— 不能把"不知道"说成"已是最新"。 */
    if(s.update_available&&s.latest_version){
      var updIgnored=false;
      try{updIgnored=localStorage.getItem('router_ignore_version')===s.latest_version}catch(_){}
      if(!updIgnored&&window._updateNotified!==s.latest_version){
        window._updateNotified=s.latest_version;
        notice(t('发现新版本 ')+s.latest_version+t('，可在「工具箱 → 检查更新」中查看'));
      }
    }
    renderNodeSummary();
    updateNavVisibility();
    if(!state.loggedIn){showLogin()}
    else{hideLogin();if(!document.querySelector('.nav-item.active'))setView('dashboard')}
    return s;
  }catch(e){return null}
  finally{try{document.body.classList.remove('boot')}catch(_){}}
}
async function loadTelemetry(){
  if(!state.loggedIn)return;
  try{var t=await getJSON('/api/telemetry');
    devTelemetry.connections=t.connections||[];
    devTelemetry.logs=t.logs||[];
    var tr=t.traffic||{};
    var only=speedProxyOnly();
    var upB=only?(Number(tr.proxyUp)||0):(Number(tr.up)||0);
    var downB=only?(Number(tr.proxyDown)||0):(Number(tr.down)||0);
    $('dash-down-speed').textContent=fmtBytes(downB)+'/s';
    $('dash-up-speed').textContent=fmtBytes(upB)+'/s';
    /* 本次运行累计走内核自己的累计计数器（upTotal/downTotal，仅代理时用
       proxyUpTotal/proxyDownTotal），与 FlClash 的 getTotalTraffic 同源：内核
       statistic 每笔流量都累加，重启内核才清零。
       ⚠️ 以前这里是把「当前还活着的连接」的字节相加 —— 连接一关字节就消失，
       于是开机几天也只显示几十 MB（用户实测报障）。 */
    var dt=only?(Number(tr.proxyDownTotal)||0):(Number(tr.downTotal)||0);
    var ut=only?(Number(tr.proxyUpTotal)||0):(Number(tr.upTotal)||0);
    $('dash-down-total').textContent=fmtBytes(dt);
    $('dash-up-total').textContent=fmtBytes(ut);
    if(t.status){
      var st=t.status;
      // 同上：订阅流量卡只走面板直查。这里每秒跑一次，一旦写进去就是「老数据
      // 每秒盖新数据」的反复横跳。
      $('dash-state').textContent=st.proxy_enabled?t('运行中'):t('已关闭');
      $('proxy-toggle').checked=!!st.proxy_enabled;
      if($('proxy-ipv4'))$('proxy-ipv4').checked=st.proxy_ipv4!==false;
      if($('proxy-ipv6'))$('proxy-ipv6').checked=st.proxy_ipv6!==false;
      if(st.outbound_mode&&st.outbound_mode!==curMode){curMode=st.outbound_mode;document.querySelectorAll('#mode-seg button').forEach(function(b){b.classList.toggle('active',b.dataset.mode===curMode)});renderNodeSummary()}
    }
    if(t.logs&&t.logs.length){renderLogs(devTelemetry.logs)}
    if(t.connections && document.getElementById('view-connections').classList.contains('active')){renderConnections(devTelemetry.connections)}
    if(t.connections && document.getElementById('view-requests').classList.contains('active')){renderRequests(devTelemetry.connections)}
  }catch(e){if(e&&e.message&&/登录已过期|session|请先登录/.test(e.message))loadStatus()}
}
var devTelemetry={connections:[],logs:[]};
var devFilters={
  connections:{search:'',network:''},
  requests:{search:'',network:''},
  logs:{search:'',level:''}
};
function filterText(value){return String(value==null?'':value).toLowerCase().trim()}
function networkOf(connection){return String((connection&&connection.metadata&&connection.metadata.network)||'')}
function connectionSearchText(connection){
  var m=connection&&connection.metadata||{};
  return [targetOf(m),networkOf(connection),connection.rule,(connection.chains||[]).join(' '),m.sourceIP,m.destinationIP,m.sourcePort,m.destinationPort].join(' ');
}
function filterConnections(conns,kind){
  var filter=devFilters[kind],search=filterText(filter.search),network=filter.network;
  return (conns||[]).filter(function(c){
    return (!network||networkOf(c)===network)&&(!search||filterText(connectionSearchText(c)).indexOf(search)!==-1);
  });
}
function refreshFilterOptions(id,values,allLabel){
  var select=$(id);if(!select)return;
  var current=select.value,unique={};
  (values||[]).forEach(function(value){value=String(value||'');if(value)unique[value]=true});
  select.innerHTML='';
  var all=document.createElement('option');all.value='';all.textContent=t(allLabel);select.appendChild(all);
  Object.keys(unique).sort().forEach(function(value){var option=document.createElement('option');option.value=value;option.textContent=value;select.appendChild(option)});
  select.value=unique[current]?current:'';
  return select.value;
}
function filterCount(id,shown,total){
  var el=$(id);if(el)el.textContent=(shown===total?'':t('显示 ')+shown+t(' / ')+total);
}
function bindLogStream(cur){devTelemetry.logs=cur||[];renderLogs(devTelemetry.logs)}
/* 日志全量渲染：最新在最上面（默认顶部），200 条上限 */
function renderLogs(logs){
  var box=$('logs-box');if(!box)return;box.dataset.bound='1';
  var source=(logs||[]).slice(-200),filter=devFilters.logs;
  filter.level=refreshFilterOptions('log-level',source.map(function(l){return l.level}), '全部级别');
  var search=filterText(filter.search);
  var rows=source.filter(function(l){
    var text=[l.time,l.level,l.message].join(' ');
    return (!filter.level||String(l.level||'')===filter.level)&&(!search||filterText(text).indexOf(search)!==-1);
  }).reverse();
  filterCount('log-filter-count',rows.length,source.length);
  box.innerHTML=rows.map(function(l){return '<div>['+esc(l.time)+'] '+esc(l.level)+' '+esc(l.message)+'</div>'}).join('')||'<div class="empty">'+t('暂无日志')+'</div>';
  box.scrollTop=0;
}
function appendLog(l){var box=$('logs-box');if(box.dataset.bound!=='1')return;var line=document.createElement('div');line.textContent='['+l.time+'] '+l.level+' '+l.message;box.insertBefore(line,box.firstChild);while(box.children.length>200)box.removeChild(box.lastChild);box.scrollTop=0}

/* ============ theme ============ */
var ACCENTS={
  emerald:{dark:'#4fd1a5',darkDim:'#2f7f63',light:'#0f9d74',lightDim:'#2f9d7c'},
  blue:{dark:'#6ab0ff',darkDim:'#2f6fbf',light:'#1f6fd0',lightDim:'#3f88e0'},
  violet:{dark:'#b78cff',darkDim:'#7a4fd0',light:'#7a3fd0',lightDim:'#9a5ff0'},
  amber:{dark:'#f0b95c',darkDim:'#a9711c',light:'#c07a12',lightDim:'#d99a30'},
  cyan:{dark:'#5ad0d8',darkDim:'#2f8f9c',light:'#0f7f8c',lightDim:'#2fa3b0'},
  rose:{dark:'#ff8ba0',darkDim:'#c04a66',light:'#d0405c',lightDim:'#e56b85'}
};
function applyAccent(){
  // 主题色每次「新访问」随机（新标签/新浏览器窗口算新开；同一会话内刷新保持）：
  // 存在 sessionStorage 里，关标签即丢弃，下次再随机。用户点选也只在本次会话生效。
  var key=null;try{key=sessionStorage.getItem('router_accent')}catch(_){}
  if(!key||!ACCENTS[key]){
    var names=Object.keys(ACCENTS);
    key=names[Math.floor(Math.random()*names.length)];
    try{sessionStorage.setItem('router_accent',key)}catch(_){}
  }
  var a=ACCENTS[key]||ACCENTS.emerald;
  var th=document.documentElement.getAttribute('data-theme')==='light'?'light':'dark';
  document.documentElement.style.setProperty('--accent',a[th]);
  document.documentElement.style.setProperty('--accent-dim',a[th+'Dim']);
}
// 默认主题：没手动选过就跟随系统（prefers-color-scheme）；系统未表态时按本地
// 时间（7:00–19:00 白天）。用户点过切换后以 localStorage 里的选择为准。
function preferredTheme(){
  var saved=null;try{saved=localStorage.getItem('router_theme')}catch(_){}
  if(saved==='light'||saved==='dark')return saved;
  try{
    if(window.matchMedia){
      if(window.matchMedia('(prefers-color-scheme: light)').matches)return 'light';
      if(window.matchMedia('(prefers-color-scheme: dark)').matches)return 'dark';
    }
  }catch(_){}
  var h=new Date().getHours();
  return (h>=7&&h<19)?'light':'dark';
}
function applyTheme(){
  var th=preferredTheme();
  document.documentElement.setAttribute('data-theme',th);
  var btn=$('btn-theme');
  if(btn)btn.innerHTML=th==='dark'?'<span style="font-size:15px">☀️</span>':'<span style="font-size:15px">🌙</span>';
  applyAccent();
}
function toggleTheme(){
  var th=document.documentElement.getAttribute('data-theme')==='light'?'dark':'light';
  try{localStorage.setItem('router_theme',th)}catch(_){}
  applyTheme();
}
// 系统主题变化时实时跟随（仅限用户没手动锁定过主题时）。
try{
  if(window.matchMedia){
    var themeMQ=window.matchMedia('(prefers-color-scheme: light)');
    var onThemeMQ=function(){var saved=null;try{saved=localStorage.getItem('router_theme')}catch(_){};if(!saved)applyTheme()};
    if(themeMQ.addEventListener)themeMQ.addEventListener('change',onThemeMQ);
    else if(themeMQ.addListener)themeMQ.addListener(onThemeMQ);
  }
}catch(_){}
function openAccentPicker(){
  var names=Object.keys(ACCENTS);
  var dlg=document.createElement('dialog');
  var html='<div class="dialog-body"><h2>'+t('主题颜色')+'</h2><div class="accent-grid">'+names.map(function(k){
    var a=ACCENTS[k];
    return '<button class="accent-swatch" data-accent="'+k+'" title="'+k+'" style="background:'+a.dark+'"></button>';
  }).join('')+'</div></div>';
  dlg.innerHTML=html;document.body.appendChild(dlg);dlg.showModal();addDialogX(dlg);
  dlg.querySelectorAll('.accent-swatch').forEach(function(b){
    b.onclick=function(){try{sessionStorage.setItem('router_accent',b.dataset.accent)}catch(_){};applyAccent();dlg.close();try{dlg.remove()}catch(_){}};
  });
}
/* ============ dashboard system info ============ */
function countryEmoji(code){
  code=String(code||'').toUpperCase();if(code.length!==2)return '🌐';
  return String.fromCodePoint(0x1F1E6+code.charCodeAt(0)-65)+String.fromCodePoint(0x1F1E6+code.charCodeAt(1)-65);
}
/* 网络检测卡片渲染（共用）：IP 地址 2x2 网格（OpenClash 风格） */
function maskWANIP(ip){
  var parts=String(ip||'').split('.');
  if(parts.length===4)return parts[0]+'.'+parts[1]+'.*.*';
  var v6=String(ip||'').split(':');
  if(v6.length>=4)return v6[0]+':'+v6[1]+':'+v6[2]+':'+v6[3]+':***';
  return String(ip||'');
}
var ipLabels={upaiyun:'UpaiYun',ipipnet:'IPIP.NET',ipsb:'IP.SB',ipify:'IPIFY'};
/* 骨架：先把**所有行**渲染出来（标签 + 置灰的 "-"），值等探测回来再填。
   以前是整块替换成 spinner / 「检测中…」，所以每次重测卡片都要先空一下再出
   结果（切换节点时尤其明显）；现在行结构恒定，只有值在变。 */
function renderDetectSkeleton(){
  var box=$('net-detect');if(!box)return;
  var html='';
  Object.keys(ipLabels).forEach(function(key){
    html+='<div class="ip-cell pending"><span class="ip-name">'+ipLabels[key]+'</span><span class="ip-addr">-</span><span class="ip-region"></span></div>';
  });
  box.innerHTML=html;
}
/* 探测失败：保留行结构，只在末尾补一行灰色提示（不再整块替换）。 */
function appendDetectError(box,message){
  if(!box)return;
  var note=document.createElement('div');
  note.className='muted';
  note.style.gridColumn='1/-1';
  note.style.fontSize='11px';
  note.textContent=message||t('网络异常');
  box.appendChild(note);
}
function renderDetect(info){
  var box=$('net-detect');if(!box)return;
  var p=(info&&info.providers)||{};
  // 不再因为 providers 为空就整块显示「检测中…」：行必须一直在，
  // 没拿到的项保持置灰的 "-"。
  var html='';
  Object.keys(ipLabels).forEach(function(key){
    var it=p[key]||{};
    html+='<div class="ip-cell'+(it.ip?'':' pending')+'"><span class="ip-name">'+ipLabels[key]+'</span><span class="ip-addr">'+esc(it.ip||'-')+'</span><span class="ip-region">'+esc(it.region||'')+'</span></div>';
  });
  box.innerHTML=html;
}
/* 立即版：内网 IP/内存信息不等待慢探测（代理出口探测结果用缓存） */
async function loadSystemInfo(){
  try{
    var info=await getJSON('/api/network-info');
    sysSummary.lan=info.lan_ip||t('无网络');
    sysSummary.lan6=info.lan_ip6||'';
    renderSysSummary();
    var mem=$('mem-info');
    if(mem){
      var webMB=Number(info.memory_mb)||0,coreMB=Number(info.core_memory_mb)||0;
      var clientMB=webMB+coreMB;
      var usedMB=Number(info.sys_memory_used_mb)||0;
      var otherMB=Math.max(0,usedMB-clientMB);
      mem.innerHTML='<div><span style="font-weight:700">'+t('Web')+' '+fmtSize(info.memory_mb)+' · '+t('内核')+' '+fmtSize(info.core_memory_mb)+'</span>'+(info.sys_memory_total_mb?('<div class="muted" style="font-size:11px;margin-top:4px">'+t('客户端')+' ('+fmtSize(clientMB)+') / '+t('其他')+' '+fmtSize(otherMB)+' / '+t('共')+' '+fmtSize(info.sys_memory_total_mb)+'</div>'):'')+'</div>';
    }
    // 系统负载/CPU（复用资源页数据源，秒回）
    try{
      var r=await getJSON('/api/resources');
      if(r.load1!=null){sysSummary.load=r.load1+' / '+r.load5+' / '+r.load15;renderSysSummary()}
    }catch(_){}
  }catch(e){}
}
/* 慢探测：代理出口检测（刷新按钮/初始/切换节点后调用），不阻塞基础信息。
   silent（切换视图 / 60 秒后台自动重测）保留当前值，避免无谓闪烁；
   显式重测（切换节点/切换模式/点「检测」/首次加载）清成置灰的 "-"。 */
async function loadDetect(silent){
  var box=$('net-detect');
  if(box&&!silent)renderDetectSkeleton();
  try{
    var r=await getJSON('/api/network-detect');
    renderDetect(r);
  }catch(e){
    if(box&&!silent)appendDetectError(box,e.message);
  }
}
/* 访问检查：并行探测常用站点在代理出口的可用性/延迟（OpenClash 风格 2x2） */
var connLabels={baidu:'百度搜索','163music':'网易云音乐',github:'GitHub',youtube:'YouTube'};
function connLabel(key){
  if(key==='baidu')return t('百度搜索');
  if(key==='163music')return t('网易云音乐');
  return connLabels[key]||key;
}
async function loadConnectivity(silent){
  var box=$('conn-check');
  if(box&&!silent)renderConnectivitySkeleton();
  try{
    var r=await getJSON('/api/connectivity');
    renderConnectivity(r.connectivity||{});
  }catch(e){
    if(box&&!silent)appendDetectError(box,e.message);
  }
}
/* 骨架：与 renderDetectSkeleton 同理，行先出来，值后填。 */
function renderConnectivitySkeleton(){
  var box=$('conn-check');if(!box)return;
  var html='';
  Object.keys(connLabels).forEach(function(key){
    html+='<div class="conn-item pending"><span class="conn-name">'+connLabel(key)+'</span><span class="conn-status">-</span><span class="conn-lat">-</span></div>';
  });
  box.innerHTML=html;
}
function renderConnectivity(items){
  var box=$('conn-check');if(!box)return;
  var html='';
  Object.keys(connLabels).forEach(function(key){
    // 没有该项结果时保持置灰的 "-"，不要冒充「连接异常」。
    var it=items[key];
    var ok=!!it&&it.ok===true;
    html+='<div class="conn-item '+(it?(ok?'ok':'fail'):'pending')+'"><span class="conn-name">'+connLabel(key)+'</span><span class="conn-status">'+(it?(ok?t('连接正常'):t('连接异常')):'-')+'</span><span class="conn-lat">'+(ok?((it.latency_ms||'-')+'ms'):'-')+'</span></div>';
  });
  box.innerHTML=html;
}
/* 订阅流量（仪表盘卡片）：**只由面板直查驱动**，并与用户中心共用 renderQuota()。
   这块曾经有三个写入点 —— loadStatus / 每 1 秒的 loadTelemetry / 每 8 秒的
   loadLiveQuota —— 前两个读的是路由本地缓存的订阅快照，后一个直查面板，于是
   卡片在老数据与新数据之间每秒来回跳。现在只剩这一条路（30 秒一次，页面隐藏
   时暂停），且与用户中心同源同公式（已用 = u + d，显示为「已用 / 总量」）。 */
function renderQuota(){
  var box=$('dash-quota');if(!box)return;
  var u=portal.user||{},sub=portal.subscription||{};
  var total=Number(sub.transfer_enable||u.transfer_enable)||0;
  var used=(Number(sub.u)||0)+(Number(sub.d)||0);
  box.textContent=total>0?fmtPair(used,total):'-';
  var exp=Number(sub.expired_at||u.expired_at)||0;
  var reset=Number(sub.reset_day||u.reset_day)||0;
  $('dash-quota-sub').innerHTML=(exp?(t('到期 ')+dateText(exp*1000)):'')+(reset?(' · '+resetText(reset)):'');
  renderQuotaWarning(total,used,exp);
}
/* 到期/流量用尽警示条（对齐 FlClash 到期提醒口径：文案不带「商店」字样）：
   已过期/已用完 = 硬警示（红），即将到期(≤3天)/用量≥90% = 软提示。
   动态数字用 {days}/{pct} 占位，英文语序在 I18N_EN 里整句翻转。 */
function renderQuotaWarning(total,used,exp){
  var box=$('quota-warning');if(!box)return;
  var now=Math.floor(Date.now()/1000);
  var msgs=[];var hard=false;
  if(exp>0){
    if(exp<=now){msgs.push(t('您的订阅已过期，续费后即可继续使用。'));hard=true}
    else{
      var days=Math.ceil((exp-now)/86400);
      if(days<=3){msgs.push(t('订阅将于 {days} 天后到期，请及时续费。').replace('{days}',days));if(days<=1)hard=true}
    }
  }
  if(total>0){
    if(used>=total){msgs.push(t('您的流量已用完，续费后即可继续使用。'));hard=true}
    else{
      var pct=Math.min(100,Math.round(used/total*100));
      if(pct>=90)msgs.push(t('流量已使用 {pct}%，请关注剩余用量。').replace('{pct}',pct));
    }
  }
  if(!msgs.length){box.classList.add('hidden');box.innerHTML='';return}
  box.classList.remove('hidden');
  box.classList.toggle('warn',!hard);
  box.innerHTML='<span class="icon">'+(hard?'⛔':'ℹ️')+'</span><span>'+esc(msgs.join(' '))+'</span>';
}
async function loadLiveQuota(){
  if(!state.loggedIn)return;
  try{
    // 与用户中心同一个面板接口（PortalSubscription 就是 user-brief 的订阅部分），
    // 所以两边拿到的永远是同一份数据。
    var sub=await getJSON('/api/portal/subscription');
    if(sub)portal.subscription=sub;
    renderQuota();
  }catch(_){}
}

/* 可见性轮询：页面隐藏（切标签/最小化）时停表，恢复可见立刻补刷一次。面板上
   所有常驻定时器都走这里 —— 隐藏时既不打路由（省 CPU），也不打站点。
   实时流量明细（面板 → /user/getSubscribe）是其中唯一直查站点的，节奏与
   FlClash / FlClash-ios 用户中心一致：30 秒；否则多台设备同时开着面板，光这
   一个接口就能把站点的 API 限速打满。 */
function pollVisible(fn,ms){
  var timer=null,armed=false;
  function tick(){if(!document.hidden)fn()}
  function start(){armed=true;if(timer||document.hidden)return;tick();timer=setInterval(tick,ms)}
  function stop(){if(timer){clearInterval(timer);timer=null}}
  document.addEventListener('visibilitychange',function(){
    if(document.hidden){stop();return}
    if(!armed)return;                 // init 还没跑完，别抢跑
    start();                          // 恢复可见：立刻补刷一次并续跳
  });
  return {start:start,stop:stop};
}
var telemetryPoll=pollVisible(loadTelemetry,1000);     // 实时速度/连接（本地）
var systemInfoPoll=pollVisible(loadSystemInfo,5000);   // 系统与内存（本地）
var liveQuotaPoll=pollVisible(loadLiveQuota,30000);    // 实时流量明细（直查站点）

function showLogin(){setView('login');updateNavVisibility()}
function hideLogin(){var lv=$('view-login');if(lv.classList.contains('active'))setView('dashboard');syncLoginCard();updateNavVisibility()}
function syncLoginCard(){$('lg-submit').disabled=false}

async function loadGuestConfig(){
  try{
    // 站点配置来自远端，路由出网可能很慢：给 25s 超时并自动重试一次。
    var g=null;
    for(var attempt=0;attempt<2;attempt++){
      try{g=await getJSON('/api/guest-config',25000);break}
      catch(e){if(attempt===1)throw e;await new Promise(function(r){setTimeout(r,1500)})}
    }
    var hint=[];
    if(g.is_email_verify)hint.push(t('邮箱验证'));
    if(g.is_invite_force)hint.push(t('邀请码必填'));
    if(g.register_open===false)hint.push(t('注册已关闭'));
    $('login-guest-hint').textContent=hint.length?(t('注册规则：')+hint.join(t('、'))):'';
    $('login-guest-hint').classList.remove('error-text');
    if(g.register_open===false)$('lg-goto-register').classList.add('hidden');
    $('rg-min').textContent=g.password_min_length||8;
    var sel=$('rg-suffix');sel.innerHTML='';
    var suffixes=g.email_whitelist&&g.email_whitelist.length?g.email_whitelist:['qq.com','163.com','gmail.com','outlook.com','foxmail.com','icloud.com'];
    suffixes.forEach(function(s){var o=document.createElement('option');o.value=s;o.textContent=s;sel.appendChild(o)});
    if(g.email_whitelist&&g.email_whitelist.length){sel.value=g.email_whitelist[0]}
  }catch(e){$('login-guest-hint').textContent=t('无法读取站点配置：')+e.message;$('login-guest-hint').classList.add('error-text')}
}

async function doLogin(email,password){
  // 登录前的订阅时间戳作基准：登录后后台刷新完成（fetched_at 变化）才算成功
  var beforeSubAt=0;
  try{var s0=await getJSON('/api/status');beforeSubAt=Number(s0.subscription_at)||0}catch(_){}
  var data=await postJSON('/api/login',{email:email,password:password});
  CSRF=data.csrf_token;
  try{localStorage.setItem('router_csrf',CSRF)}catch(_){}
  notice(t('登录成功'));
  await loadStatus();
  setView('dashboard');
  // 重新加载此前未登录时失败的卡片（节点列表/网络检测/实时流量），并预热商店与用户中心
  loadGroups();loadSystemInfo();loadDetect();loadConnectivity();loadLiveQuota();
  loadPlans();loadUserBrief();
  // 订阅在登录后由后端后台拉取：常驻提示（复用更新订阅提示），成功/失败/超时后消失。
  // 24 小时内已抓取过同一账号的订阅时后端会直接复用（subscription_reused），
  // 登录不再重新下载，这里也就不该显示「正在拉取订阅」。
  if(!data.subscription_reused){
  noticeSticky('⏳ '+t('正在拉取订阅…'));
  (function(){
    var start=Date.now(),finished=false;
    var timer=setInterval(async function(){
      if(finished)return;
      var s=null;try{s=await getJSON('/api/status')}catch(_){}
      if(s&&s.subscription_refreshing){if(Date.now()-start>60000){finish('')}return}
      if(s){
        if(s.subscription_error){finish(t('订阅拉取失败：')+s.subscription_error);return}
        if(Number(s.subscription_at)&&Number(s.subscription_at)!==beforeSubAt){finish(t('订阅已刷新'));return}
      }
      if(Date.now()-start>30000){finish('')}
    },2000);
    function finish(msg){finished=true;clearInterval(timer);if(msg)notice(msg);else noticeSticky('')}
  })();
  }
  // 节点配置就绪前轮询刷新（最长 16 秒）
  (function(){var n=0;var timer=setInterval(function(){n++;if(lastGroups&&lastGroups.length){clearInterval(timer);return}if(n>=8){clearInterval(timer);return}loadGroups()},2000)})();
  // 订阅提醒（快到期/低流量/过期/耗尽）：等页面稳定后检查一次
  setTimeout(checkSubscriptionReminder,1500);
}

/* ============ groups / proxy ============ */
var lastGroups=[];
var delayMap={};
var curMode='split';
/* commonPortsOnly 默认 false（与后端 nil 状态的默认一致）：默认代理所有端口。 */
var commonPortsOnly=false;
var testProgress={};
var testBusy=false;
var expandedGroups={};
/* 延时显示压缩（与 FlClash displayDelay 一致）：远程配置阈值/缩减百分比 */
var LAT_THRESH=0,LAT_PCT=0;
function displayDelay(ms){
  if(ms<=0)return ms;
  if(LAT_THRESH>0&&ms<LAT_THRESH)return 0;
  if(LAT_PCT>0){var r=Math.round(ms*(100-LAT_PCT)/100);return r<0?0:r}
  return ms;
}
var BUILTIN_ALL={'GLOBAL':1,'DIRECT':1,'REJECT':1,'Proxy':1};
/* 如实显示当前选中项（含 DIRECT）：配置里写了 DIRECT 就显示，选与不选交给配置文件
 * （2026-10-10 确认）；只有“空 / REJECT”这类不可展示状态才回退到第一个真实节点 */
function groupNow(g){
  var now=String((g&&g.now)||'');
  if(now&&now!=='REJECT')return now;
  var first=(g&&g.all||[]).find(function(n){return !BUILTIN_ALL[n]&&String(n)!=='REJECT'});
  return first||now;
}
async function loadGroups(){
  try{
    var data=await getJSON('/api/groups');
    lastGroups=(data.groups||[]).filter(function(g){var n=String(g.name||'');if(n==='GLOBAL')return curMode==='global';return !BUILTIN_ALL[n]});
    renderNodeSummary();
    if(nodePickerDlg&&nodePickerDlg.open)renderNodePicker();
    loadGroups._r=0;
  }catch(e){
    // 核心/接口暂不可用时自动重试，避免一直停留在“正在加载”
    if((loadGroups._r=(loadGroups._r||0)+1)<3){setTimeout(loadGroups,2000);return}
    loadGroups._r=0;
    $('node-summary').innerHTML='<div class="empty">'+t('内核策略暂不可用')+'</div>';
  }
}
function modeTitle(mode){
  return mode==='simple'?t('简单模式'):mode==='global'?t('全局模式'):t('分流模式');
}
function nodeChipHTML(g,n){
  var d=delayMap[n];
  // 单块卡片两行：第一行选择节点，第二行（延迟）点击测速
  var dtxt=(d==null)?'<span class="delay">&nbsp;</span>':(d<0?'<span class="delay bad">×</span>':('<span class="delay">'+d+'ms</span>'));
  return '<div class="node-chip '+(n===groupNow(g)?'active':'')+'"><button class="node-line node-name" data-group="'+esc(g.name)+'" data-node="'+esc(n)+'">'+esc(n)+'</button><button class="node-line node-delay" data-test-group="'+esc(g.name)+'" data-test-node="'+esc(n)+'" title="'+t('测速')+'">'+dtxt+'</button></div>';
}
function renderNodeSummary(){
  var box=$('node-summary');if(!box)return;
  $('node-mode-title').textContent=modeTitle(curMode);
  var shown=lastGroups.filter(function(g){return g&&(g.all||[]).length});
  if(!shown.length){box.innerHTML='<div class="empty">'+t('暂无可选策略组')+'</div>';return}
  if(curMode==='global'){
    // 全局模式：所有流量走 GLOBAL selector，仅显示并切换该组
    var g=shown.find(function(x){return x.name==='GLOBAL'})||shown[0];
    box.innerHTML='<div class="ns-rows"><div class="ns-col"><div class="ns-name">'+esc(g?t('全局代理'):'')+'</div><div class="ns-node">'+esc((g?groupNow(g):'')||t('自动选择'))+'</div></div></div>';
    return;
  }
  if(curMode==='simple'){
    // 简单：只展示选中的节点（与 FlClash 节点卡一致）
    var rows=shown.map(function(g){return {name:g.name,node:groupNow(g)}});
    var node=rows.length?rows[0].node:'';
    box.innerHTML='<div class="ns-rows"><div class="ns-col"><div class="ns-name">'+esc(rows.length?rows[0].name:'')+'</div><div class="ns-node">'+esc(node||t('自动选择'))+'</div></div></div>';
    return;
  }
  // 分流：横排组名/节点（可横向滚动）
  box.innerHTML='<div class="ns-rows">'+shown.map(function(g){
    return '<div class="ns-col"><div class="ns-name">'+esc(g.name)+'</div><div class="ns-node">'+esc(groupNow(g))+'</div></div>';
  }).join('')+'</div>';
}
var nodePickerDlg=null;
function openNodePicker(){
  if(!lastGroups.length){loadGroups().then(function(){if(lastGroups.length)openNodePicker()});return}
  if(nodePickerDlg&&nodePickerDlg.open){nodePickerDlg.close()}
  // 仪表盘：点击切换节点 → 右侧滑入新页面（可返回/关闭）
  nodePickerDlg=openSlidePanel(t('切换节点'),'min(86vw,930px)');
  renderNodePicker();
}
function renderNodePicker(){
  if(!nodePickerDlg)return;
  var pickGroups=curMode==='global'?lastGroups.filter(function(g){return g.name==='GLOBAL'}):lastGroups;
  var single=pickGroups.length===1;
  var html=(pickGroups.length?pickGroups.map(function(g){
    /* 分组里配置了 DIRECT 就显示出来（2026-10-10 确认）；GLOBAL/Proxy/REJECT 仍不显示 */
    var nodeItems=(g.all||[]).filter(function(n){return String(n)==='DIRECT'||(!BUILTIN_ALL[n]&&String(n)!=='REJECT')});
    var nodes=nodeItems.map(function(n){return nodeChipHTML(g,n)}).join('');
    var gtitle=curMode==='global'&&g.name==='GLOBAL'?t('全局代理'):g.name;
    var tp=testProgress[g.name];
    var testBtnText=t('测试延时');
    if(tp&&tp.total){
      if(tp.done>=tp.total){testBtnText='✓ '+t('成功')+' '+tp.ok+' · ✗ '+t('失败')+' '+tp.fail;}
      else{testBtnText=t('测速中…')+' ('+tp.done+'/'+tp.total+')';}
    }
    // 展开状态持久化（expandedGroups）：测试/刷新重绘不丢失；重绘后事件目标同步
    var isExp=!!expandedGroups[g.name]||single;
    // 单分组：节点全显示（不折叠）；多分组：默认折叠，点「展开」显示
    var expandBtn=single?'':'<button class="quiet btn sm" data-expand="'+esc(g.name)+'">'+(isExp?t('收起'):t('展开'))+'</button>';
    return '<div class="node-picker-group"><div class="pg-title"><span style="flex:1">'+esc(gtitle)+' <span class="muted" style="font-weight:400">'+t(' · 当前：')+esc(groupNow(g)||'-')+'</span></span>'+expandBtn+'<button class="quiet btn sm" data-test-group="'+esc(g.name)+'">'+testBtnText+'</button></div><div class="node-list'+(isExp?' expanded':'')+'">'+nodes+'</div></div>';
  }).join(''):'<div class="empty">'+t('暂无可选策略组')+'</div>');
  nodePickerDlg.body.innerHTML=html;
  nodePickerDlg.querySelectorAll('.node-name[data-group]').forEach(function(b){
    b.onclick=async function(){
      try{
        await postJSON('/api/proxy',{group:b.dataset.group,proxy:b.dataset.node});
        notice(t('节点已切换'));
        await loadGroups();
        loadSystemInfo();
        loadDetect();
        loadConnectivity();
      }catch(e){notice(e.message)}
    };
  });
  nodePickerDlg.querySelectorAll('[data-test-group]').forEach(function(b){b.onclick=function(){testGroup(b)}});
  nodePickerDlg.querySelectorAll('[data-test-node]').forEach(function(b){b.onclick=function(){testNode(b.dataset.testGroup,b.dataset.testNode)}});
  nodePickerDlg.querySelectorAll('[data-expand]').forEach(function(b){
    b.onclick=function(){
      var gn=b.dataset.expand;
      expandedGroups[gn]=!expandedGroups[gn];
      if(nodePickerDlg&&nodePickerDlg.open)renderNodePicker();
    };
  });
}
async function testGroup(btn){
  if(testBusy)return;
  var gname=btn.dataset.testGroup;
  // 延测前强制刷新分组：模式刚切换/内核刚更新时组列表可能未同步
  // （FlClash 936b94c9：修复切换后首次测试全 timeout）
  try{await loadGroups()}catch(_){}
  var group=(lastGroups||[]).find(function(g){return g.name===gname});
  if(!group)return;
  // 去重 + 排除内置节点；并发限制（10，避免 200+ 节点同时打后端，
  // 同域连接排队导致未发请求被超时中止 → 全部显示失败）。
  var nodes=[];
  (group.all||[]).forEach(function(n){if(!BUILTIN_ALL[n]&&nodes.indexOf(n)<0)nodes.push(n)});
  testBusy=true;
  testProgress[gname]={done:0,total:nodes.length,ok:0,fail:0};
  function refresh(){
    renderNodeSummary();
    if(nodePickerDlg&&nodePickerDlg.open)renderNodePicker();
  }
  var CONC=10;
  var idx=0;
  var deadSession=false;
  async function worker(){
    while(idx<nodes.length){
      var n=nodes[idx++];
      try{var d=await postJSON('/api/delay',{name:n});delayMap[n]=displayDelay(Number(d.delay)||0);testProgress[gname].ok++}
      catch(err){delayMap[n]=-1;testProgress[gname].fail++;if(err&&err.message&&/登录已过期|session|请先登录|401|403/.test(err.message))deadSession=true}
      testProgress[gname].done++;
      refresh();
    }
  }
  try{
    refresh();
    await Promise.all(Array.from({length:Math.min(CONC,nodes.length)},function(){return worker()}));
  }catch(_){
    // 渲染/未知异常：由 finally 复位，避免“测试失效”
  }finally{
    testBusy=false;
    renderNodeSummary();
    if(nodePickerDlg&&nodePickerDlg.open)renderNodePicker();
    if(deadSession)loadStatus();
  }
}
/* 单个节点测速（与全部测速互斥，避免并发打后端） */
var singleTestBusy=false;
async function testNode(gname,name){
  if(testBusy||singleTestBusy)return;
  singleTestBusy=true;
  var deadSession=false;
  try{
    try{var d=await postJSON('/api/delay',{name:name});delayMap[name]=displayDelay(Number(d.delay)||0)}
    catch(err){delayMap[name]=-1;if(err&&err.message&&/登录已过期|session|请先登录|401|403/.test(err.message))deadSession=true}
  }finally{
    singleTestBusy=false;
    renderNodeSummary();
    if(nodePickerDlg&&nodePickerDlg.open)renderNodePicker();
    if(deadSession)loadStatus();
  }
}

/* ============ portal ============ */
var portal={};
/* 右侧滑入面板：标题栏（返回 ‹ / 关闭 ×）+ 内容，遮罩点击关闭。
   支持多级面板栈：› 打开新面板时压入当前；‹ 返回上一级；×/遮罩 关闭全部。
   返回对象兼容旧 dialog 用法（close/remove/open/querySelector 等）。 */
var _slideCurrent=null;
var _slideStack=[];
function openSlidePanel(title,widthCss,opts){
  opts=opts||{};
  if(_slideCurrent&&_slideCurrent.open){
    _slideCurrent.hide();
    _slideStack.push(_slideCurrent);
  }
  var mask=document.createElement('div');mask.className='slide-mask';
  var panel=document.createElement('div');panel.className='slide-panel';panel.style.width=widthCss||'min(480px,100vw)';
  panel.innerHTML='<div class="slide-head"><button class="slide-back" title="'+t('返回')+'">‹</button><div class="slide-title">'+esc(title||'')+'</div><button class="slide-close" title="'+t('关闭')+'">×</button></div><div class="slide-body"></div>';
  document.body.appendChild(mask);document.body.appendChild(panel);
  var body=panel.querySelector('.slide-body');
  var obj={
    open:true,panel:panel,body:body,
    title:function(x){panel.querySelector('.slide-title').textContent=x},
    querySelector:function(s){return body.querySelector(s)},
    querySelectorAll:function(s){return body.querySelectorAll(s)},
    addEventListener:function(t,f,o){panel.addEventListener(t,f,o)},
    getBoundingClientRect:function(){return panel.getBoundingClientRect()},
    showModal:function(){},
    hide:function(){obj.open=false;mask.style.display='none';panel.style.display='none'},
    show:function(){obj.open=true;mask.style.display='';panel.style.display='';requestAnimationFrame(function(){mask.classList.add('show');panel.classList.add('show')})},
    closeAll:function(){
      var chain=[obj].concat(_slideStack||[]);
      _slideStack=[];_slideCurrent=null;
      chain.forEach(function(x){x.__teardown()});
    },
    close:function(){obj.closeAll()},
    remove:function(){obj.closeAll()},
    back:function(){
      if(_slideStack.length){
        obj.__teardown();
        var prev=_slideStack.pop();
        prev.show();
        _slideCurrent=prev;
      }else{
        obj.closeAll();
      }
    },
    __teardown:function(){
      obj.open=false;
      mask.classList.add('hide');panel.classList.add('hide');
      setTimeout(function(){
        try{mask.remove();panel.remove()}catch(_){}
        if(!obj.__onCloseCalled){obj.__onCloseCalled=true;if(opts.onClose)opts.onClose()}
      },230);
    }
  };
  Object.defineProperty(obj,'innerHTML',{get:function(){return body.innerHTML},set:function(v){body.innerHTML=v}});
  mask.addEventListener('click',function(){obj.closeAll()});
  panel.querySelector('.slide-back').onclick=function(){
    if(_slideStack.length){
      obj.__teardown();
      var prev=_slideStack.pop();
      prev.show();
      _slideCurrent=prev;
    }else{
      obj.closeAll();
    }
  };
  panel.querySelector('.slide-close').onclick=function(){obj.closeAll()};
  requestAnimationFrame(function(){mask.classList.add('show');panel.classList.add('show')});
  _slideCurrent=obj;
  return obj;
}
/* 关闭所有滑出面板（根级入口打开前调用，避免面板栈累积） */
function closeAllSlides(){ if(_slideCurrent&&_slideCurrent.open)_slideCurrent.closeAll() }
/* Unified dialog chrome: an × close button in the top-right corner plus
   click-outside-to-close on every modal. dismiss (optional) replaces the
   default close+remove behaviour (used when a promise must settle). */
function addDialogX(dlg,dismiss){
  if(!dlg)return dlg;
  var body=dlg.querySelector('.dialog-body')||dlg;
  if(body&&!body.querySelector('.dialog-x')){
    var x=document.createElement('button');x.type='button';x.className='dialog-x';x.setAttribute('aria-label',t('关闭'));x.title=t('关闭');x.innerHTML='&times;';
    x.onclick=function(){dismiss?dismiss():closeDialogEl(dlg)};
    body.appendChild(x);
  }
  if(!dlg.__wxBound){
    dlg.__wxBound=1;
    // Chromium reports clicks on ::backdrop with target=HTML, so listen on
    // document and close when the click lands outside the dialog. Register
    // on the next tick so the very click that just opened the dialog (whose
    // propagation is still in flight) cannot close it immediately.
    setTimeout(function(){
      document.addEventListener('click',function(e){
        if(!dlg.open)return;
        // 打开瞬间的点击保护：静态预绑定弹窗（如 dev-dialog）由外部点击
        // （如连点品牌名）打开时，同一次点击会命中这里被误判为点外。
        if(dlg.__openedAt&&Date.now()-dlg.__openedAt<100)return;
        // 动态重渲染（如测速中按钮被替换）会使事件目标脱离文档；
        // 此时 contains 判断失真，忽略本次点击避免误关弹窗。
        if(e.target&&e.target.isConnected===false)return;
        // Close only when the click lands outside the dialog box (backdrop).
        // Target-based checks cannot distinguish backdrop clicks from clicks
        // on empty areas inside the dialog, so compare coordinates instead.
        var r=dlg.getBoundingClientRect();
        var outside=e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom;
        if(outside){dismiss?dismiss():closeDialogEl(dlg)}
      });
    },0);
  }
  return dlg;
}
function closeDialogEl(dlg){dlg.close();try{dlg.remove()}catch(_){}}
function baseDialog(title,bodyHTML,opts){
  var dlg=openSlidePanel(title,(opts&&opts.width)||'min(520px,100vw)',opts||{});
  dlg.body.innerHTML=bodyHTML||'';
  return dlg;
}
function showWallet(){
  var u=portal.user||{};
  var presets=[10,30,50,100,200];
  var html='<div class="facts"><div class="fact"><small>'+t('余额')+'</small><strong>¥ '+money(u.balance||0)+'</strong></div><div class="fact"><small>'+t('佣金余额')+'</small><strong>¥ '+money(u.commission_balance||0)+'</strong></div></div>'+
    '<div class="muted" style="font-size:12px;margin:12px 0 6px">'+t('充值金额')+'</div>'+
    '<div class="row" style="flex-wrap:wrap">'+presets.map(function(v){return '<span style="flex:none"><button class="btn sm secondary" data-amount="'+v+'">¥ '+v+'</button></span>'}).join('')+'</div>'+
    '<div class="row" style="align-items:center"><input id="wallet-custom" placeholder="'+t('自定义金额（元）')+'" style="flex:1"><span style="flex:none"><button class="btn" id="wallet-deposit">'+t('充值')+'</button></span></div>'+
    '<div class="row" style="margin-top:8px"><span style="flex:none"><button class="btn sm secondary" id="wallet-transfer">'+t('佣金划转至余额')+'</button></span><span style="flex:none"><button class="btn sm secondary" id="wallet-withdraw">'+t('提现')+'</button></span></div>'+
    '<div class="muted" style="font-size:12px;margin-top:8px">'+t('充值后请在支付方式页完成支付，余额将自动到账。')+'</div>';
  var dlg=baseDialog(t('我的钱包'),html);
  dlg.querySelectorAll('[data-amount]').forEach(function(b){b.onclick=function(){var i=dlg.querySelector('#wallet-custom');if(i)i.value=b.dataset.amount}});
  dlg.querySelector('#wallet-deposit').onclick=async function(){
    var i=dlg.querySelector('#wallet-custom');var v=Number(i.value);if(!(v>0)){notice(t('请输入充值金额'));return}
    try{
      var trade=await action('create_deposit',{deposit_amount:Math.round(v*100)});
      var tradeNo=(trade&&(trade.trade_no||trade))||'';
      if(!tradeNo)throw Error(t('未获取订单号'));
      dlg.close();
      await ensureShop();
      payOrderDialog(tradeNo,null).then(function(){loadUserBrief()}).catch(function(e){notice(e.message)});
    }catch(e){notice(e.message)}
  };
  var tr=dlg.querySelector('#wallet-transfer');
  if(tr)tr.onclick=function(){
    var i=dlg.querySelector('#wallet-custom');var v=Number(i.value);if(!(v>0)){notice(t('请输入转账金额'));return}
    action('transfer_commission',{transfer_amount:Math.round(v*100)}).then(function(){notice(t('佣金已划转'));loadUserBrief()}).catch(function(e){notice(e.message)});
  };
  var wd=dlg.querySelector('#wallet-withdraw');
  if(wd)wd.onclick=function(){
    var cfg=(portal.account_config||{});var methods=(cfg.withdraw_methods||[]);
    var d2=openSlidePanel(t('提现'),'min(420px,100vw)');
    d2.body.innerHTML='<label>'+t('提现金额（元）')+'</label><input id="wd-amount">'+
      '<label style="margin-top:10px">'+t('提现方式')+'</label><select id="wd-method">'+(methods.map(function(m){return '<option value="'+esc(String(m))+'">'+esc(String(m))+'</option>'}).join('')||'<option value="">'+t('未配置提现方式')+'</option>')+'</select>'+
      '<label style="margin-top:10px">'+t('收款账号')+'</label><input id="wd-account">'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="wd-cancel">'+t('取消')+'</button><button class="btn sm" id="wd-ok">'+t('申请提现')+'</button></div>';
    d2.querySelector('#wd-cancel').onclick=function(){d2.close()};
    d2.querySelector('#wd-ok').onclick=async function(){
      var amt=Number(d2.querySelector('#wd-amount').value);var m=d2.querySelector('#wd-method').value;var acc=d2.querySelector('#wd-account').value.trim();
      if(!(amt>0)){notice(t('请输入提现金额'));return}
      if(!acc){notice(t('请输入收款账号'));return}
      try{await action('withdraw_commission',{withdraw_amount:Math.round(amt*100),withdraw_method:m,withdraw_account:acc});d2.close();notice(t('提现申请已提交'))}catch(e){notice(e.message)}
    };
  };
}
function orderPeriodText(o){
  var p=String(o.period||'');
  var m={'month_price':'月付','quarter_price':'季付','half_year_price':'半年付','year_price':'年付','two_year_price':'两年付','three_year_price':'三年付','onetime_price':'一次性','reset_price':'流量重置包','deposit':'充值'};
  return m[p]||(p===''?t('套餐'):p);
}
function orderStatusText(s){
  return {'0':t('待支付'),'1':t('充值中'),'2':t('已取消'),'3':t('已完成'),'4':t('已退款')}[String(s)]||String(s);
}
function detailRow(label,value,opts){
  opts=opts||{};
  return '<div class="row" style="align-items:flex-start;padding:4px 0"><span style="width:72px;flex:none;font-size:13px;color:var(--muted)">'+label+'</span><span style="flex:1;font-size:13px;'+(opts.color||'')+'">'+value+'</span></div>';
}
function showOrderDetail(o){
  var tradeNo=String(o.trade_no||'');
  var status=Number(o.status)||0;
  function build(st){
    var planName=(o.plan&&typeof o.plan==='object')?(o.plan.name||''):(o.plan_name||'');
    var amount=((Number(o.total_amount)||0)/100);
    var amountText='¥ '+amount.toFixed(amount===Math.round(amount)?0:2);
    var html='<div style="font-size:18px;font-weight:600">'+esc(planName||t('套餐'))+'</div>'+
      '<div style="font-size:14px;font-weight:500;color:var(--secondary,#5d7268);margin-top:4px">'+esc(orderPeriodText(o))+'</div>'+
      '<div style="margin:10px 0 4px"></div>'+
      detailRow(t('状态'),'<span style="color:'+(st===3?'var(--accent)':'var(--muted)')+'">'+esc(orderStatusText(st))+'</span>')+
      detailRow(t('金额'),'<span style="color:var(--accent);font-weight:600">'+amountText+'</span>')+
      detailRow(t('订单号'),'<span class="mono">'+esc(tradeNo)+'</span>')+
      detailRow(t('下单时间'),orderTimeText(o.created_at))+
      '<div style="margin-top:18px;display:flex;flex-direction:column;gap:10px">'+
      (st===0?
        '<button class="btn" id="od-pay" style="width:100%;min-height:44px;border-radius:23px">'+t('确认支付')+'</button>'+
        '<button class="btn secondary" id="od-cancel" style="width:100%;min-height:44px;border-radius:23px;color:var(--danger,#f66);border:1px solid var(--danger,#f66)">'+t('取消订单')+'</button>'
        :'<button class="btn" id="od-close" style="width:100%;min-height:44px;border-radius:23px">'+t('关闭')+'</button>')+
      '</div>';
    return html;
  }
  function bindContent(d,st){
    d.querySelectorAll('#od-close').forEach(function(x){x.onclick=function(){d.close()}});
    if(st===0){
      var pay=d.querySelector('#od-pay');if(pay)pay.onclick=function(){d.close();payOrderDialog(tradeNo,null).then(function(){ensureShop(true).then(function(){loadUserBrief();showOrders()})}).catch(function(e){notice(e.message)})};
      var cn=d.querySelector('#od-cancel');if(cn)cn.onclick=function(){d.close();cancelOrderFlow(tradeNo)};
    }
  }
  // 立即显示（不等接口），状态异步刷新后重建（与 FlClash orderCheck 行为一致但不阻塞）
  var dlg=openSlidePanel(t('订单详情'),'min(480px,100vw)');
  dlg.body.innerHTML=build(status);
  bindContent(dlg,status);
  if(tradeNo){
    setTimeout(function(){
      postJSON('/api/portal/order-status',{trade_no:tradeNo}).then(function(s){
        var ns=Number(s.status)||status;
        if(ns!==status&&dlg.open){status=ns;o.status=ns;dlg.body.innerHTML=build(ns);bindContent(dlg,ns)}
      }).catch(function(){});
    },0);
  }
}
function cancelOrderFlow(tradeNo){
  noticeDialog(t('取消订单'),[t('仅在尚未支付时取消。支付回调可能晚到，是否继续？')],t('确定'),t('取消')).then(function(ok){
    if(!ok)return;
    action('cancel_order',{trade_no:tradeNo}).then(function(){notice(t('订单已取消'));ensureShop(true).then(function(){loadUserBrief();showOrders()})}).catch(function(e){notice(e.message)});
  });
}
var ordersSnapshot=[];
async function loadPortalSection(name){
  var d=await getJSON('/api/portal/section?name='+encodeURIComponent(name));
  portal[name]=d&&d[name];
  return d&&d[name];
}
function renderOrdersInto(dlg,rows){
  ordersSnapshot=rows||[];
  var list=ordersSnapshot;
  dlg.body.classList.add('fill');
  dlg.body.innerHTML='<div class="list-full">'+(list.length?list.map(function(o){
    var st=Number(o.status)||0;
    var planName=(o.plan&&typeof o.plan==='object')?(o.plan.name||''):(o.plan_name||'');
    var ok=st===3;
    return '<div class="device" data-order="'+esc(o.trade_no||'')+'" style="border:1px solid var(--border);border-radius:12px;padding:12px 14px;margin-bottom:10px;display:block;cursor:pointer">'+
      '<div class="row" style="align-items:center"><strong style="font-size:15px;flex:none">'+esc(planName||t('套餐'))+'</strong><span style="flex:1"></span><strong style="color:var(--accent);font-size:14px;flex:none;text-align:right">¥ '+money(o.total_amount||0)+'</strong></div>'+
      '<div class="muted" style="font-size:12px;margin-top:4px">'+esc(orderPeriodText(o))+'</div>'+
      '<div class="muted" style="font-size:12px;margin-top:6px">'+t('订单号：')+esc(o.trade_no||'--')+'</div>'+
      '<div class="muted" style="font-size:12px;margin-top:2px">'+t('下单时间：')+orderTimeText(o.created_at)+'</div>'+
      '<div class="row" style="align-items:center;margin-top:8px"><span style="font-size:12px;flex:none;'+(ok?'color:var(--accent)':'color:var(--muted)')+'">'+esc(orderStatusText(st))+'</span><span style="flex:1"></span><span class="muted" style="flex:none">›</span></div>'+
    '</div>';
  }).join(''):'<div class="empty">'+t('暂无订单')+'</div>')+'</div>';
  dlg.querySelectorAll('[data-order]').forEach(function(c){
    c.onclick=function(){var no=c.dataset.order;var row=ordersSnapshot.find(function(x){return String(x.trade_no)===no});if(row)showOrderDetail(row)};
  });
}
async function showOrders(){
  // 订单记录：立即开面板 + 只拉订单单接口（FlClash SiteApi.orders 等价，最快）
  var dlg=openSlidePanel(t('订单记录'),'min(560px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  try{
    var rows=await loadPortalSection('orders');
    if(dlg.open)renderOrdersInto(dlg, Array.isArray(rows)?rows:[]);
  }catch(e){if(dlg.open)dlg.body.innerHTML='<div class="empty">'+esc(e.message||t('加载失败'))+'</div>'}
}
function inviteYuan(v){var yuan=(Number(v)||0)/100;return yuan===Math.round(yuan)?yuan.toFixed(0):yuan.toFixed(2)}
async function refreshInvite(){
  var inviteErr=null,detailsErr=null;
  try{var d=await getJSON('/api/portal/invite');if(d&&d.invite)portal.invite=d.invite}catch(e){inviteErr=e}
  try{var d2=await getJSON('/api/invite-details');portal.inviteDetails=Array.isArray(d2)?d2:((d2&&d2.details)||[])}catch(e){detailsErr=e;portal.inviteDetails=[]}
  if(inviteErr&&!portal.invite)throw inviteErr;
  if(detailsErr)throw detailsErr;
}
async function showInvite(){
  var dlg=openSlidePanel(t('邀请管理'),'min(560px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  // 与 FlClash InviteView._load 一致：先拉 invite + details 再渲染（失败可见）
  try{
    await refreshInvite();
    if(dlg.open)renderInvite(dlg);
  }catch(e){
    if(dlg.open){
      dlg.body.innerHTML='<div class="empty">'+esc(e.message||t('加载失败'))+'</div>'+
        '<div class="dialog-actions"><button class="btn sm" id="inv-retry">'+t('重试')+'</button></div>';
      var rb=dlg.querySelector('#inv-retry');
      if(rb)rb.onclick=function(){dlg.close();showInvite()};
    }
  }
}
function renderInvite(dlg){
  var inv=portal.invite||{};
  var stat=inv.stat||[];
  var codes=inv.codes||[];
  var details=portal.inviteDetails||[];
  var reg=Number(stat[0])||0,comm=Number(stat[1])||0,pending=Number(stat[2])||0,rate=Number(stat[3])||0,balance=Number(stat[4])||0;
  dlg.body.innerHTML=
    '<div style="background:var(--surface2);border-radius:14px;padding:18px">'+
      '<div style="font-size:16px;font-weight:600">'+t('邀请好友赚佣金')+'</div>'+
      '<div style="display:flex;flex-wrap:wrap;gap:10px;margin-top:12px">'+[
        [t('已注册用户'),String(reg)],[t('有效佣金'),'¥ '+inviteYuan(comm)],[t('确认中的佣金'),'¥ '+inviteYuan(pending)],[t('佣金比例'),rate+'%'],[t('可用佣金'),'¥ '+inviteYuan(balance)]
      ].map(function(x){return '<div style="flex:1;min-width:76px"><div class="muted" style="font-size:11px">'+x[0]+'</div><div style="font-size:14px;font-weight:700;margin-top:4px">'+x[1]+'</div></div>'}).join('')+'</div></div>'+
    '<div class="row" style="align-items:center;margin:16px 0 8px"><span style="font-size:14px;font-weight:600">'+t('我的邀请码')+'</span><span style="flex:1"></span><button class="btn sm secondary" id="inv-new">+ '+t('生成')+'</button></div>'+
    (codes.length?codes.map(function(c){return '<div class="device" style="margin-bottom:8px"><span class="mono" style="font-size:14px">'+esc(c.code||'--')+'</span><span style="display:flex;align-items:center;gap:4px"><button class="quiet btn sm" data-inv-copy="'+esc(c.code||'')+'" title="'+t('复制')+'">⧉</button><button class="quiet btn sm" data-inv-del="'+esc(c.code||'')+'" style="color:var(--danger,#f66)" title="'+t('删除')+'">🗑</button></span></div>'}).join(''):'<div class="empty">'+t('暂无邀请码')+'</div>')+
    '<div style="font-size:14px;font-weight:600;margin:16px 0 8px">'+t('邀请记录')+'</div>'+
    (details.length?details.map(function(d){return '<div class="row" style="padding:10px 2px;font-size:13px;align-items:center;border-bottom:0.5px solid var(--border)"><span style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">'+esc(d.email||d.trade_no||'--')+'</span><span style="font-size:12px;font-weight:600;color:var(--accent);flex:none">'+t('佣金')+' ¥ '+inviteYuan(d.get_amount)+'</span><span style="flex:none;width:14px"></span><span class="muted" style="font-size:12px;flex:none">'+orderTimeText(d.created_at)+'</span></div>'}).join(''):'<div class="empty">'+t('暂无邀请记录')+'</div>');
  dlg.querySelectorAll('[data-inv-copy]').forEach(function(b){b.onclick=function(){copyText(b.dataset.invCopy).then(function(){notice(t('已复制'))}).catch(function(e){notice(e.message||t('复制失败'))})}});
  dlg.querySelectorAll('[data-inv-del]').forEach(function(b){b.onclick=async function(){
    try{await action('delete_invite',{invite_code:b.dataset.invDel});notice(t('邀请码已删除'));await refreshInvite();renderInvite(dlg)}catch(e){notice(e.message)}
  }});
  var nb=dlg.querySelector('#inv-new');
  if(nb)nb.onclick=async function(){
    try{await action('create_invite',{});notice(t('邀请码已生成'));await refreshInvite();renderInvite(dlg)}catch(e){notice(e.message)}
  };
}
/* 子视图页面：把内嵌功能卡移入右侧滑入面板展示（保留事件绑定），关闭后归还；
   先打开面板，再按需拉取轻量 section（单接口，不再全量 loadPortal）。
   onClose 归还时若卡片已被新面板接管（slide-body 中）则不再移动，避免旧面板
   延迟回调把新面板的卡片抢回隐藏容器。 */
async function openSubView(cardId,title){
  var card=document.getElementById(cardId);if(!card)return;
  var host=document.getElementById('user-subviews');
  var dlg=openSlidePanel(title||'',(cardId==='unlock-card'?'100vw':'min(560px,100vw)'),{onClose:function(){
    try{
      // 仅当卡片仍属于本面板时才归还；若已被新面板接管则不动（避免旧面板延迟回调抢卡）
      if(card.parentElement===dlg.body&&host)host.appendChild(card);
    }catch(_){}
  }});
  dlg.body.classList.add('fill');
  dlg.body.appendChild(card);
  var secs={ 'devices-card':['devices'], 'tickets-card':['tickets'], 'traffic-card':['traffic','checkins'] }[cardId];
  if(secs){
    var refresh=function(){
      if(secs[0]==='devices')renderDevices();
      else if(secs[0]==='tickets')renderTickets();
      else renderTraffic();
    };
    if(!portal[secs[0]]){
      Promise.all(secs.map(function(sn){return loadPortalSection(sn)})).then(refresh).catch(function(e){notice(e.message)});
    }else{
      refresh();
    }
  }
  if(cardId==='unlock-card'&&!(unlockState.servers&&unlockState.servers.length)){loadUnlock()}
}
/* 工单内容最小长度：后端 /user/info 下发 ticket_min_length（默认 30） */
function ticketMinLen(){var n=Number(portal.user&&portal.user.ticket_min_length);return (n>=1&&n<=1000)?n:30}
/* 新建工单：右侧滑出面板（与 FlClash _NewTicketSheet 一致：填写+图片+提交） */
function newTicketPanel(){  var d=openSlidePanel(t('新建工单'),'min(520px,100vw)');
  d.body.innerHTML='<label>'+t('新工单主题')+'</label><input id="nt-subject" autocomplete="off">'+
    '<label style="margin-top:10px">'+t('优先级')+'</label><select id="nt-level"><option value="0">'+t('低')+'</option><option value="1">'+t('中')+'</option><option value="2">'+t('高')+'</option></select>'+
    '<label style="margin-top:10px">'+t('内容')+'</label><textarea id="nt-message" rows="4"></textarea>'+
    '<div class="row" style="align-items:center;margin-top:8px"><span style="flex:none"><button class="btn sm secondary" id="nt-image">'+t('上传图片')+'</button></span><span class="muted" style="font-size:12px">'+t('支持 JPG/PNG/GIF/WebP/BMP，将以内联图片插入（最多 5MB）')+'</span></div>'+
    '<input type="file" id="nt-file" accept="image/*" style="display:none">'+
    '<div class="dialog-actions"><button class="quiet btn sm" id="nt-cancel">'+t('取消')+'</button><button class="btn sm" id="nt-submit">'+t('提交工单')+'</button></div>';
  // 移动端键盘适配：输入框聚焦后滚动到可视区，避免被输入法遮挡（FlClash 4281a428）
  var ntMsg=d.querySelector('#nt-message');
  ntMsg.addEventListener('focus',function(){setTimeout(function(){try{ntMsg.scrollIntoView({block:'center'})}catch(_){}},280)});
  d.querySelector('#nt-cancel').onclick=function(){d.close()};
  d.querySelector('#nt-image').onclick=function(){d.querySelector('#nt-file').click()};
  d.querySelector('#nt-file').onchange=async function(){
    var f=d.querySelector('#nt-file');
    if(!f.files||!f.files.length)return;
    var url=await uploadTicketImage(f);
    if(url){var ta=d.querySelector('#nt-message');ta.value=(ta.value?ta.value.trim()+'\n':'')+'!['+t('图片')+']('+url+')'}
    f.value='';
  };
  d.querySelector('#nt-submit').onclick=async function(){
    var subj=d.querySelector('#nt-subject').value.trim();var msg=d.querySelector('#nt-message').value;
    if(!subj){notice(t('请输入工单主题'));return}
    if(msg.trim().length<ticketMinLen()){notice(t('工单内容至少')+' '+ticketMinLen()+' '+t('个字符'));return}
    try{
      await action('create_ticket',{subject:subj,level:Number(d.querySelector('#nt-level').value),message:msg});
      d.close();notice(t('工单已提交'));
      portal.tickets=null;
      await loadPortal();
    }catch(e){notice(e.message)}
  };
}
/* 运气签到：对话框输入流量大小（与 FlClash _LuckyCheckinDialog 一致） */
function luckyCheckinDialog(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('运气签到')+'</h2>'+
      '<div class="muted" style="font-size:13px;margin-bottom:10px">'+t('输入要获得的流量大小（如 100MB / 2GB）')+'</div>'+
      '<input id="lucky-input" placeholder="100MB" autocomplete="off">'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="lucky-cancel">'+t('取消')+'</button><button class="btn sm" id="lucky-ok">'+t('开始')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    var input=d.querySelector('#lucky-input');setTimeout(function(){try{input.focus()}catch(_){}},50);
    d.querySelector('#lucky-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(null)};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(null)});
    d.querySelector('#lucky-ok').onclick=function(){
      var v=input.value.trim();
      if(!v){input.focus();return}
      d.close();try{d.remove()}catch(_){};resolve(v);
    };
  });
}
/* ============ 账户安全（与 FlClash _AccountSecuritySheet 一致）============ */
function securityDialog(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('账户安全')+'</h2>'+
      '<button class="sec-item" data-sec="password"><span class="sec-icon">🔒</span><span><strong>'+t('修改密码')+'</strong><div class="muted" style="font-size:12px">'+t('修改登录密码')+'</div></span><span class="sec-chev">›</span></button>'+
      '<button class="sec-item" data-sec="email"><span class="sec-icon">✉️</span><span><strong>'+t('更换邮箱')+'</strong><div class="muted" style="font-size:12px">'+t('更换绑定邮箱（需邮箱验证码）')+'</div></span><span class="sec-chev">›</span></button>'+
      '<button class="sec-item" data-sec="reset"><span class="sec-icon">🛡️</span><span><strong>'+t('重置安全密码')+'</strong><div class="muted" style="font-size:12px">'+t('重置 UUID/Token 和密码，并退出所有会话')+'</div></span><span class="sec-chev">›</span></button>'+
      '<div class="dialog-actions"><button class="btn sm secondary" id="sec-close">'+t('关闭')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    d.querySelector('#sec-close').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(null)};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(null)});
    d.querySelectorAll('.sec-item').forEach(function(b){b.onclick=function(){d.close();try{d.remove()}catch(_){};resolve(b.dataset.sec)}});
  });
}
function changePasswordDialog(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('修改密码')+'</h2>'+
      '<label>'+t('当前密码')+'</label><input id="cp-old" type="password" autocomplete="off">'+
      '<label style="margin-top:10px">'+t('新密码（至少 8 位）')+'</label><input id="cp-new" type="password" autocomplete="off">'+
      '<label style="margin-top:10px">'+t('确认密码')+'</label><input id="cp-confirm" type="password" autocomplete="off">'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="cp-cancel">'+t('取消')+'</button><button class="btn sm" id="cp-ok">'+t('保存')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(false)});
    d.querySelector('#cp-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(false)};
    d.querySelector('#cp-ok').onclick=async function(){
      var o=d.querySelector('#cp-old').value,n=d.querySelector('#cp-new').value,c=d.querySelector('#cp-confirm').value;
      if(n.length<8){notice(t('密码长度不足'));return}
      if(n!==c){notice(t('两次输入的密码不一致'));return}
      try{
        await action('change_password',{old_password:o,new_password:n});
        d.close();try{d.remove()}catch(_){};
        notice(t('密码修改成功，请重新登录'));resolve(true);
      }catch(e){notice(e.message)}
    };
  });
}
function changeEmailDialog(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('更换邮箱')+'</h2>'+
      '<label>'+t('新邮箱')+'</label><input id="ce-email" autocomplete="off">'+
      '<div class="row" style="align-items:center;margin-top:10px"><div style="flex:1"><label>'+t('邮箱验证码')+'</label><input id="ce-code" autocomplete="off"></div><div style="flex:none;padding-top:18px"><button class="btn sm secondary" id="ce-send">'+t('发送验证码')+'</button></div></div>'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="ce-cancel">'+t('取消')+'</button><button class="btn sm" id="ce-ok">'+t('保存')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(false)});
    d.querySelector('#ce-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(false)};
    d.querySelector('#ce-send').onclick=async function(){
      var em=d.querySelector('#ce-email').value.trim();
      if(!em||em.indexOf('@')<0){notice(t('请输入正确的邮箱'));return}
      try{await action('send_email_verify',{new_email:em});notice(t('验证码已发送'))}catch(e){notice(e.message)}
    };
    d.querySelector('#ce-ok').onclick=async function(){
      var em=d.querySelector('#ce-email').value.trim(),code=d.querySelector('#ce-code').value.trim();
      if(!em||!code){notice(t('请输入邮箱和验证码'));return}
      try{
        await action('change_email',{new_email:em,email_code:code});
        d.close();try{d.remove()}catch(_){};
        notice(t('邮箱已更新'));resolve(true);
      }catch(e){notice(e.message)}
    };
  });
}
function resetSecurityDialog(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('重置安全密码')+'</h2>'+
      '<div class="warn-box">'+t('重置安全将同时重置 UUID/Token 和登录密码，并退出所有已登录会话。请设置新密码。')+'</div>'+
      '<label>'+t('新密码（至少 8 位）')+'</label><input id="rs-new" type="password" autocomplete="off">'+
      '<label style="margin-top:10px">'+t('确认密码')+'</label><input id="rs-confirm" type="password" autocomplete="off">'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="rs-cancel">'+t('取消')+'</button><button class="btn sm" id="rs-ok">'+t('确认重置')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(false)});
    d.querySelector('#rs-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(false)};
    d.querySelector('#rs-ok').onclick=async function(){
      var n=d.querySelector('#rs-new').value,c=d.querySelector('#rs-confirm').value;
      if(n.length<8){notice(t('密码长度不足'));return}
      if(n!==c){notice(t('两次输入的密码不一致'));return}
      try{
        await action('reset_security',{new_password:n,confirmation:'RESET'});
        d.close();try{d.remove()}catch(_){};
        notice(t('安全密码已重置，请重新登录'));resolve(true);
      }catch(e){notice(e.message)}
    };
  });
}
async function openSecurityFlow(){
  var key=await securityDialog();
  if(key==='password')await changePasswordDialog();
  else if(key==='email')await changeEmailDialog();
  else if(key==='reset')await resetSecurityDialog();
}
/* 打开官网：优先一次性自动登录 URL（EZ 用户中心 verify 自动登录）；
   未登录或失败则回退直接打开官网地址（与 FlClash officialWebsite 一致） */
async function openWebsite(){
  try{
    var u='';
    try{var q=await postJSON('/api/quick-login',{redirect:'dashboard'});u=q&&q.url||''}catch(_){}
    if(!u){var g=await getJSON('/api/guest-config');u=g&&(g.app_url||'')}
    if(u){try{window.open(u,'_blank')}catch(_){}}
    else{notice(t('未配置官网地址'))}
  }catch(e){notice(e.message)}
}
/* 加入群组：1:1 复刻 FlClash _openJoinGroup —— 已绑定→解绑；未绑定→
   三步说明 + 绑定指令复制 + 获取邮箱验证码 + 绑定机器人/加入群组按钮 */
async function openJoinGroup(){
  // FlClash 打开时实时拉取机器人/群组配置（getBotInfo + commConfig），
  // 避免尚未加载用户中心时把 botName 误判为空而提示“还未绑定”。
  try{
    var tg=await getJSON('/api/portal/telegram');
    if(tg&&tg.telegram)portal.telegram=tg.telegram;
    if(tg&&tg.account_config)portal.account_config=tg.account_config;
  }catch(_){}
  if(!portal.user||!portal.user.email||portal.user.telegram_id==null){try{await loadUserBrief()}catch(_){}}
  var u=portal.user||{};
  var tgId=Number(u.telegram_id)||0;
  if(tgId>0){
    noticeDialog(t('已绑定 Telegram'),[t('当前账号已绑定到 Telegram（ID：')+tgId+t('）。是否解绑？')],t('解绑'),t('取消')).then(async function(ok){
      if(!ok)return;
      try{await action('telegram_unbind',{});notice(t('解绑成功'));await loadUserBrief()}catch(e){notice(e.message)}
    });
    return;
  }
  var bot=(portal.telegram||{})||{};
  var cfg=(portal.account_config||{})||{};
  var botName=String(bot.username||'');
  var groupLink=String(cfg.telegram_discuss_link||'');
  var email=String(u.email||'');
  var bindCmd=botName?('/bind '+(email||'<邮箱>')+' <验证码>'):'';
  var html='';
  html+='<div style="font-size:13px;line-height:1.7;white-space:pre-line">'+esc(botName?('1. 点击下方「绑定机器人」在 Telegram 中打开 @'+botName+'\n2. 点击「获取邮箱验证码」，然后发送：\n   /bind 你的邮箱 验证码\n   （验证码 5 分钟内有效）\n3. 绑定后即可加入下方群组并与机器人互动'):('Telegram 还未绑定。请先关注/私信机器人完成绑定，然后加入群组。'))+'</div>';
  if(bindCmd){
    html+='<div class="row" style="align-items:center;margin:12px 0 0"><span style="flex:1;background:var(--input-bg);border:1px solid var(--border);border-radius:8px;padding:8px 10px"><code style="font-size:12px;font-family:ui-monospace,Menlo,Consolas,monospace;word-break:break-all">'+esc(bindCmd)+'</code></span><span style="flex:none"><button class="icon-btn" data-copy="'+esc(bindCmd)+'" title="'+t('复制绑定命令')+'"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></span></div>';
    html+='<div style="margin-top:8px"><button class="btn sm secondary" id="tg-verify">'+t('获取邮箱验证码')+'</button></div>';
  }
  if(botName||groupLink){
    html+='<div class="row" style="margin-top:12px">'+
      (botName?'<span style="flex:1"><button class="btn sm secondary" style="width:100%" data-open="https://t.me/'+esc(botName)+'">'+t('绑定机器人 @')+esc(botName)+'</button></span>':'')+
      (groupLink?'<span style="flex:1"><button class="btn" style="width:100%" data-open="'+esc(groupLink)+'">'+t('加入群组')+'</button></span>':'')+
    '</div>';
  }
  var dlg=baseDialog(t('加入 Telegram 群组'),html||'<div class="empty">'+t('未配置群组链接')+'</div>');
  dlg.querySelectorAll('[data-copy]').forEach(function(b){b.onclick=function(){copyText(b.dataset.copy).then(function(){notice(t('绑定命令已复制'))}).catch(function(e){notice(e.message||t('复制失败'))})}});
  dlg.querySelectorAll('[data-open]').forEach(function(b){b.onclick=function(){try{window.open(b.dataset.open,'_blank')}catch(_){}}});
  var v=dlg.querySelector('#tg-verify');
  if(v)v.onclick=async function(){
    try{await action('telegram_bind_verify',{});notice(t('验证码已发送至邮箱，5 分钟内有效'))}catch(e){notice(e.message)}
  };
}
/* 工具箱：FlClash ToolsView 1:1（设置/其他 分组；日志/验证 仅验证模式显示） */
function toolItem(icon,label,sub,id){
  return '<button class="tool-item" id="'+id+'"><span class="tool-ico">'+icon+'</span><span class="tool-txt"><span class="tool-name">'+label+'</span>'+(sub?'<span class="tool-sub">'+sub+'</span>':'')+'</span><span class="tool-arrow">›</span></button>';
}
function openToolbox(){
  var langNow=currentLang()==='en'?'English':'中文';
  var dlg=openSlidePanel(t('工具箱'),'min(480px,100vw)');
  var html=
    '<div class="tool-group-title">'+t('设置')+'</div>'+
    toolItem('🌐',t('语言'),langNow,'tool-lang')+
    toolItem('🎨',t('主题设置'),t('颜色与明暗外观'),'tool-theme')+
    toolItem('✏️',t('基本配置'),t('订阅与分流配置'),'tool-config')+
    toolItem('🛠️',t('高级配置'),t('内核、网络与检测'),'tool-advanced')+
    toolItem('⚙️',t('应用设置'),t('代理、提醒与偏好'),'tool-app')+
    toolItem('📱',t('设备管理'),t('局域网设备黑白名单'),'tool-devices')+
    toolItem('🧠',t('进阶设置'),t('内存限制与 Geo 数据'),'tool-tuning')+
    toolItem('🛡️',t('安全设置'),t('严格模式与二次验证'),'tool-security')+
    '<div class="tool-group-title" style="margin-top:16px">'+t('其他')+'</div>'+
    toolItem('🔄',t('检查更新'),t('检查新版本'),'tool-update')+
    toolItem('ℹ️',t('关于'),t('版本与账户信息'),'tool-about')+
    (devEnabled?toolItem('💻',t('日志'),'','tool-logs'):'')+
    (devEnabled?toolItem('🧩',t('验证'),t('验证工具与密码'),'tool-dev'):'');
  dlg.body.innerHTML=html;
  dlg.querySelector('#tool-lang').onclick=function(){openLangPicker()};
  dlg.querySelector('#tool-theme').onclick=function(){openThemePanel()};
  dlg.querySelector('#tool-config').onclick=function(){openConfigPanel()};
  dlg.querySelector('#tool-advanced').onclick=function(){openAdvancedPanel()};
  dlg.querySelector('#tool-app').onclick=function(){openAppSettings()};
  dlg.querySelector('#tool-devices').onclick=function(){openDevicePanel()};
  dlg.querySelector('#tool-tuning').onclick=function(){openTuningPanel()};
  dlg.querySelector('#tool-security').onclick=function(){openSecurityPanel()};
  dlg.querySelector('#tool-update').onclick=function(){dlg.closeAll();openCheckUpdate()};
  dlg.querySelector('#tool-about').onclick=function(){openAboutPanel()};
  if(devEnabled){
    dlg.querySelector('#tool-logs').onclick=function(){dlg.closeAll();setView('logs')};
    dlg.querySelector('#tool-dev').onclick=function(){dlg.closeAll();setView('tools')};
  }
}
/* 进阶设置：内存限制（web/内核 GOMEMLIMIT）与 Geo 数据大小选择。
   ShellCrash 风格：小存储设备可选精简 geo（<1MB）。全部无需验证模式。 */
async function openTuningPanel(){
  var dlg=openSlidePanel(t('进阶设置'),'min(480px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  var geoMode='lite';
  try{var g=await getJSON('/api/geo-mode');geoMode=g.mode||'lite'}catch(_){}
  var mem={};
  try{mem=await getJSON('/api/mem-settings')}catch(_){}
  var html='';
  /* 重启内核按钮放**最上面**：改内存/Geo 都需要它生效，放底部用户经常找不到 */
  html+='<button class="btn secondary" id="tuning-restart-core" style="width:100%">'+t('重启内核生效')+'</button>'+
    '<div class="muted" id="tuning-restart-status" style="margin-top:8px;margin-bottom:18px;font-size:12px"></div>';
  /* --- 内核内存天花板（决定内建治理各层配额，下方实时联动显示） --- */
  html+='<div class="tool-group-title">'+t('内核内存天花板')+'</div>'+
    '<div class="muted" style="font-size:12px;line-height:1.6;margin-bottom:8px">'+t('内核会按这台设备的实际空闲内存自动推导各层配额。这里可以在自动推导之上再放宽上限（配置高的设备可调大，配置低的建议保持自动）。')+'</div>'+
    '<div class="mode-seg wrap" id="mem-ceiling-seg">'+
    '<button data-mb="0">'+t('自动')+'</button>'+
    '<button data-mb="128">'+t('128MB')+'</button>'+
    '<button data-mb="256">'+t('256MB')+'</button>'+
    '<button data-mb="512">'+t('512MB')+'</button>'+
    '<button data-mb="1024">'+t('1024MB')+'</button>'+
    '<button data-mb="custom">'+t('自定义')+'</button>'+
    '</div>'+
    '<div id="mem-ceiling-custom" style="display:none;margin-top:8px">'+
    '<input id="mem-core-mb" type="number" min="32" max="1024" step="16" placeholder="'+t('自定义上限 (32~1024 MB)')+'" value="'+(mem.core_mem_limit_mb||'')+'">'+
    '</div>'+
    '<div class="muted" id="mem-ceiling-note" style="margin-top:6px;font-size:12px"></div>'+
    '<div class="muted" id="mem-preview" style="margin-top:8px;font-size:12px;line-height:1.75"></div>';
  /* --- 内存限制（高级）：每一项都写清作用，不让人靠猜 --- */
  html+='<div class="tool-group-title" style="margin-top:16px">'+t('内存限制（高级）')+'</div>'+
    '<div class="muted" style="font-size:12px;line-height:1.6;margin-bottom:4px">'+t('下面三项直接控制两个进程的 Go 运行时内存行为；不填 = 全用默认值，多数用户无需改动。')+'</div>'+
    '<div class="mem-field"><label>'+t('web 堆上限 (MB)')+'</label>'+
    '<input id="mem-web-mb" type="number" min="16" max="512" step="16" placeholder="'+t('默认 32')+'" value="'+(mem.web_mem_limit_mb||'')+'">'+
    '<div class="muted mem-help">'+t('Web 管理界面进程（lfrouterd）的 Go 堆软上限。设太小 → 界面响应变慢、GC 频繁；设太大 → 会挤占本可留给内核的内存。')+'</div></div>'+
    '<div class="mem-field"><label>'+t('web GOGC (%)')+'</label>'+
    '<input id="mem-web-gogc" type="number" min="20" max="300" step="10" placeholder="'+t('默认 50')+'" value="'+(mem.web_gogc||'')+'">'+
    '<div class="muted mem-help">'+t('Web 进程的 GC 触发频率：数值越小越省内存、越费 CPU；越大越省 CPU、但内存涨得快。')+'</div></div>'+
    '<div class="mem-field"><label>'+t('内核 GOGC (%)')+'</label>'+
    '<input id="mem-core-gogc" type="number" min="20" max="300" step="10" placeholder="'+t('默认 50')+'" value="'+(mem.core_gogc||'')+'">'+
    '<div class="muted mem-help">'+t('内核的 GC 触发频率：数值越小越省内存、越费 CPU。内存紧张的设备可试 30~40。')+'</div></div>'+
    '<div style="margin-top:12px;display:flex;gap:8px;flex-wrap:wrap">'+
    '<button class="btn sm" id="mem-save">'+t('保存内存设置')+'</button>'+
    '<button class="btn sm secondary" id="mem-reset">'+t('恢复默认')+'</button>'+
    '</div>'+
    '<div class="muted" id="mem-status" style="margin-top:10px;font-size:12px"></div>';
  /* --- Geo 数据 --- */
  html+='<div class="tool-group-title" style="margin-top:16px">'+t('Geo 数据')+'</div>'+
    '<div class="muted" style="font-size:12px;line-height:1.6;margin-bottom:8px">'+t('精简版约 0.8MB（适合小存储设备），完整版约 13MB（全球 IP 库）。切换后需重启内核。')+'</div>'+
    '<div class="mode-seg" id="geo-mode-seg">'+
    '<button data-mode="full"'+(geoMode==='full'?' class="active"':'')+'>'+t('完整版')+'<small style="display:block;font-size:10px">~13MB</small></button>'+
    '<button data-mode="lite"'+(geoMode==='lite'?' class="active"':'')+'>'+t('精简版')+'<small style="display:block;font-size:10px">~0.8MB</small></button>'+
    '</div>'+
    '<div style="margin-top:10px"><button class="btn sm" id="geo-save">'+t('保存 Geo 设置')+'</button></div>'+
    '<div class="muted" id="geo-status" style="margin-top:10px;font-size:12px"></div>';
  dlg.body.innerHTML=html;
  /* 天花板档位 + 联动预览（预览值与实际下发共用内核同一套推导） */
  var fmtMB=function(v){v=Number(v||0);if(v<=0)return t('不限');return v>=1073741824?(v/1073741824).toFixed(1)+'GB':Math.round(v/1048576)+'MB'};
  var renderPreview=async function(ceilingMB){
    var box=dlg.querySelector('#mem-preview');
    var note=dlg.querySelector('#mem-ceiling-note');
    note.textContent=ceilingMB>0?t('已选择固定上限，内核仍需重启生效'):t('当前：全自动推导（推荐）');
    box.textContent=t('正在计算联动结果…');
    try{
      var p=await getJSON('/api/mem-preview'+(ceilingMB>0?('?ceiling_mb='+ceilingMB):''));
      var q=p.quotas||{};
      var budget=Number(q['go-limit']||0);
      /* 天花板只是"允许的上限"：实际预算还要取设备空闲内存的三分之一。
         设备内存不够时调大天花板不会生效，这里直接说清楚。 */
      var capped=ceilingMB>0&&budget<(ceilingMB<<20);
      box.innerHTML=
        '<div>'+t('设备内存：')+fmtMB(p['mem-avail'])+' / '+fmtMB(p['mem-total'])+t(' 可用')+'</div>'+
        '<div>'+t('Go 堆预算：')+fmtMB(budget)+(capped?('　'+t('（受设备空闲内存限制，上限未生效）')):'')+'</div>'+
        '<div>'+t('UDP 会话（NAT）：全局 ')+q['nat-sessions']+' · '+t('单设备 ')+q['nat-per-host']+'</div>'+
        '<div>'+t('隔离隧道会话：live ')+q['lfexp-live']+' · idle '+q['lfexp-idle']+' · '+t('流 ')+q['lfexp-streams']+'</div>'+
        '<div>'+t('TCP 连接：全局 ')+q['tcp-connections']+' · '+t('单设备 ')+q['tcp-per-host']+'</div>';
    }catch(e){box.textContent=t('联动预览不可用：')+(e&&e.message?e.message:e)}
  };
  var coreInput=dlg.querySelector('#mem-core-mb');
  var customWrap=dlg.querySelector('#mem-ceiling-custom');
  var seg=dlg.querySelector('#mem-ceiling-seg');
  /* customMode 必须是**独立的 UI 状态**，不能用"值是不是预设"反推：
     点"自定义"时会把空值填成 512（恰好是预设档）→ 推断出 custom=false
     → 输入框刚展开就被藏回去，表现为"点了没反应"。 */
  var customMode=false;
  var syncSeg=function(){
    var cur=parseInt(coreInput.value,10);if(isNaN(cur))cur=0;
    customWrap.style.display=customMode?'':'none';
    seg.querySelectorAll('button').forEach(function(b){
      if(b.dataset.mb==='custom'){b.classList.toggle('active',customMode);return}
      b.classList.toggle('active',!customMode&&parseInt(b.dataset.mb,10)===cur);
    });
  };
  seg.querySelectorAll('button').forEach(function(b){
    b.onclick=function(){
      if(b.dataset.mb==='custom'){
        customMode=true;
        if(!parseInt(coreInput.value,10))coreInput.value='512';
        syncSeg();
        coreInput.focus();
        renderPreview(parseInt(coreInput.value,10)||0);
        return;
      }
      customMode=false;
      var mb=parseInt(b.dataset.mb,10)||0;
      coreInput.value=mb>0?String(mb):'';
      syncSeg();renderPreview(mb);
    };
  });
  coreInput.onchange=function(){syncSeg();renderPreview(parseInt(coreInput.value,10)||0)};
  coreInput.oninput=function(){syncSeg();renderPreview(parseInt(coreInput.value,10)||0)};
  syncSeg();
  renderPreview(parseInt(coreInput.value,10)||0);
  /* 内存保存 */
  var cl=function(v,lo,hi){v=parseInt(v,10);if(isNaN(v))return 0;if(v<lo)return lo;if(v>hi)return hi;return v};
  dlg.querySelector('#mem-save').onclick=async function(){
    try{
      var body={web_mem_limit_mb:cl(dlg.querySelector('#mem-web-mb').value,16,512),web_gogc:cl(dlg.querySelector('#mem-web-gogc').value,20,300),core_mem_limit_mb:cl(dlg.querySelector('#mem-core-mb').value,32,1024),core_gogc:cl(dlg.querySelector('#mem-core-gogc').value,20,300)};
      var s=await postJSON('/api/mem-settings',body);
      dlg.querySelector('#mem-status').textContent=t('已保存；web 进程即时生效，内核需重启生效');
    }catch(e){dlg.querySelector('#mem-status').textContent=e.message}
  };
  dlg.querySelector('#mem-reset').onclick=function(){
    dlg.querySelector('#mem-web-mb').value='';dlg.querySelector('#mem-web-gogc').value='';dlg.querySelector('#mem-core-mb').value='';dlg.querySelector('#mem-core-gogc').value='';
    // 清空后回到"自动"，档位高亮与联动预览要同步刷新（否则自定义按钮会一直亮着）
    customMode=false;
    syncSeg();renderPreview(0);
    dlg.querySelector('#mem-status').textContent=t('已清空为默认值，点击保存后生效');
  };
  /* Geo 保存 */
  var pickedGeo=geoMode;
  dlg.querySelectorAll('#geo-mode-seg button').forEach(function(b){b.onclick=function(){pickedGeo=b.dataset.mode;dlg.querySelectorAll('#geo-mode-seg button').forEach(function(x){x.classList.toggle('active',x===b)})}});
  dlg.querySelector('#geo-save').onclick=async function(){
    try{
      var s=await postJSON('/api/geo-mode',{mode:pickedGeo});
      var modeName=pickedGeo==='lite'?t('精简版'):t('完整版');
      dlg.querySelector('#geo-status').textContent=t('已保存：')+modeName+'，'+t('点击下方按钮重启内核生效');
    }catch(e){dlg.querySelector('#geo-status').textContent=e.message}
  };
  /* 重启内核（内存/Geo 均需重启生效）—— 按钮已在面板顶部，这里只绑事件 */
  dlg.querySelector('#tuning-restart-core').onclick=async function(){
    if(!confirm(t('重启内核将短暂中断代理连接，确认？')))return;
    try{
      dlg.querySelector('#tuning-restart-status').textContent=t('内核重启中…');
      await postJSON('/api/dev/restart-core',{});
      dlg.querySelector('#tuning-restart-status').textContent=t('内核已重启，新设置生效');
      setTimeout(loadStatus,5000);
    }catch(e){dlg.querySelector('#tuning-restart-status').textContent=e.message}
  };
}
/* 语言选择（FlClash _LocaleItem 等价） */
function openLangPicker(){
  var cur=currentLang();
  var dlg=baseDialog(t('语言'),
    '<button class="tool-item" data-lang="zh"'+(cur==='zh'?' style="outline:2px solid var(--accent)"':'')+'><span class="tool-ico">🇨🇳</span><span class="tool-txt"><span class="tool-name">中文</span></span><span class="tool-arrow">'+(cur==='zh'?'✓':'')+'</span></button>'+
    '<button class="tool-item" data-lang="en"'+(cur==='en'?' style="outline:2px solid var(--accent)"':'')+'><span class="tool-ico">🇬🇧</span><span class="tool-txt"><span class="tool-name">English</span></span><span class="tool-arrow">'+(cur==='en'?'✓':'')+'</span></button>');
  dlg.querySelectorAll('[data-lang]').forEach(function(b){b.onclick=function(){try{localStorage.setItem('router_lang',b.dataset.lang)}catch(_){};applyI18n();dlg.back()}});
}
/* 主题设置（FlClash _ThemeItem 等价：颜色 + 明暗） */
function openThemePanel(){
  var names=Object.keys(ACCENTS);
  var sw=names.map(function(k){var a=ACCENTS[k];return '<button class="accent-swatch" data-accent="'+k+'" title="'+k+'" style="background:'+a.dark+'"></button>'}).join('');
  var dark=document.documentElement.getAttribute('data-theme')!=='light';
  var dlg=openSlidePanel(t('主题设置'),'min(480px,100vw)');
  dlg.body.innerHTML='<div class="muted" style="font-size:12px;margin-bottom:8px">'+t('主题颜色')+'</div><div class="accent-grid">'+sw+'</div>'+
    '<div class="row" style="margin-top:12px"><button class="btn sm secondary" id="th-mode">'+(dark?t('浅色模式'):t('深色模式'))+'</button></div>';
  dlg.querySelectorAll('.accent-swatch').forEach(function(b){
    b.onclick=function(){try{sessionStorage.setItem('router_accent',b.dataset.accent)}catch(_){};applyAccent();b.style.outline='2px solid #fff'};
  });
  dlg.querySelector('#th-mode').onclick=function(){toggleTheme();dlg.querySelector('#th-mode').textContent=(document.documentElement.getAttribute('data-theme')==='light'?t('浅色模式'):t('深色模式'))};
}
function planNameOf(pid){pid=Number(pid);var n='';(portal.plans||[]).forEach(function(p){if(Number(p.id)===pid)n=p.name||''});return n}
/* 基本配置（FlClash _ConfigItem 等价：订阅与分流配置摘要） */
async function openConfigPanel(){
  var dlg=openSlidePanel(t('基本配置'),'min(480px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  var u=portal.user||{},sub=portal.subscription||{};
  var modeLabel={simple:t('简单模式'),split:t('分流模式'),global:t('全局模式')}[curMode]||curMode||'-';
  var planName=planNameOf(u.plan_id||sub.plan_id);
  var total=Number(sub.transfer_enable||u.transfer_enable)||0;
  var used=(Number(sub.u||u.u)||0)+(Number(sub.d||u.d)||0);
  var remain=total>0?Math.max(0,(total-used)/1024/1024/1024):0;
  dlg.body.innerHTML=
    '<div class="tool-group-title">'+t('订阅')+'</div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('套餐')+'</span><span>'+esc(planName||'-')+'</span></div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('到期时间')+'</span><span>'+(sub.expired_at?dateText(sub.expired_at):(u.expired_at?dateText(u.expired_at):'--'))+'</span></div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('剩余流量')+'</span><span>'+(total>0?remain.toFixed(2)+' GB':'--')+'</span></div>'+
    '<div class="tool-group-title" style="margin-top:16px">'+t('分流')+'</div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('代理模式')+'</span><span>'+esc(modeLabel)+'</span></div>'+
    '<div class="row" style="margin-top:14px;gap:8px;flex-wrap:wrap"><button class="btn sm" id="cfg-node">'+t('管理节点')+'</button></div>';
  dlg.querySelector('#cfg-node').onclick=function(){openNodePicker()};
}
/* 高级配置（FlClash _AdvancedConfigItem 等价：内核、网络与检测） */
async function openAdvancedPanel(){
  var dlg=openSlidePanel(t('高级配置'),'min(480px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  var st=await loadStatus().catch(function(){return {}});
  var info={};
  try{info=await getJSON('/api/network-info')}catch(_){}
  // 内核版本只在验证模式下展示：普通用户看客户端版本就够了，不需要内核版本。
  dlg.body.innerHTML=
    (devEnabled?('<div class="tool-group-title">'+t('内核')+'</div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('内核版本')+'</span><span>'+(st.core_version?'v'+esc(st.core_version):'--')+'</span></div>'):'')+
    '<div class="tool-group-title" style="margin-top:'+(devEnabled?'16px':'0')+'">'+t('网络')+'</div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('内网 IP')+'</span><span class="mono">'+esc(info.lan_ip||'-')+'</span></div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('内存信息')+'</span><span>'+((info.memory_mb!=null)?info.memory_mb.toFixed(0)+' MB':'-')+'</span></div>'+
    '<div class="row" style="justify-content:space-between"><span class="muted">'+t('外网 IP')+'</span><span class="mono">'+esc(info.wan_ip?(info.country_code?countryEmoji(info.country_code)+' ':'')+maskWANIP(info.wan_ip):'-')+'</span></div>'+
    '<div class="row" style="margin-top:14px;gap:8px;flex-wrap:wrap"><button class="btn sm secondary" id="adv-detect">'+t('网络检测')+'</button><button class="btn sm secondary" id="adv-refresh">'+t('刷新')+'</button></div>';
  dlg.querySelector('#adv-detect').onclick=function(){dlg.close();try{dlg.remove()}catch(_){};setView('dashboard');loadSystemInfo();loadDetect();loadConnectivity()};
  dlg.querySelector('#adv-refresh').onclick=function(){dlg.close();try{dlg.remove()}catch(_){};openAdvancedPanel()};
}
/* 应用设置（FlClash _SettingItem 等价：代理、提醒与偏好） */
/* 安全设置：严格模式（敏感操作二次验证）。
   面向家庭局域网的可选加固：开启后一键更新、账户操作、退出登录、设备自测、
   重启内核等敏感端点在会话 + CSRF 之上还要求「管理验证密码」（服务端 10 分钟
   内免重复输入）。管理验证密码由使用者自己设置（与验证模式的密码无关），存哈希于
   设备本地；关闭严格模式本身也需要验证。 */
function openSecurityPanel(){
  var dlg=openSlidePanel(t('安全设置'),'min(480px,100vw)');
  dlg.body.innerHTML=
    '<div class="tool-group-title">'+t('管理面安全')+'</div>'+
    '<div class="row" style="align-items:center;justify-content:space-between"><span class="muted">'+t('严格模式（敏感操作二次验证）')+'</span><label class="switch"><input id="sec-strict" type="checkbox"><span class="track"></span></label></div>'+
    '<div class="mem-help">'+t('开启后，一键更新、账户操作（改密/删号/下单等）、退出登录、设备自测、重启内核都要求先输入管理验证密码；10 分钟内免重复输入。')+'</div>'+
    '<div class="mem-help">'+t('验证密码由你自己设置，只保存在这台设备上。适合局域网内有访客/不可信设备的环境；纯自用家庭网络可以不开。关闭严格模式本身也需要验证。')+'</div>'+
    '<div class="row" style="margin-top:12px;align-items:center;justify-content:space-between"><span class="muted">'+t('管理验证密码')+'</span><span><span class="muted" id="sec-verify-status" style="margin-right:8px"></span><button class="btn sm secondary" id="sec-verify-set">'+t('设置密码')+'</button></span></div>';
  var box=dlg.querySelector('#sec-strict');
  var setStatus=dlg.querySelector('#sec-verify-status');
  var setBtn=dlg.querySelector('#sec-verify-set');
  var hasPassword=false;
  var refresh=async function(){
    try{
      var r=await getJSON('/api/strict-mode');
      box.checked=!!r.enabled;
      hasPassword=!!r.has_password;
      setStatus.textContent=hasPassword?t('已设置'):t('未设置');
      setBtn.textContent=hasPassword?t('修改密码'):t('设置密码');
    }catch(e){notice(e.message)}
  };
  refresh();
  setBtn.onclick=async function(){
    var password=await promptNewVerifyPassword(hasPassword);
    if(password==null)return;
    try{
      await postJSON('/api/admin/password',hasPassword?{password:password.value,old_password:password.old}:{password:password.value});
      notice(t('管理验证密码已保存'));
      await refresh();
    }catch(e){notice(e.message)}
  };
  box.onchange=async function(){
    var target=box.checked;
    if(target){
      if(!hasPassword){
        var created=await promptNewVerifyPassword(false);
        if(created==null){box.checked=false;return}
        try{
          await postJSON('/api/admin/password',{password:created.value});
          notice(t('管理验证密码已保存'));
          hasPassword=true;setStatus.textContent=t('已设置');setBtn.textContent=t('修改密码');
        }catch(e){box.checked=false;notice(e.message);return}
      }
      /* 用户取舍提示：把收益、成本、前置条件一次讲清，确认后才下发。 */
      var ok=await noticeDialog(t('开启严格模式？'),[
        t('开启后，更新、账户操作、退出登录等敏感操作需要输入管理验证密码二次验证。'),
        t('适合局域网内有访客或不可信设备的环境；日常使用会多一次密码输入。')
      ],t('开启'),t('取消'));
      if(!ok){box.checked=false;return}
    }
    try{
      var r=await postJSON('/api/strict-mode',{enabled:target});
      box.checked=!!r.enabled;
      notice(box.checked?t('严格模式已开启'):t('严格模式已关闭'));
    }catch(e){box.checked=!target;notice(e.message)}
  };
}
/* 新建/修改管理验证密码：新建只填一次；修改需先输当前密码。 */
function promptNewVerifyPassword(hasOld){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    var html='<div class="dialog-body"><h2>'+esc(t(hasOld?'修改管理验证密码':'设置管理验证密码'))+'</h2>';
    if(hasOld)html+='<label>'+esc(t('当前密码'))+'</label><input id="vp-old" type="password" autocomplete="off">';
    html+='<label>'+esc(t('新密码（至少 6 位）'))+'</label><input id="vp-new" type="password" autocomplete="new-password">';
    html+='<div class="dialog-actions"><button class="quiet btn sm" id="vp-cancel">'+esc(t('取消'))+'</button><button class="btn sm" id="vp-ok">'+esc(t('保存'))+'</button></div></div>';
    d.innerHTML=html;document.body.appendChild(d);d.showModal();
    var isNew=d.querySelector('#vp-new'),isOld=d.querySelector('#vp-old');
    try{(isOld||isNew).focus()}catch(_){}
    function done(value){d.close();try{d.remove()}catch(_){};resolve(value)}
    d.querySelector('#vp-ok').onclick=function(){
      var value=isNew.value;
      if(!value||value.length<6){notice(t('密码至少 6 位'));return}
      done(hasOld?{value:value,old:isOld.value}:{value:value});
    };
    d.querySelector('#vp-cancel').onclick=function(){done(null)};
    addDialogX(d,function(){done(null)});
  });
}
function openAppSettings(){  var dlg=openSlidePanel(t('应用设置'),'min(480px,100vw)');
  var modes=[['simple',t('简单模式')],['split',t('分流模式')],['global',t('全局模式')]];
  var proxyOn=!!(document.getElementById('proxy-toggle')&&document.getElementById('proxy-toggle').checked);
  dlg.body.innerHTML=
    '<div class="tool-group-title">'+t('代理')+'</div>'+
    '<div class="mode-seg" id="app-mode-seg">'+modes.map(function(m){return '<button data-mode="'+m[0]+'"'+(curMode===m[0]?' class="active"':'')+'>'+m[1]+'</button>'}).join('')+'</div>'+
    '<div class="row" style="margin-top:10px;align-items:center;justify-content:space-between"><span class="muted">'+t('开启代理')+'</span><label class="switch"><input id="app-proxy" type="checkbox"'+(proxyOn?' checked':'')+'><span class="track"></span></label></div>'+
    '<div class="row" style="margin-top:12px;align-items:center;justify-content:space-between"><span class="muted">'+t('切换节点关闭旧连接')+'</span><label class="switch"><input id="app-close-stale" type="checkbox"><span class="track"></span></label></div>'+
    '<div class="mem-help">'+t('切换节点后立即断开该策略组已建立的连接，让新节点马上生效；其它分组与直连不受影响。')+'</div>'+
    '<div class="row" style="margin-top:12px;align-items:center;justify-content:space-between"><span class="muted">'+t('会话共享')+'</span><label class="switch"><input id="app-share" type="checkbox"><span class="track"></span></label></div>'+
    '<div class="mem-help" id="app-share-help">'+t('让一个内核会话同时承载多条连接，减少向节点新建 TCP 会话的数量。关闭后每条连接独占一个会话。只对之后建立的连接生效，可随时切回；内存压力升高时内核会自动上调。')+'</div>'+
    '<div class="row" style="margin-top:12px;align-items:center;justify-content:space-between"><span class="muted">'+t('只代理常用端口（P2P 保护）')+'</span><label class="switch"><input id="app-common-ports" type="checkbox"><span class="track"></span></label></div>'+
    '<div class="mem-help" id="app-common-ports-help">'+t('可选限制，默认关闭：只让 22/80/443/8080/8443 等常用端口走代理，其它端口（含 P2P、游戏语音）直连。正常上网的端口也可能很杂，所以不建议开启；P2P 的保护已由「设备管理」里的 UDP 并发阈值与内核资源上限负责。')+'</div>'+
    '<div class="tool-group-title" style="margin-top:16px">'+t('局域网域名')+'</div>'+
    '<button class="tool-item" id="app-local-hosts"><span class="tool-ico">🌐</span><span class="tool-txt"><span class="tool-name">'+t('域名解析')+'</span><span class="tool-desc">'+t('把域名指向局域网 IP，设备配公共 DNS 也生效')+'</span></span><span class="tool-arrow">›</span></button>'+
    '<div class="tool-group-title" style="margin-top:16px">'+t('提醒')+'</div>'+
    '<button class="tool-item" id="app-reminders"><span class="tool-ico">🔔</span><span class="tool-txt"><span class="tool-name">'+t('提醒设置')+'</span></span><span class="tool-arrow">›</span></button>';
  dlg.querySelectorAll('#app-mode-seg button').forEach(function(b){b.onclick=async function(){try{await postJSON('/api/mode',{mode:b.dataset.mode});curMode=b.dataset.mode;dlg.querySelectorAll('#app-mode-seg button').forEach(function(x){x.classList.toggle('active',x===b)});notice(t('模式已应用'));await loadGroups()}catch(e){notice(e.message)}}});
  dlg.querySelector('#app-proxy').onchange=async function(){try{await postJSON('/api/proxy-enabled',{enabled:dlg.querySelector('#app-proxy').checked});notice(dlg.querySelector('#app-proxy').checked?t('代理已开启'):t('代理已关闭'))}catch(e){notice(e.message);dlg.querySelector('#app-proxy').checked=!dlg.querySelector('#app-proxy').checked}};
  var staleBox=dlg.querySelector('#app-close-stale');
  getJSON('/api/close-stale-on-switch').then(function(r){staleBox.checked=!!r.enabled}).catch(function(){});
  staleBox.onchange=async function(){
    try{
      var r=await postJSON('/api/close-stale-on-switch',{enabled:staleBox.checked});
      staleBox.checked=!!r.enabled;
      notice(staleBox.checked?t('切换节点时将关闭该组旧连接'):t('切换节点时保留旧连接'));
    }catch(e){staleBox.checked=!staleBox.checked;notice(e.message)}
  };
  dlg.querySelector('#app-reminders').onclick=function(){openSubView('settings-card',t('提醒设置'))};
  dlg.querySelector('#app-local-hosts').onclick=function(){openLocalHostsPanel()};
  /* 会话共享：一个内核会话承载多条连接。POST 只带 limit（内核缺省字段 = 保持
     原值），所以开/关都不会把「长上传保护阈值」顺手重置掉。 */
  var shareBox=dlg.querySelector('#app-share');
  var shareHelp=dlg.querySelector('#app-share-help');
  getJSON('/api/session-share').then(function(r){
    shareBox.checked=!!r.enabled;
    if(r.limit>0){shareHelp.textContent=t('当前每会话最多 ')+r.limit+t(' 条连接')}
  }).catch(function(){});
  shareBox.onchange=async function(){
    try{
      var r=await postJSON('/api/session-share',{limit:shareBox.checked?2:0});
      shareBox.checked=!!r.enabled;
      notice(shareBox.checked?t('已开启会话共享'):t('已关闭会话共享'));
    }catch(e){shareBox.checked=!shareBox.checked;notice(e.message)}
  };
  /* 只代理常用端口（P2P 保护）：默认开启。关闭后所有端口都进内核，
     大量 P2P 连接会耗尽路由器内存，表现为设备上网超时、刷新才恢复。 */
  var cpBox=dlg.querySelector('#app-common-ports');
  cpBox.checked=commonPortsOnly;
  cpBox.onchange=async function(){
    /* POST 返回的是 /api/status 同构的状态快照（不含本开关字段），
       所以回退值用「用户刚选的值」，否则界面会把开关弹回旧状态。 */
    var want=cpBox.checked;
    try{
      var r=await postJSON('/api/common-ports-only',{enabled:want});
      commonPortsOnly=(r&&r.common_ports_only!==undefined)?!!r.common_ports_only:want;
      cpBox.checked=commonPortsOnly;
      notice(commonPortsOnly?t('已开启：只代理常用端口'):t('已关闭：所有端口都走代理'));
    }catch(e){cpBox.checked=!cpBox.checked;notice(e.message)}
  };
}
/* 局域网域名解析：把「域名 → 局域网 IP」写进内核顶层 hosts。局域网设备的
   DNS 查询会被防火墙透明重定向到内核 DNS（udp/tcp 53 → 7874），所以客户端
   即使配置的是公共 DNS，也会拿到这里的本地地址；加密 DNS（DoT/853）不经过
   劫持，DoH 可用「阻断 DoH」开关兜底。 */
function openLocalHostsPanel(){
  var dlg=openSlidePanel(t('局域网域名解析'),'min(480px,100vw)');
  dlg.body.innerHTML=
    '<div class="mem-help">'+t('每行一条，格式：域名 IP（示例：router.lan 192.168.1.1）。保存后立即生效，无需重启内核。')+'</div>'+
    '<textarea id="lh-text" rows="10" spellcheck="false" style="width:100%;margin-top:8px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:13px"></textarea>'+
    '<div class="mem-help">'+t('支持精确域名或 *.域名 通配；删除对应行即取消该条。')+'</div>'+
    '<div class="dialog-actions"><button class="btn sm" id="lh-save">'+t('保存')+'</button></div>';
  var ta=dlg.querySelector('#lh-text');
  getJSON('/api/local-hosts').then(function(r){
    var map=(r&&r.hosts)||{},lines=[];
    Object.keys(map).sort().forEach(function(d){lines.push(d+' '+map[d])});
    ta.value=lines.join('\n');
  }).catch(function(e){notice(e.message)});
  dlg.querySelector('#lh-save').onclick=async function(){
    var hosts={},bad='';
    String(ta.value||'').split('\n').forEach(function(line){
      line=line.trim();
      if(!line||line.charAt(0)==='#')return;
      var m=line.split(/\s+/);
      if(m.length!==2){bad=line;return}
      hosts[m[0].toLowerCase()]=m[1];
    });
    if(bad){notice(t('格式不对（需要「域名 IP」）：')+bad);return}
    try{
      var r=await postJSON('/api/local-hosts',{hosts:hosts});
      notice(t('域名解析已保存')+'（'+Object.keys((r&&r.hosts)||{}).length+'）');
      dlg.close();
    }catch(e){notice(e.message)}
  };
}
/* 设备管理：局域网设备白/黑名单（IP 与 MAC 同时生效）+ P2P 保护阈值。
   选「走代理」会把设备的 IP 与 MAC 都写进白名单 —— MAC 条目对 IPv6 也生效，
   而 IP 条目只能覆盖它自己那个地址族。 */
var CHIP_STYLE='display:inline-flex;align-items:center;gap:6px;background:rgba(127,127,127,.16);border-radius:10px;padding:2px 8px;font-size:12px';
var INPUT_STYLE='flex:1;padding:6px 8px;border-radius:8px;border:1px solid rgba(127,127,127,.4);background:transparent;color:inherit';
function openDevicePanel(){
  var dlg=openSlidePanel(t('设备管理'),'min(520px,100vw)');
  var data={clients:[],allow:[],block:[],allow_active:false,p2p_threshold:0,default_threshold:120};
  function chips(list,kind){
    if(!list||!list.length)return '<span class="muted">'+t('暂无')+'</span>';
    return list.map(function(x){return '<span style="'+CHIP_STYLE+'">'+esc(x)+'<b data-kind="'+kind+'" data-entry="'+esc(x)+'" style="cursor:pointer;font-weight:400">×</b></span>'}).join(' ');
  }
  function paint(){
    var rows=(data.clients||[]).map(function(c){
      var current=c.state==='allow'?'allow':(c.state==='block'?'block':'default');
      return '<div class="row" style="align-items:center;justify-content:space-between;gap:8px;padding:6px 0">'+
        '<div><div>'+esc(c.ip)+'</div><div class="muted" style="font-size:12px">'+esc(c.mac)+(c.iface?' · '+esc(c.iface):'')+'</div></div>'+
        '<select data-ip="'+esc(c.ip)+'" data-mac="'+esc(c.mac)+'">'+
        '<option value="default"'+(current==='default'?' selected':'')+'>'+t('默认')+'</option>'+
        '<option value="allow"'+(current==='allow'?' selected':'')+'>'+t('走代理')+'</option>'+
        '<option value="block"'+(current==='block'?' selected':'')+'>'+t('不代理')+'</option>'+
        '</select></div>';
    }).join('');
    dlg.body.innerHTML=
      '<div class="mem-help">'+t('白名单非空时，只有名单内的设备走代理；名单为空时所有设备走代理，名单内的设备则直连。选「走代理」会同时写入设备的 IP 与 MAC，MAC 条目对 IPv6 也生效。')+'</div>'+
      '<div class="row" style="margin-top:10px;justify-content:space-between"><span class="muted">'+t('当前模式')+'</span><span>'+(data.allow_active?t('白名单模式（仅名单内代理）'):t('黑名单模式（全部代理）'))+'</span></div>'+
      '<div class="tool-group-title" style="margin-top:14px">'+t('局域网设备')+'</div>'+
      (rows||'<div class="empty">'+t('未发现设备（设备需近期有网络活动）')+'</div>')+
      '<div class="tool-group-title" style="margin-top:14px">'+t('名单条目')+'</div>'+
      '<div class="row" style="gap:6px;flex-wrap:wrap;align-items:center"><span class="muted">'+t('白名单')+'</span>'+chips(data.allow,'allow')+'</div>'+
      '<div class="row" style="gap:6px;flex-wrap:wrap;align-items:center;margin-top:6px"><span class="muted">'+t('黑名单')+'</span>'+chips(data.block,'block')+'</div>'+
      '<div class="row" style="margin-top:10px;gap:6px"><input id="dev-input" placeholder="'+t('IP、网段或 MAC')+'" style="'+INPUT_STYLE+'"><button class="btn sm secondary" id="dev-add-allow">'+t('加白名单')+'</button><button class="btn sm secondary" id="dev-add-block">'+t('加黑名单')+'</button></div>'+
      '<div class="tool-group-title" style="margin-top:16px">'+t('P2P 保护')+'</div>'+
      '<div class="row" style="align-items:center;justify-content:space-between"><span class="muted">'+t('单设备 UDP 并发阈值')+'</span><span><input id="dev-p2p" type="number" min="0" max="3000" step="10" value="'+data.p2p_threshold+'" style="width:90px;'+INPUT_STYLE+'"><button class="btn sm" id="dev-p2p-save" style="margin-left:6px">'+t('保存')+'</button></span></div>'+
      '<div class="mem-help">'+t('某台设备的 UDP 并发超过该值就判定为 P2P/下载类：它的 UDP 直连、不进内核，P2P 停下 10 分钟后自动恢复代理。实测普通设备只有个位数并发，默认 120；填 0 关闭该保护。')+'</div>';
    dlg.body.querySelectorAll('select[data-ip]').forEach(function(sel){sel.onchange=function(){applyDevice(sel.dataset.ip,sel.dataset.mac,sel.value)}});
    dlg.body.querySelectorAll('b[data-entry]').forEach(function(btn){btn.onclick=function(){removeEntry(btn.dataset.kind,btn.dataset.entry)}});
    var input=dlg.body.querySelector('#dev-input');
    dlg.body.querySelector('#dev-add-allow').onclick=function(){addEntry('allow',input.value)};
    dlg.body.querySelector('#dev-add-block').onclick=function(){addEntry('block',input.value)};
    dlg.body.querySelector('#dev-p2p-save').onclick=function(){saveThreshold(dlg.body.querySelector('#dev-p2p').value)};
  }
  function without(keys,list){return list.filter(function(x){return keys.indexOf(x)<0})}
  function applyDevice(ip,mac,choice){
    /* IP 与 MAC 一起写入：MAC 让该设备的 IPv6 流量也被名单覆盖。 */
    var keys=[ip,mac].filter(Boolean);
    var allow=without(keys,data.allow), block=without(keys,data.block);
    if(choice==='allow')keys.forEach(function(k){allow.push(k)});
    if(choice==='block')keys.forEach(function(k){block.push(k)});
    save(allow,block,choice==='allow'?t('已设为走代理'):(choice==='block'?t('已设为不代理'):t('已恢复默认')));
  }
  function addEntry(kind,value){
    var entry=String(value||'').trim().toLowerCase();
    if(!entry){notice(t('请输入 IP、网段或 MAC'));return}
    var allow=data.allow.slice(), block=data.block.slice();
    if(kind==='allow'){ if(allow.indexOf(entry)<0)allow.push(entry); block=without([entry],block) }
    else { if(block.indexOf(entry)<0)block.push(entry); allow=without([entry],allow) }
    save(allow,block,t('已添加'));
  }
  function removeEntry(kind,entry){
    var allow=data.allow.slice(), block=data.block.slice();
    if(kind==='allow'){allow=without([entry],allow)}else{block=without([entry],block)}
    save(allow,block,t('已删除'));
  }
  async function saveThreshold(value){
    var num=parseInt(value,10);
    if(isNaN(num)){notice(t('请输入数字'));return}
    try{
      var r=await postJSON('/api/p2p-threshold',{threshold:num});
      data.p2p_threshold=typeof r.threshold==='number'?r.threshold:num;
      var box=dlg.body.querySelector('#dev-p2p');
      if(box)box.value=data.p2p_threshold;
      notice(t('已保存'));
    }catch(e){notice(e.message)}
  }
  async function save(allow,block,message){
    try{
      var r=await postJSON('/api/client-policy',{allow:allow,block:block});
      data.allow=r.allow||[]; data.block=r.block||[];
      notice(message);
      await load();
    }catch(e){notice(e.message);await load()}
  }
  async function load(){
    try{ data=await getJSON('/api/clients') }catch(e){ dlg.body.innerHTML='<div class="empty">'+t('加载失败')+'</div>'; return }
    paint();
  }
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  load();
}
/* 关于（FlClash _InfoItem 等价：版本与账户信息） */
function openAboutPanel(){
  var u=portal.user||{};
  var dlg=openSlidePanel(t('关于'),'min(480px,100vw)');
  dlg.body.innerHTML='<div class="empty">'+t('加载中…')+'</div>';
  loadStatus().then(function(st){
    dlg.body.innerHTML=
      '<div style="text-align:center;margin-bottom:10px"><div style="font-size:16px;font-weight:700">Router</div><div class="muted" style="font-size:12px">'+(st.version?'v'+esc(st.version):'')+'</div></div>'+
      '<div class="row" style="justify-content:space-between"><span class="muted">'+t('账户')+'</span><span>'+esc(u.email||'-')+'</span></div>'+
      '<div class="row" style="justify-content:space-between"><span class="muted">'+t('套餐')+'</span><span>'+esc(planNameOf(u.plan_id)||'-')+'</span></div>'+
      '<div class="row" style="justify-content:space-between"><span class="muted">'+t('到期时间')+'</span><span>'+(u.expired_at?dateText(u.expired_at):'--')+'</span></div>'+
      '<div class="row" style="margin-top:14px;gap:8px;flex-wrap:wrap"><button class="btn sm secondary" id="about-info">'+t('账户信息')+'</button></div>';
    dlg.querySelector('#about-info').onclick=function(){openSubView('facts-card',t('账户信息'))};
  }).catch(function(){dlg.body.innerHTML='<div class="empty">'+t('加载失败')+'</div>'});
}
/* 检查更新：面板给出最新版本与安装脚本地址，可一键更新并查看完整安装进度 */
async function openCheckUpdate(){
  try{
    var s=await loadStatus()||{};
    // 更新已经在跑（刚点过「立即更新」，或页面刷新过）：直接看安装进度。
    if(s.update_running){openUpdateProgress();return}
    var ver=s.version?('v'+esc(s.version)):'--';
    var latest=s.latest_version?('v'+esc(s.latest_version)):'';
    var force=s.force_update;
    var update=!!s.update_available;
    var ignored=false;
    try{ignored=localStorage.getItem('router_ignore_version')===(s.latest_version||'')}catch(_){}
    var body='<div class="facts">'+
      '<div class="fact"><small>'+t('当前版本')+'</small><strong>'+ver+'</strong></div>'+
      (latest?('<div class="fact"><small>'+t('最新版本')+'</small><strong>'+latest+'</strong></div>'):'')+
      (s.minimum_version?('<div class="fact"><small>'+t('要求版本')+'</small><strong>'+esc(s.minimum_version)+'</strong></div>'):'')+
      '</div>';
    if(force){body+='<p class="error-text">'+t('检测到强制更新，请尽快升级')+'</p>'}
    if(update){
      body+='<p>'+t('发现新版本')+' '+latest+'</p>';
      if(s.update_url){
        body+='<p class="muted" style="font-size:12px;word-break:break-all">'+t('安装脚本')+'：'+esc(s.update_url)+'</p>'+
          '<div class="row" style="gap:8px;margin-top:8px"><button class="btn sm" id="upd-run">'+t('立即更新')+'</button>'+
          (ignored?('<button class="btn sm secondary" id="upd-unignore">'+t('取消忽略')+'</button>')
                  :('<button class="btn sm secondary" id="upd-ignore">'+t('忽略此版本')+'</button>'))+'</div>'+
          '<div class="muted" style="font-size:12px;margin-top:8px">'+t('更新会下载上面这个脚本并执行它，效果与你手动运行脚本完全一样；安装过程会实时显示，失败时可直接复制日志反馈。')+'</div>';
      } else {
        body+='<p class="muted" style="font-size:12px">'+t('面板未提供安装脚本地址，请到面板查看升级方式。')+'</p>';
      }
    } else if(!latest) {
      body+='<p class="muted">'+t('面板未提供版本信息，无法判断是否有新版本。')+'</p>';
    } else {
      body+='<p class="muted">'+t('当前已是最新版本。')+'</p>';
    }
    body+='<div class="row" style="margin-top:10px"><button class="quiet btn sm" id="upd-log-open">'+t('安装日志')+'</button></div>';
    baseDialog(t('检查更新'),body);
    var run=$('upd-run');
    if(run)run.onclick=function(){
      if(!confirm(t('确认开始更新？安装过程中代理会短暂中断。')))return;
      run.disabled=true;
      startUpdate(s.update_url);
    };
    var logOpen=$('upd-log-open');if(logOpen)logOpen.onclick=function(){openUpdateProgress()};
    var ig=$('upd-ignore');if(ig)ig.onclick=function(){try{localStorage.setItem('router_ignore_version',s.latest_version||'')}catch(_){};notice(t('已忽略该版本'));openCheckUpdate()};
    var un=$('upd-unignore');if(un)un.onclick=function(){try{localStorage.removeItem('router_ignore_version')}catch(_){};notice(t('已取消忽略'));openCheckUpdate()};
  }catch(e){notice(e.message)}
}
/* 一键更新：下载面板上的安装脚本并在设备上执行（等同于用户手动 sh 脚本）。
   请求立即返回，进度由弹窗轮询 /api/update/progress。 */
async function startUpdate(url){
  try{
    await postJSON('/api/update/apply',{url:url||''});
    openUpdateProgress();
  }catch(e){
    var msg=String((e&&e.message)||e);
    if(msg.indexOf('update_busy')>=0){notice(t('已有更新正在进行'));openUpdateProgress();return}
    if(msg.indexOf('update_url_missing')>=0){notice(t('面板未提供安装脚本地址'));return}
    if(msg.indexOf('update_url_invalid')>=0){notice(t('安装脚本地址不合法（需 http/https）'));return}
    notice(t('无法开始更新：')+msg);
  }
}
var updatePollTimer=null;
function stopUpdatePoll(){if(updatePollTimer){clearInterval(updatePollTimer);updatePollTimer=null}}
function stampText(v){if(!v)return '-';var m=String(v).match(/T(\d{2}:\d{2}:\d{2})/);return m?m[1]:String(v)}
function updateStatusText(p){
  if(p.running)return t('正在安装…');
  if(p.status==='done')return t('更新完成');
  if(p.status==='failed')return t('更新失败');
  return t('暂无更新记录');
}
function renderUpdateProgress(p){
  var badge=$('upd-badge');if(!badge)return;
  badge.textContent=updateStatusText(p);
  badge.className='badge '+(p.running?'warn':(p.status==='done'?'ok':(p.status==='failed'?'bad':'')));
  var meta=[];
  if(p.script)meta.push(t('安装脚本')+'：'+p.script);
  if(p.started_at)meta.push(t('开始')+'：'+stampText(p.started_at));
  if(p.finished_at)meta.push(t('结束')+'：'+stampText(p.finished_at));
  if(p.exit_code!==undefined&&p.exit_code!==null)meta.push(t('退出码')+'：'+p.exit_code);
  var metaBox=$('upd-meta');if(metaBox)metaBox.textContent=meta.join('　');
  var log=$('upd-log');
  if(log){
    var atBottom=log.scrollTop+log.clientHeight>=log.scrollHeight-24;
    log.textContent=(p.lines||[]).join('\n')||t('等待安装脚本输出…');
    if(atBottom)log.scrollTop=log.scrollHeight;
  }
  var state=$('upd-state');
  if(state){
    if(p.running)state.textContent=t('安装进行中：安装脚本可能会重启本服务，页面暂时失去响应属正常现象，请勿断电。');
    else if(p.status==='done')state.textContent=t('更新完成，建议刷新页面确认版本。');
    else if(p.status==='failed')state.textContent=t('更新未成功：请复制下方日志反馈，我们会据此排查。');
    else state.textContent=t('还没有安装记录。');
  }
  var reload=$('upd-reload');if(reload)reload.classList.toggle('hidden',!!p.running);
}
async function pollUpdateProgress(){
  try{
    var p=await getJSON('/api/update/progress');
    renderUpdateProgress(p);
    if(!p.running){stopUpdatePoll();loadStatus()}
  }catch(e){
    // 安装脚本重启本服务期间接口必然失败（连接被重置或会话失效）：提示等待，继续轮询。
    var state=$('upd-state');
    if(state)state.textContent=t('服务正在重启，请稍候…安装脚本会自行完成剩余步骤。');
  }
}
function openUpdateProgress(){
  var dlg=baseDialog(t('安装进度'),
    '<div class="row" style="align-items:center;justify-content:space-between;gap:8px">'+
      '<span id="upd-badge" class="badge">'+t('检测中')+'</span>'+
      '<button class="btn sm secondary hidden" id="upd-reload">'+t('刷新页面')+'</button>'+
    '</div>'+
    '<div class="muted mono" id="upd-meta" style="font-size:11px;margin:8px 0;word-break:break-all"></div>'+
    '<pre class="upd-log mono" id="upd-log">'+t('等待安装脚本输出…')+'</pre>'+
    '<div class="muted" id="upd-state" style="font-size:12px;margin-top:8px"></div>'+
    '<div class="dialog-actions"><button class="quiet btn sm" id="upd-copy">'+t('复制日志')+'</button><button class="btn sm" id="upd-close">'+t('关闭')+'</button></div>');
  dlg.querySelector('#upd-close').onclick=function(){stopUpdatePoll();dlg.close()};
  dlg.querySelector('#upd-copy').onclick=function(){
    var log=$('upd-log');
    copyText((log?log.textContent:'')+'\n'+($('upd-meta')?$('upd-meta').textContent:''));
    notice(t('日志已复制'));
  };
  dlg.querySelector('#upd-reload').onclick=function(){location.reload()};
  if(updatePollTimer)clearInterval(updatePollTimer);
  pollUpdateProgress();
  updatePollTimer=setInterval(pollUpdateProgress,1000);
}
async function refreshSub(){
  if(refreshSub._b)return;
  refreshSub._b=true;
  var btn=document.getElementById('btn-refresh');
  if(btn)btn.disabled=true;
  // 点击后立即常驻提示，直到成功/失败才替换消失
  noticeSticky('⏳ '+t('正在更新订阅…'));
  try{
    await postJSON('/api/refresh',{});
    // 轻量刷新：套餐/支付数据/用户卡片/节点组，不再拉完整用户中心
    portal.user=null;portal.subscription=null;portal.orders=null;portal.payment_methods=null;portal.coupons=null;portal.plans=null;
    await Promise.all([loadStatus(),loadUserBrief(),ensureShop(true),loadPlans(),loadGroups()]);
    notice(t('订阅已刷新'))
  }catch(e){
    notice(e.message)
  }finally{
    refreshSub._b=false;
    if(btn)btn.disabled=false;
  }
}
async function loadPortal(){
  // 防并发：用户中心子视图/全量刷新共享同一个进行中的拉取，避免重复打面板
  if(loadPortal._p)return loadPortal._p;
  loadPortal._p=(async function(){
    try{
      portal=await getJSON('/api/portal/overview');
    }catch(e){notice(e.message);return}
    // 各渲染隔离：单个失败不影响其它卡片
    try{renderAccount()}catch(e){console.warn('renderAccount',e)}
    try{renderDevices()}catch(e){console.warn('renderDevices',e)}
    try{renderTickets()}catch(e){console.warn('renderTickets',e)}
    try{renderTraffic()}catch(e){console.warn('renderTraffic',e)}
    try{loadUnlock()}catch(e){}
  })();
  try{await loadPortal._p}catch(_){}
  loadPortal._p=null;
}
/* 用户中心轻量加载：只拉 user + 实时订阅（与 FlClash _load 一致），流量/到期秒出。
   每次调用打站点 2 次（/user/info + /user/getSubscribe），所以默认取新（登录后、
   任何操作后都必须是最新的），只有切换视图那一次传 fresh=false —— 10 秒内来回
   切页直接复用上一次结果，不重复打站点。 */
async function loadUserBrief(fresh){
  if(fresh===undefined)fresh=true;
  if(!fresh&&Date.now()-(loadUserBrief._at||0)<10000)return;
  if(loadUserBrief._p)return loadUserBrief._p;
  loadUserBrief._p=(async function(){
    try{
      var d=await getJSON('/api/portal/user-brief');
      if(d.user)portal.user=d.user;
      if(d.subscription)portal.subscription=d.subscription;
      renderAccount();updateUserActions(portal.user);
      loadUserBrief._at=Date.now();   // 只有成功才计时：失败下次照样重试
    }catch(e){}
  })();
  try{await loadUserBrief._p}catch(_){}
  loadUserBrief._p=null;
}
/* 商店完整数据（支付方式/优惠券/订单）按需拉取：订阅弹窗与订单记录使用 */
async function ensureShop(force){
  if(ensureShop._p)return ensureShop._p;
  if(!force&&portal.payment_methods&&portal.orders&&portal.coupons)return;
  ensureShop._p=(async function(){
    try{
      var d=await getJSON('/api/portal/shop');
      // shop 返回的 user 为空对象，合并时不得覆盖已有用户信息（否则购买覆盖提示丢失）
      if(d.user&&Object.keys(d.user).length===0)delete d.user;
      portal=Object.assign(portal,d);
    }catch(e){}
  })();
  try{await ensureShop._p}catch(_){}
  ensureShop._p=null;
}
function renderAccount(){
  var u=portal.user||{};
  var sub=portal.subscription||{};
  $('user-email').textContent=esc(u.email||'');
  var planName='';var pid=Number(sub.plan_id||u.plan_id);
  (portal.plans||[]).forEach(function(p){if(Number(p.id)===pid)planName=p.name});
  // 与面板一致：直接显示套餐名称（如 “SILVER 订阅”），不做“订阅→级”改写
  $('user-plan').textContent=planName||'';
  var total=Number(sub.transfer_enable||u.transfer_enable)||0;
  var used=(Number(sub.u)||0)+(Number(sub.d)||0);
  $('user-traffic-line').textContent=total>0?fmtPair(used,total):'--';
  $('user-expire-line').textContent=(sub.expired_at||u.expired_at)?(t('到期时间')+' '+dateText(sub.expired_at||u.expired_at)):'--';
  $('traffic-bar').style.width=(total>0?Math.min(100,Math.round(used/total*100)):0)+'%';
  // 仪表盘的「订阅流量」卡与这里同源同函数：用户中心一渲染，卡片就跟着一致。
  renderQuota();
  $('user-facts').innerHTML='<div class="fact"><small>'+t('余额')+'</small><strong>¥ '+money(u.balance||0)+'</strong></div>'+
    '<div class="fact"><small>'+t('佣金余额')+'</small><strong>¥ '+money(u.commission_balance||0)+'</strong></div>'+
    '<div class="fact"><small>'+t('设备上限')+'</small><strong>'+esc(u.device_limit||0)+'</strong></div>'+
    '<div class="fact"><small>'+t('注册时间')+'</small><strong>'+dateText(u.created_at)+'</strong></div>';
  $('auto-renewal').checked=Number(u.auto_renewal)===1;
  $('remind-expire').checked=Number(u.remind_expire)===1;
  $('remind-traffic').checked=Number(u.remind_traffic)===1;
  updateUserActions(u);
}
function renderDevices(){
  var d=portal.devices||{},devices=d.devices||[];
  $('device-quota').textContent=devices.length+' / '+(d.device_limit||'-')+t('（本周期剩余解绑 ')+(d.remaining_unbind==null?'-':d.remaining_unbind)+t(' 次）');
  $('devices').innerHTML=devices.map(function(dev){
    return '<div class="device"><div><strong>'+esc(dev.device_name||dev.device_model||t('设备'))+'</strong><div class="muted">'+esc(dev.os_version||'')+' · '+dateText(dev.last_seen_at||dev.bound_at)+'</div></div><button class="quiet btn sm" data-device="'+esc(dev.id)+'">'+t('解绑')+'</button></div>';
  }).join('')||'<div class="empty">'+t('暂无绑定设备')+'</div>';
  document.querySelectorAll('[data-device]').forEach(function(b){b.onclick=async function(){
    try{
      await action('unbind_device',{device_id:b.dataset.device});
      await loadPortalSection('devices');
      renderDevices();
      notice(t('设备已解绑'))
    }catch(e){notice(e.message)}
  }});
}
function renderTickets(){
  var tickets=portal.tickets||[];
  $('tickets').innerHTML='<table class="table"><thead><tr><th>ID</th><th>'+t('主题')+'</th><th>'+t('优先级')+'</th><th>'+t('状态')+'</th><th>'+t('更新时间')+'</th><th></th></tr></thead><tbody>'+(tickets.map(function(tk){
    return '<tr><td>'+esc(tk.id)+'</td><td>'+esc(tk.subject)+'</td><td>'+esc(tk.level)+'</td><td>'+esc(tk.status)+'</td><td>'+dateText(tk.updated_at||tk.created_at)+'</td><td><button class="quiet btn sm" data-ticket="'+esc(tk.id)+'">'+t('查看')+'</button></td></tr>';
  }).join(''))+'</tbody></table>'+(tickets.length?'':'<div class="empty">'+t('暂无工单')+'</div>');
  document.querySelectorAll('[data-ticket]').forEach(function(b){b.onclick=function(){loadTicket(Number(b.dataset.ticket))}});
}
function renderTraffic(){
  var rows=portal.traffic||[];
  $('traffic-log').innerHTML='<table class="table"><thead><tr><th>'+t('日期')+'</th><th>'+t('上行')+'</th><th>'+t('下行')+'</th><th>'+t('倍率')+'</th></tr></thead><tbody>'+(rows.map(function(r){
    return '<tr><td>'+dateText(r.record_at)+'</td><td>'+fmtBytes(r.u)+'</td><td>'+fmtBytes(r.d)+'</td><td>'+esc(r.server_rate||'-')+'</td></tr>';
  }).join(''))+'</tbody></table>'+(rows.length?'':'<div class="empty">'+t('暂无流量记录')+'</div>');
  // 签到记录（与 FlClash TrafficView 一致：流量明细 + 签到记录）
  var checkins=portal.checkins||[];
  var cb=$('checkin-log');
  if(cb)cb.innerHTML='<table class="table"><thead><tr><th>'+t('时间')+'</th><th>'+t('类型')+'</th><th>'+t('流量')+'</th><th>'+t('剩余流量')+'</th></tr></thead><tbody>'+(checkins.map(function(c){
    var type=Number(c.type)===1?t('普通签到'):(Number(c.type)===2?t('运气签到'):String(c.type||''));
    return '<tr><td>'+orderTimeText(c.created_at)+'</td><td>'+esc(type)+'</td><td>'+(Number(c.traffic)>0?('+'+fmtBytes(c.traffic)):'-')+'</td><td>'+fmtBytes(c.after_remaining||0)+'</td></tr>';
  }).join(''))+'</tbody></table>'+(checkins.length?'':'<div class="empty">'+t('暂无签到记录')+'</div>');
}
/* unlock matrix (matches FlClash service list) */
var UNLOCK_MEDIA=[
  ['netflix','Netflix'],['disney_plus','Disney+'],['dazn','DAZN'],
  ['amazon_prime_video','PrimeVideo'],['youtube_premium','YouTube'],
  ['tiktok','TikTok'],['spotify_registration','Spotify']
];
var UNLOCK_AI=[
  ['microsoft_copilot','Copilot',['bing_region','copilot']],
  ['openai_chatgpt','ChatGPT',['chatgpt','openai']],
  ['google_gemini','Gemini'],['anthropic_claude','Claude',['claude','anthropic']],
  ['mistral_ai','Mistral'],['quora_poe','Quora'],['perplexity_ai','Perplexity'],['x_ai_grok','Grok']
];
var UNLOCK_ALL=[].concat(UNLOCK_MEDIA.map(function(s){return {group:'media',key:s[0],label:s[1],aliases:[]}}),
  UNLOCK_AI.map(function(s){return {group:'ai',key:s[0],label:s[1],aliases:s[2]||[]}}));
var unlockState={servers:[],mode:'single',selected:[]};
async function loadUnlock(){
  try{
    var d=await getJSON('/api/servers');
    unlockState.servers=d.servers||[];
    renderUnlockFilter();renderUnlockTable();
  }catch(e){
    var tb=$('unlock-table');if(tb)tb.innerHTML='<div class="empty">'+esc(e.message)+'</div>';
  }
}
function unlockServiceResult(node,s){
  var unlock=node&&node.unlock_result;if(!unlock)return null;
  var group=unlock[s.group];if(!group)return null;
  var keys=[s.key].concat(s.aliases);
  for(var i=0;i<keys.length;i++){var v=group[keys[i]];if(v&&typeof v==='object')return v}
  return null;
}
function unlockIsUnlocked(node,s){
  var r=unlockServiceResult(node,s);if(!r)return false;
  var status=String(r.status||'').toLowerCase();
  return status==='yes'||(s.key==='microsoft_copilot'&&status==='unknown');
}
function unlockRegionOf(v){
  var dv=v&&v.display_value;if(dv)return dv;
  var raw=((v&&(v.region||v.country_code))||'').trim();
  if(!raw)return '';
  var alias={ALISG:'SG',HKG:'HK',TWN:'TW',KOR:'KR'};
  var code=(alias[raw.toUpperCase()]||raw.toUpperCase());
  if(code.length===2){
    var zh={HK:'香港',TW:'台湾',JP:'日本',US:'美国',SG:'新加坡',CN:'中国大陆',KR:'韩国',GB:'英国',CA:'加拿大',AU:'澳大利亚',DE:'德国',FR:'法国',NL:'荷兰',IT:'意大利',ES:'西班牙',IN:'印度',BR:'巴西',RU:'俄罗斯',TR:'土耳其',TH:'泰国',MY:'马来西亚',ID:'印度尼西亚',VN:'越南',PH:'菲律宾',AR:'阿根廷',MX:'墨西哥',ZA:'南非',PL:'波兰',SE:'瑞典',CH:'瑞士',FI:'芬兰',DK:'丹麦',NO:'挪威',IE:'爱尔兰',NZ:'新西兰'};
    if(zh[code])return t(zh[code]);
  }
  return raw;
}
/* 筛选栏（FlClash UnlockView 同款）：左单选/多选竖排，右服务 chips + 全部清除 + 计数 */
function renderUnlockFilter(){
  var box=$('unlock-filter');if(!box)return;
  var single=unlockState.mode==='single';
  var modeChips='<div style="display:flex;flex-direction:column;gap:6px;flex:none">'+
    '<button class="node-chip" data-umode="single"'+(single?' style="background:var(--accent-dim);color:#fff;border-color:var(--accent-dim)"':'')+'>'+t('单选')+'</button>'+
    '<button class="node-chip" data-umode="multiple"'+(single?'':' style="background:var(--accent-dim);color:#fff;border-color:var(--accent-dim)"')+'>'+t('多选')+'</button></div>';
  var chips=UNLOCK_ALL.map(function(s){
    var sel=unlockState.selected.indexOf(s.key)>=0;
    return '<button class="node-chip" data-ukey="'+esc(s.key)+'"'+(sel?' style="background:var(--accent-dim);color:#fff;border-color:var(--accent-dim)"':'')+'>'+esc(s.label)+'</button>';
  }).join('');
  var clear=unlockState.selected.length?'<button class="node-chip" id="uf-clear">'+t('全部')+'</button>':'';
  var nodes=unlockState.servers||[];
  var unlockedCount=nodes.filter(function(n){return UNLOCK_ALL.some(function(s){return unlockIsUnlocked(n,s)})}).length;
  var shownCount=unlockState.selected.length?(function(){var selected=unlockState.selected;return nodes.filter(function(n){return selected.every(function(k){var s=UNLOCK_ALL.find(function(x){return x.key===k});return s&&unlockIsUnlocked(n,s)})}).length})():unlockedCount;
  box.innerHTML='<div class="row" style="align-items:flex-start;gap:10px;flex-wrap:nowrap">'+modeChips+
    '<div style="flex:1;display:flex;flex-wrap:wrap;gap:6px;align-items:center">'+chips+clear+
    '<span style="font-size:12px;font-weight:700;color:var(--accent);padding-left:4px">'+shownCount+' / '+nodes.length+'</span></div></div>';
  box.querySelectorAll('[data-umode]').forEach(function(b){b.onclick=function(){unlockState.mode=b.dataset.umode;if(unlockState.mode==='single'&&unlockState.selected.length>1)unlockState.selected=unlockState.selected.slice(0,1);renderUnlockFilter();renderUnlockTable()}});
  box.querySelectorAll('[data-ukey]').forEach(function(b){b.onclick=function(){
    var k=b.dataset.ukey;var idx=unlockState.selected.indexOf(k);
    if(unlockState.mode==='single'){unlockState.selected=[];if(idx<0)unlockState.selected.push(k)}
    else{if(idx>=0)unlockState.selected.splice(idx,1);else unlockState.selected.push(k)}
    renderUnlockFilter();renderUnlockTable();
  }});
  var clearBtn=box.querySelector('#uf-clear');
  if(clearBtn)clearBtn.onclick=function(){unlockState.selected=[];renderUnlockFilter();renderUnlockTable()};
}
/* 解锁表格（FlClash 同款）：表头（节点 | 流媒体 / AI）+ 行（节点名 + 流媒体/AI 两分区） */
function renderUnlockTable(){
  var box=$('unlock-table');if(!box)return;
  var nodes=unlockState.servers||[];
  var selected=unlockState.selected;
  var shown=nodes;
  if(selected.length){
    shown=nodes.filter(function(n){return selected.every(function(k){
      var s=UNLOCK_ALL.find(function(x){return x.key===k});return s&&unlockIsUnlocked(n,s)
    })});
  }
  var rows=shown.map(function(n){
    var media=UNLOCK_MEDIA.map(function(s){var o={group:'media',key:s[0],aliases:s[2]||[]};return {s:s,r:unlockServiceResult(n,o)}}).filter(function(x){return unlockIsUnlocked(n,{group:'media',key:x.s[0],aliases:x.s[2]||[]})});
    var ai=UNLOCK_AI.map(function(s){var o={group:'ai',key:s[0],aliases:s[2]||[]};return {s:s,r:unlockServiceResult(n,o)}}).filter(function(x){return unlockIsUnlocked(n,{group:'ai',key:x.s[0],aliases:x.s[2]||[]})});
    function section(title,items){
      var inner=items.length?items.map(function(x){return '<span class="badge ok" style="margin:2px">'+esc(x.s[1])+(function(){var rg=unlockRegionOf(x.r);return rg?'('+rg+')':''})()+'</span>'}).join(''):'<span style="font-size:12px;color:var(--muted)">'+t('暂无解锁检测数据')+'</span>';
      return '<div><div style="font-size:11px;font-weight:700;color:var(--muted);margin-bottom:4px">'+title+'</div><div style="display:flex;flex-wrap:wrap">'+inner+'</div></div>';
    }
    return '<div class="unlock-row"><div class="unlock-node">'+esc(n.name||'node-'+n.id)+'</div><div class="unlock-services">'+
      section(t('流媒体'),media)+
      '<div style="height:0.5px;background:var(--border);margin:6px 0"></div>'+
      section('AI',ai)+
    '</div></div>';
  }).join('');
  box.innerHTML=
    '<div class="unlock-head"><div class="unlock-node">'+t('节点')+'</div><div class="unlock-services">'+t('流媒体 / AI')+'</div></div>'+
    (rows||'<div class="empty">'+(shown.length?'':t('暂无匹配节点'))+'</div>');
}/* 工单图片上传：选文件 → /api/portal/ticket-upload → 返回图片 URL */
function uploadTicketImage(fileInput){
  return new Promise(function(resolve){
    var f=fileInput.files&&fileInput.files[0];
    if(!f){resolve(null);return}
    var fd=new FormData();fd.append('file',f);
    notice(t('图片上传中…'));
    fetch('/api/portal/ticket-upload',{method:'POST',headers:authHeaders(),body:fd}).then(function(res){
      return res.json().catch(function(){return{}});
    }).then(function(d){
      if(d&&d.url){notice(t('图片已附加'));resolve(d.url)}
      else{notice(t('图片上传失败')+(d&&d.error?('：'+d.error):''));resolve(null)}
    }).catch(function(e){notice(t('图片上传失败')+'：'+(e&&e.message||t('网络错误')));resolve(null)});
  });
}
/* 工单消息内联图片解析：![alt](url) / [img]url[/img] → <img> */
function ticketMsgHTML(text){
  var imgs=[];
  var s=String(text||'');
  s=s.replace(/!\[[^\]]*\]\((https?:\/\/[^)\s]+)\)|\[img\](https?:\/\/[^\s\]]+)\[\/img\]/gi,function(m,u1,u2){var u=u1||u2;imgs.push(u);return '\u0000IMG'+(imgs.length-1)+'\u0000'});
  s=esc(s);
  s=s.replace(/\u0000IMG(\d+)\u0000/g,function(m,i){return '<img src="'+esc(imgs[Number(i)])+'" style="max-width:100%;border-radius:8px;margin:6px 0;display:block" loading="lazy">'});
  return s;
}
/* 工单详情：右侧滑出面板（从工单列表面板打开，‹ 返回列表；FlClash TicketDetailView 一致） */
var ticketDlg=null;
async function loadTicket(id){
  try{
    var tk=await getJSON('/api/portal/ticket?id='+id);
    var open=Number(tk.status)===0;
    var msgs=tk.messages||[];
    // v2board 限制：最后一条消息是用户自己发的不能连续回复，必须等技术支持回复后
    // 才能再回复（后端报「Please wait for the technical enginneer to reply」）。
    // 前端提前提示并禁用回复/上传，避免点击后才发现被拦截。
    var waiting=open&&msgs.length&&!!msgs[msgs.length-1].is_me;
    if(!ticketDlg||!ticketDlg.open){ticketDlg=openSlidePanel(tk.subject||(t('工单 #')+tk.id),'min(560px,100vw)')}
    else{ticketDlg.title(tk.subject||(t('工单 #')+tk.id))}
    var d=ticketDlg;
    var replyBlock=null;
    if(open){
      if(waiting){
        replyBlock='<div class="row" style="margin-top:10px;align-items:center"><span class="muted" style="font-size:13px">⏳ '+t('请等待技术支持回复')+'</span></div>'+
          '<label style="margin-top:10px">'+t('回复')+'</label><textarea id="td-reply" rows="3" disabled></textarea>'+
          '<div class="row" style="align-items:center;margin-top:8px"><span style="flex:none"><button class="btn sm secondary" id="td-image" disabled>'+t('上传图片')+'</button></span><span class="muted" style="font-size:12px">'+t('支持 JPG/PNG/GIF/WebP/BMP，将以内联图片插入（最多 5MB）')+'</span><input type="file" id="td-file" accept="image/*" style="display:none"></div>'+
          '<div class="dialog-actions" style="margin-top:10px"><button class="btn sm" id="td-reply-btn" disabled>'+t('回复')+'</button></div>';
      }else{
        replyBlock='<label style="margin-top:10px">'+t('回复')+'</label><textarea id="td-reply" rows="3"></textarea>'+
          '<div class="row" style="align-items:center;margin-top:8px"><span style="flex:none"><button class="btn sm secondary" id="td-image">'+t('上传图片')+'</button></span><span class="muted" style="font-size:12px">'+t('支持 JPG/PNG/GIF/WebP/BMP，将以内联图片插入（最多 5MB）')+'</span><input type="file" id="td-file" accept="image/*" style="display:none"></div>'+
          '<div class="dialog-actions" style="margin-top:10px"><button class="btn sm" id="td-reply-btn">'+t('回复')+'</button></div>';
      }
    }
    d.body.innerHTML=
      '<div class="row" style="align-items:center;margin-bottom:8px"><span class="muted" style="font-size:13px">'+t('状态 ')+esc(tk.status)+(open?' · '+t('待回复'):' · '+t('已关闭'))+'</span><span style="flex:1"></span>'+(open?'<button class="quiet btn sm" id="td-close">'+t('关闭工单')+'</button>':'')+'</div>'+
      '<div id="td-messages" class="msg-list">'+((tk.messages||[]).map(function(m){
        var mine=!!m.is_me;
        return '<div class="msg '+(mine?'me':'them')+'">'+ticketMsgHTML(m.message||'')+'<small>'+dateText(m.created_at)+'</small></div>';
      }).join('')||'<div class="empty">'+t('暂无消息')+'</div>')+'</div>'+
      (replyBlock||'');
    var tb=d.querySelector('#td-close');
    if(tb)tb.onclick=async function(){
      try{var res=await noticeDialog(t('关闭工单'),[t('确认关闭该工单？关闭后不可再回复。')],t('确定'),t('取消'));if(!res)return;await action('close_ticket',{ticket_id:Number(tk.id)});notice(t('工单已关闭'));await loadTicket(id)}catch(e){notice(e.message)}
    };
    var imgBtn=d.querySelector('#td-image');
    if(imgBtn)imgBtn.onclick=function(){d.querySelector('#td-file').click()};
    var fileInp=d.querySelector('#td-file');
    if(fileInp)fileInp.onchange=async function(){
      var f=d.querySelector('#td-file');
      if(!f.files||!f.files.length)return;
      var url=await uploadTicketImage(f);
      if(url){var ta=d.querySelector('#td-reply');ta.value=(ta.value?ta.value.trim()+'\n':'')+'!['+t('图片')+']('+url+')'}
      f.value='';
    };
    var rb=d.querySelector('#td-reply-btn');
    if(rb)rb.onclick=async function(){
      var msg=(d.querySelector('#td-reply').value||'').trim();
      if(!msg){notice(t('请输入回复内容'));return}
      if(msg.length<ticketMinLen()){notice(t('工单内容至少')+' '+ticketMinLen()+' '+t('个字符'));return}
      try{await action('reply_ticket',{ticket_id:Number(tk.id),message:msg});notice(t('已回复'));await loadTicket(id)}catch(e){notice(e.message)}
    };
  }catch(e){notice(e.message)}
}

/* ============ portal action helper ============ */
var actionCounters={};
function action(type,payload){
  var body=Object.assign({type:type},payload||{});
  // mutations always get a fresh request id; reads reuse within 10 min
  var sensitive=['change_password','change_email','delete_account','reset_security','check_coupon','create_invite','delete_invite','create_ticket','reply_ticket','close_ticket','create_order','checkout_order','cancel_order','checkin','redeem_giftcard','new_period','update_user','create_deposit','transfer_commission','withdraw_commission','unbind_device','telegram_bind_verify','telegram_unbind','send_email_verify','remove_session','clear_sessions'];
  if(sensitive.indexOf(type)>=0){body.request_id=newRequestID()}
  else{body.request_id=body.request_id||reuseRequestID(type)}
  return postJSON('/api/portal/action',body).then(function(res){
    if(res.local_logout){CSRF='';try{localStorage.removeItem('router_csrf')}catch(_){}}
    if(res.browser_logout){CSRF='';try{localStorage.removeItem('router_csrf')}catch(_){}}
    return res.result;
  });
}
function newRequestID(){return 'm'+Date.now().toString(36)+Math.random().toString(36).slice(2,10)}
function reuseRequestID(type){if(!actionCounters[type])actionCounters[type]=newRequestID();return actionCounters[type]}

/* ============ shop ============ */
function couponDesc(c){
  var parts=[];
  if(c.name)parts.push(String(c.name));
  if(c.discount!=null)parts.push(String(c.discount));
  if(c.type!=null)parts.push(String(c.type));
  return parts.join(' · ')||String(c.code||'');
}
function copyText(text){
  // HTTP（非安全上下文）下 navigator.clipboard 不可用，降级 execCommand('copy')。
  // showModal 弹窗是 top-layer 模态，会阻止弹窗外元素聚焦，因此隐藏文本框
  // 必须放进当前打开的弹窗（或 body），否则 execCommand 复制不生效。
  try{
    if(navigator.clipboard&&window.isSecureContext){return navigator.clipboard.writeText(text)}
  }catch(_){}
  try{
    var ta=document.createElement('textarea');
    ta.value=text;ta.setAttribute('readonly','');
    ta.style.position='fixed';ta.style.top='0';ta.style.left='0';
    ta.style.width='2em';ta.style.height='2em';ta.style.padding='0';
    ta.style.border='none';ta.style.outline='none';ta.style.opacity='0';
    ta.style.background='transparent';
    var host=document.querySelector('dialog[open]')||document.body;
    host.appendChild(ta);
    ta.focus();
    ta.select();
    try{ta.setSelectionRange(0,text.length)}catch(_){}
    var ok=false;
    try{ok=document.execCommand('copy')}catch(_){}
    try{ta.remove()}catch(_){}
    if(!ok)return Promise.reject(new Error(t('复制失败')));
    return Promise.resolve();
  }catch(e){return Promise.reject(e)}
}
function showCoupons(){
  var list=portal.coupons||[];
  if(!list.length){notice(t('暂无可用优惠券'));return}
  var plans=portal.plans||[];
  var planIds=plans.map(function(p){return Number(p.id)});
  // 过滤：限定套餐但套餐已下架/禁用 → 不显示
  list=list.filter(function(c){
    var limit=c.limit_plan_ids;
    if(!Array.isArray(limit)||!limit.length)return true;
    var ids=limit.map(function(id){return Number(id)}).filter(function(n){return !isNaN(n)});
    if(!ids.length)return true;
    return ids.some(function(id){return planIds.indexOf(id)>=0});
  });
  function periodName(p){return {'month_price':t('月付'),'quarter_price':t('季付'),'half_year_price':t('半年付'),'year_price':t('年付'),'reset_price':t('重置')}[p]||p}
  function planName(id){id=Number(id);var f=plans.filter(function(p){return Number(p.id)===id})[0];return f?(f.name||''):''}
  function descAll(){
    var s=t('共 ')+list.length+t(' 张可用优惠券');
    return s;
  }
  function couponBadge(c){
    var type=Number(c.type)||0,value=Number(c.value)||0;
    var en=currentLang()==='en';
    return type===1?(en?'Save ¥'+(value/100).toFixed(2):'立减 ¥'+(value/100).toFixed(2)):(value.toFixed(value===Math.round(value)?0:1)+(en?'% OFF':'% OFF'));
  }
  function usageDesc(c){
    var remaining=c.user_remaining;
    if(remaining==null)return t('不限次数');
    var r=Number(remaining)||0;
    if(r>0){return Number(c.reset_yearly)===1?(t('本年度还可使用 ')+r+t(' 次')):(t('累计还可使用 ')+r+t(' 次'))}
    return t('已用完');
  }
  function planScope(c){
    var limit=c.limit_plan_ids;
    if(Array.isArray(limit)&&limit.length){
      var names=limit.map(planName).filter(function(s){return s});
      return names.length?names.join('/'):t('全部套餐');
    }
    return t('全部套餐');
  }
  function periodScope(c){
    var periods=c.limit_period;
    if(Array.isArray(periods)&&periods.length)return periods.map(periodName).join('/');
    return t('全部周期');
  }
  var html='<div class="muted" style="font-size:12px;margin-bottom:8px">'+descAll()+'</div>'+
    list.map(function(c){
      return '<div class="cus-card" style="border:1px solid var(--border);border-radius:10px;padding:10px 12px;margin-bottom:8px">'+
        '<div class="row" style="align-items:center">'+
          '<strong style="font-family:monospace;font-size:14px">'+esc(c.code||'')+'</strong>'+
          '<span class="badge" style="background:var(--accent-soft,#e7f5ff);color:var(--accent);font-size:12px;font-weight:bold;padding:2px 8px;border-radius:6px">'+esc(couponBadge(c))+'</span>'+
          '<span style="flex:1"></span>'+
          '<button class="quiet btn sm" data-copy="'+esc(c.code||'')+'">'+t('复制')+'</button>'+
        '</div>'+
        '<div class="muted" style="font-size:12px;margin-top:4px">'+t('使用次数：')+esc(usageDesc(c))+'</div>'+
        '<div class="row" style="font-size:12px;color:var(--muted);margin-top:2px"><span style="flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">'+t('套餐：')+esc(planScope(c))+'</span><span style="flex:none;text-align:right">'+t('周期：')+esc(periodScope(c))+'</span></div>'+
      '</div>';
    }).join('');
  var dlg=baseDialog(t('可用优惠券'),html,{width:'min(520px,100vw)'});
  dlg.querySelectorAll('[data-copy]').forEach(function(b){b.onclick=function(){copyText(b.dataset.copy).then(function(){notice(t('优惠码 ')+b.dataset.copy+t(' 已复制'))}).catch(function(e){notice(e.message||t('复制失败'))})}});
}

async function loadPlans(){
  // 防并发：预热的请求与商店点击共享同一次拉取
  if(loadPlans._p)return loadPlans._p;
  loadPlans._p=(async function(){
    try{
      // 只拉套餐列表（与 FlClash SiteApi.plans 一致，单接口最快）
      if(!portal.plans){var d=await getJSON('/api/portal/plans');portal.plans=d.plans||[]}
      var plans=portal.plans||[];
      $('plans').innerHTML=plans.map(function(p){
        var periods=[['month_price','月付'],['quarter_price','季付'],['half_year_price','半年付'],['year_price','年付']];
        var avail=periods.filter(function(x){return Number(p[x[0]])>0});
        if(!avail.length)return '';
        var price=money(p[avail[0][0]]);
        var benefits=[];try{var raw=JSON.parse(p.content||'[]');if(Array.isArray(raw))benefits=raw.filter(function(x){return x&&x.feature}).map(function(x){return {f:x.feature,ok:x.support!==false}})}catch(_){if(p.content)benefits=[{f:String(p.content).slice(0,140),ok:true}]}
        var benefitHTML=benefits.map(function(b){return '<div class="benefit" style="font-size:12px;color:var(--muted);line-height:1.7">'+(b.ok?'✓':'✕')+' '+esc(b.f)+'</div>'}).join('');
        return '<article class="plan-card"><div class="plan-head"><h3>'+esc(p.name)+'</h3><span class="price">'+t(avail[0][1])+' ¥ '+price+'</span></div><div class="muted">'+esc(p.transfer_enable||0)+' GB · '+esc(p.device_limit||0)+t(' 台设备')+'</div><div class="desc">'+benefitHTML+'</div><button class="btn" data-plan="'+esc(p.id)+'">'+t('立即订阅')+'</button></article>';
      }).join('')||'<div class="empty" style="grid-column:1/-1">'+t('暂无可购套餐')+'</div>';
      document.querySelectorAll('[data-plan]').forEach(function(b){b.onclick=function(){var p=(portal.plans||[]).find(function(x){return Number(x.id)===Number(b.dataset.plan)});if(p){ensureShop(true);subscribeSheet(p)}}});
    }catch(e){
      // 接口暂不可用时自动重试，避免一直停留在"正在加载套餐"
      if((loadPlans._r=(loadPlans._r||0)+1)<3){setTimeout(loadPlans,2000);return}
      loadPlans._r=0;
      $('plans').innerHTML='<div class="empty" style="grid-column:1/-1">'+esc(e.message)+'</div>'
    }
  })();
  try{await loadPlans._p}catch(_){}
  loadPlans._p=null;
}
function couponTypeDesc(c){
  var type=Number(c.type)||0,value=Number(c.value)||0,name=c.name||'';
  var en=currentLang()==='en';
  var desc=type===1?(en?'Save ¥'+(value/100).toFixed(2):'立减 ¥'+(value/100).toFixed(2)):(type===2?(value.toFixed(value===Math.round(value)?0:1)+(en?'% OFF':'% OFF')):'');
  return name?name+'（'+desc+'）':desc;
}
/* 购买须知（点击立即订阅时展示，与 FlClash/网站一致） */
function showShopNotice(){
  return noticeDialog(t('购买须知'),[
    t('1、已有未过期订阅时，购买同等级订阅<strong>会被视为续费并追加订阅时长</strong>。'),
    t('2、<strong>续费不会重置当月已使用流量</strong>，流量用完后需另行购买重置流量包。'),
    t('3、购买不同等级订阅会<strong>覆盖当前订阅</strong>，请谨慎选择。'),
    t('4、重置流量包会清零当期已使用流量，但<strong>不会延长订阅到期日</strong>，到期日临近时不建议购买。'),
    t('5、常规套餐每月在订单日<strong>自动重置流量</strong>，未用完的流量不会累积到下个月。'),
    t('6、续费、新开通或重置流量后请等待约<strong>5 分钟</strong>再连接节点，并建议重启设备。')
  ],t('知道了'));
}
/* 支付须知（点击确认支付时展示）：第 4 条按 EZ-THEME-R 红色加粗 */
function showPaymentNotice(){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    var items=[
      t('1、<strong>本站使用国际收费渠道，实际付款金额可能随实时汇率浮动。</strong>'),
      t('2、购买前请务必确保您熟悉 PC/Mac、移动设备等基础操作，并有阅读理解文字和图片的基础能力，能看懂本站的图文教程。'),
      t('3、如您无法阅读理解教程，请以您的具体设备型号及具体故障信息在搜索引擎获取相关案例及解决信息。'),
      t('4、<strong>在确保本站节点正常的前提下，本站不会因教程的理解问题提供技术支持，不因个人不会使用、或超出价格预期的要求而退款；请您务必知晓！您所购买的是线路节点服务，而非专业技术服务。</strong>')
    ];
    items[3]=items[3].replace('<strong>','<strong style="color:var(--danger)">');
    var html='<div class="dialog-body"><h2>'+t('支付须知')+'</h2><div style="font-size:13px;line-height:1.7;max-height:55vh;overflow:auto">'+items.map(function(x){return '<p style="margin:6px 0">'+x+'</p>'}).join('')+
      '</div><div class="dialog-actions"><button class="quiet btn sm" id="pn-cancel">'+t('取消')+'</button><button class="btn sm" id="pn-ok">'+t('确认支付')+'</button></div></div>';
    d.innerHTML=html;document.body.appendChild(d);d.showModal();
    d.querySelector('#pn-ok').onclick=function(){
      // Open the tab synchronously so the popup blocker doesn't kill it after await.
      var win=null;try{win=window.open('about:blank','_blank')}catch(_){}
      showWinLoading(win,t('正在准备支付'));
      d.close();try{d.remove()}catch(_){};resolve({ok:true,win:win});
    };
    d.querySelector('#pn-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve({ok:false})};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve({ok:false})});
  });
}
function noticeDialog(title,items,ok,cancel){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    var html='<div class="dialog-body"><h2>'+esc(title)+'</h2><div style="font-size:13px;line-height:1.7;max-height:55vh;overflow:auto">'+items.map(function(x){return '<p style="margin:6px 0">'+x+'</p>'}).join('')+'</div><div class="dialog-actions">';
    if(cancel)html+='<button class="quiet btn sm" id="nd-cancel">'+esc(cancel)+'</button>';
    html+='<button class="btn sm" id="nd-ok">'+esc(ok||t('知道了'))+'</button></div></div>';
    d.innerHTML=html;document.body.appendChild(d);d.showModal();
    d.querySelector('#nd-ok').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(true)};
    var c=d.querySelector('#nd-cancel');
    if(c)c.onclick=function(){d.close();try{d.remove()}catch(_){};resolve(false)};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(false)});
  });
}
/* ============ 订阅提醒（与 FlClash ReminderManager 一致）============
   可用状态（有流量+有日期）：快到期(<=7天)/低流量(<=10%) → 每天每种弹窗一次；
   不可用状态（已过期/流量耗尽/设备超限）→ 每次会话强提醒一次，可跳转商店/设备管理。 */
var reminderStrongShown=false;
var reminderChecking=false;
function reminderToday(){var d=new Date();return d.getFullYear()+'-'+String(d.getMonth()+1).padStart(2,'0')+'-'+String(d.getDate()).padStart(2,'0')}
function reminderShown(key){try{return localStorage.getItem('router_rem_'+key)===reminderToday()}catch(_){return true}}
function reminderDone(key){try{localStorage.setItem('router_rem_'+key,reminderToday())}catch(_){}}
async function checkSubscriptionReminder(){
  if(!state.loggedIn||reminderChecking)return;
  reminderChecking=true;
  try{
    var hasSub=portal.subscription&&portal.subscription.plan_id;
    if(!hasSub){try{await loadUserBrief()}catch(_){};hasSub=portal.subscription&&portal.subscription.plan_id}
    /* 设备超限时后端会拒绝订阅接口（403 device_binding_limit）→ 上面拿不到订阅。
       此时才补查设备列表：否则整个提醒会因为订阅为空而被跳过，
       超限用户永远看不到提示（正常用户不受影响，不会多打面板）。 */
    if(!hasSub){try{await loadPortalSection('devices')}catch(_){}}
    var sub=portal.subscription||{};
    var now=Math.floor(Date.now()/1000);
    var hasPlan=Number(sub.plan_id||0)>0;
    var exp=Number(sub.expired_at)||0;
    var permanent=exp<=0;
    var days=hasPlan&&!permanent?Math.ceil((exp-now)/86400):0;
    var total=Number(sub.transfer_enable)||0;
    var used=(Number(sub.u)||0)+(Number(sub.d)||0);
    var remainPct=total>0?Math.max(0,(total-used)/total*100):0;
    var expired=hasPlan&&!permanent&&days<=0;
    var depleted=total>0&&used>=total;
    var dev=portal.devices||{};var devLimit=Number(dev.device_limit)||0;var devCount=(dev.devices||[]).length;
    /* 仅“已超出上限”为不可用（后端此时拒绝订阅与节点拉取）；恰好达到上限不影响已绑设备连接，不再强提醒。 */
    var devOver=devLimit>0&&devCount>devLimit;
    if(expired||depleted||devOver){
      if(reminderStrongShown)return;
      reminderStrongShown=true;
      var title,body,goLabel=t('去商店购买'),go=function(){setView('shop');loadPlans()};
      if(expired){title=t('订阅已到期');body=t('您的订阅已过期，续费后即可继续使用。')}
      else if(depleted){title=t('流量已用完');body=t('您的流量已用完，续费后即可继续使用。')}
      else{title=t('设备数量已超出上限');body=t('您的设备已绑定 ')+devCount+t(' 台，超出上限 ')+devLimit+t(' 台，已无法连接节点。请前往用户中心解绑设备后重试。');goLabel=t('去设备管理');go=function(){setView('user');openSubView('devices-card',t('设备管理'))}}
      noticeDialog(title,[body],goLabel,t('稍后')).then(function(ok){if(ok)go()});
      return;
    }
    if(hasPlan&&!permanent&&days>0&&days<=7&&!reminderShown('expiring')){
      reminderDone('expiring');
      noticeDialog(t('订阅即将到期'),[t('您的订阅将在 ')+days+t(' 天后到期，请及时续费。')],t('知道了'),t('取消'));
      return;
    }
    if(total>0&&used<total&&remainPct>0&&remainPct<=10&&!reminderShown('low')){
      reminderDone('low');
      noticeDialog(t('流量即将用完'),[t('您的剩余流量已不足 ')+remainPct.toFixed(1)+t('%，请留意使用。')],t('知道了'),t('取消'));
      return;
    }
  }catch(e){}
  finally{reminderChecking=false}
}

function planCoverWarn(plan){
  var u=portal.user||{};var now=Math.floor(Date.now()/1000);
  return u.plan_id!=null&&Number(plan.id||0)>0&&Number(u.expired_at||0)>now&&Number(u.plan_id)!==Number(plan.id);
}
function subscribeSheet(pagePlan,preCode){
  var plan=(portal.plans||[]).find(function(x){return Number(x.id)===Number(pagePlan.id)})||pagePlan;
  var periods=[['month_price','月付'],['quarter_price','季付'],['half_year_price','半年付'],['year_price','年付']].filter(function(x){return Number(plan[x[0]])>0});
  if(!periods.length){notice(t('该套餐暂不可购'));return}
  var methods=portal.payment_methods||[];
  var st={period:periods[0][0],coupon:null,couponErr:'',checking:false,method:(methods.length?Number(methods[0].id):null),busy:false};
  // 商店：点击立即订阅 → 右侧滑入窗口立即显示（FlClash 一致），支付方式/订单后台刷新
  var dlg=openSlidePanel(t('确认订阅'),'min(480px,100vw)');
  ensureShop(true).then(function(){
    var ms=portal.payment_methods||[];
    if(ms.length&&st.method==null)st.method=Number(ms[0].id);
    render();
  }).catch(function(){});
  function origPrice(){return Number(plan[st.period])||0}
  function price(){
    var o=origPrice();
    if(!st.coupon)return o;
    var type=Number(st.coupon.type)||0,val=Number(st.coupon.value)||0;
    var d=type===1?val:(type===2?(o*val/100):0);
    var r=o-d;return r<0?0:r;
  }
  function render(){
    var cblock=st.coupon?('<div class="row" style="align-items:center;margin-top:6px"><span style="font-size:12px;color:var(--accent)">✓ '+esc(couponTypeDesc(st.coupon))+'</span><span style="flex:1"></span><span style="font-size:12px;color:var(--muted)">'+t('原价 ')+'¥ '+(origPrice()/100).toFixed(2)+' → ¥ '+(price()/100).toFixed(2)+'</span></div>'):(st.couponErr?('<div class="error-text" style="font-size:12px;margin-top:6px">'+esc(st.couponErr)+'</div>'):'');
    var mhtml=(portal.payment_methods||[]).length?(portal.payment_methods||[]).map(function(m){return '<label style="display:flex;align-items:center;gap:8px;margin:6px 0;font-size:13px"><input type="radio" name="sheet-method" value="'+esc(m.id)+'" '+(Number(st.method||0)===Number(m.id)?'checked':'')+'> '+esc(m.name||m.payment||m.id)+'</label>'}).join(''):'<div class="muted" style="font-size:12px">'+t('暂无可用支付方式')+'</div>';
    var warn=planCoverWarn(plan)?('<div class="warn-box" style="background:var(--error-soft,#fdecec);border:1px solid var(--border);border-radius:10px;padding:10px 12px;margin-bottom:10px;font-size:12px;color:var(--error,#c33)">'+
      '<div style="font-weight:600;font-size:13px">'+t('您已有一个有效订阅')+'</div>'+
      '<div style="margin-top:4px">'+t('购买不同的订阅将会覆盖当前订阅。不可恢复，请谨慎选择！')+'</div>'+
      '<div style="margin-top:4px;color:var(--muted)">'+t('折抵逻辑会按最近一次付款金额 ÷ 购买月份 × 剩余月份结算残值并抵扣新订单，如有多余金额会退回余额。')+'</div>'+
      '<div style="margin-top:2px;color:var(--muted)">'+t('已使用时间未满一个月也按一个月计算。')+'</div></div>'):'';
    dlg.body.innerHTML=
      '<div style="font-size:13px;line-height:1.7">'+warn+
      '<div class="row" style="align-items:center"><span style="font-size:15px;font-weight:600;flex:none">'+esc(plan.name)+'</span><span style="flex:1"></span><span style="font-size:18px;font-weight:700;color:var(--accent);flex:none;text-align:right">¥ '+(price()/100).toFixed(2)+'</span></div>'+
      '<div class="row" style="flex-wrap:wrap">'+periods.map(function(x){return '<button class="btn sm '+(st.period===x[0]?'':'secondary')+'" data-period="'+x[0]+'">'+t(x[1])+'</button>'}).join('')+'</div>'+
      '<div class="row"><input id="sheet-coupon" value="'+esc(preCode||'')+'" placeholder="'+t('输入优惠码')+'" maxlength="64" style="flex:1"><button class="btn sm secondary" id="sheet-coupon-apply"'+(st.checking?' disabled':'')+'>'+t('确定')+'</button></div>'+cblock+
      '<div class="muted" style="font-size:13px;margin-top:10px">'+t('支付方式')+'</div>'+mhtml+
      '<div class="dialog-actions"><button class="quiet btn sm" id="sheet-close">'+t('取消')+'</button><button class="btn" id="sheet-pay"'+(st.busy?' disabled':'')+'>'+t('确认支付')+'</button></div></div>';
    bind();
  }
  function bind(){
    dlg.querySelectorAll('[data-period]').forEach(function(b){b.onclick=function(){st.period=b.dataset.period;st.coupon=null;st.couponErr='';render()}});
    dlg.querySelector('#sheet-coupon-apply').onclick=applyCoupon;
    dlg.querySelectorAll('input[name="sheet-method"]').forEach(function(r){r.onchange=function(){st.method=r.value}});
    dlg.querySelector('#sheet-close').onclick=function(){dlg.close()};
    dlg.querySelector('#sheet-pay').onclick=doPay;
  }
  async function applyCoupon(){
    var code=(dlg.querySelector('#sheet-coupon').value||'').trim();
    if(!code){st.coupon=null;st.couponErr='';render();return}
    st.checking=true;render();
    try{var res=await action('check_coupon',{coupon_code:code,plan_id:Number(plan.id),period:st.period});st.coupon=(res&&typeof res==='object')?res:null;st.couponErr=''}
    catch(e){st.coupon=null;st.couponErr=e.message||t('优惠码无效')}
    st.checking=false;render();
  }
  async function doPay(){
    if(st.busy)return;
    if(st.method==null){notice(t('请选择支付方式'));return}
    // 实时拦截：下单前刷新订单（进行中的请求复用），未完成订单立即提示（无需刷新页面）
    if(ensureShop._p){try{await ensureShop._p}catch(_){}}else{try{await ensureShop(true)}catch(_){}}
    // 未支付订单检查：先检查（避免先弹支付须知/开新窗口），存在未完成订单时
    // 不自动取消/不自动调用原订单，引导用户到订单记录处理（与 FlClash 一致）。
    var pending=(portal.orders||[]).find(function(o){var st=Number(o.status)||0;return st===0||st===1});
    if(pending){
      noticeDialog(t('存在未完成的订单'),[
        (pending.trade_no?t('订单 ')+esc(pending.trade_no)+' '+t('尚未支付，无法重复购买。'):t('存在未完成的订单，请到订单记录完成支付或取消后再购买。')),
        t('本客户端不会自动取消或替换未支付订单。')
      ],t('查看订单记录')).then(function(goto){if(goto)showOrders()});
      return;
    }
    var pn=await showPaymentNotice();if(!pn||!pn.ok)return;
    var win=pn.win||null;
    st.busy=true;render();
    try{
      var code=(dlg.querySelector('#sheet-coupon')||{}).value||'';
      var trade=await action('create_order',{plan_id:Number(plan.id),period:st.period,coupon_code:code.trim()});
      var tradeNo=(trade&&(trade.trade_no||trade))||'';
      if(!tradeNo)throw Error(t('未获取订单号'));
      var result=await action('checkout_order',{trade_no:tradeNo,payment_method:Number(st.method)});
      payGuardMark(tradeNo);
      handlePayResult(result,tradeNo,win);
    }catch(e){
      // 下单/发起支付失败：关闭“正在准备支付”占位窗口
      if(win){try{win.close()}catch(_){}}
      var msg=e.message||'';
      var hint=(msg.indexOf('未付款')>=0||msg.indexOf('未完成')>=0||msg.indexOf('开通中')>=0);
      if(hint){
        noticeDialog(t('存在未完成的订单'),[msg,' '+t('存在未完成的订单，请到订单记录完成支付或取消后再购买。')],t('查看订单记录')).then(function(goto){if(goto)showOrders()});
      }else{notice(msg)}
    }finally{st.busy=false;render()}
  }
  render();
}
function pollOrder(tradeNo,dl){
  var keep=dl||null;
  var timer=setInterval(async function(){
    try{
      var s=await postJSON('/api/portal/order-status',{trade_no:tradeNo});
      if(s.status===3){clearInterval(timer);if(keep&&keep.open){keep.close();try{keep.remove()}catch(_){}}notice(t('套餐已开通，订阅已刷新'));portal.user=null;portal.subscription=null;portal.orders=null;portal.payment_methods=null;portal.coupons=null;portal.plans=null;Promise.all([loadStatus(),loadUserBrief(),ensureShop(true),loadPlans()])}
      else if(s.status===2){clearInterval(timer);if(keep&&keep.open){keep.close();try{keep.remove()}catch(_){}}notice(t('订单已取消'))}
      else if(s.status!==0&&s.status!==1){clearInterval(timer);if(keep&&keep.open){keep.close();try{keep.remove()}catch(_){}}notice(t('订单状态：')+s.status)}
    }catch(e){clearInterval(timer);notice(e.message)}
  },4000);
}

/* ============ user center actions (renew / reset traffic) ============ */
/* 与 FlClash/网站 DASHBOARD_CONFIG 一致：续费=到期前7天；重置流量=剩余≤10%或耗尽；
   提前开启周期=后台开放(allow_new_period=='1') 且重置按钮显示。 */
function updateUserActions(u){
  if(!u)return;
  var sub=portal.subscription||{};
  var planId=Number(sub.plan_id||u.plan_id)||0;
  var expiredAt=Number(sub.expired_at||u.expired_at)||0;
  var total=Number(sub.transfer_enable||u.transfer_enable)||0;
  var used=(Number(sub.u)||0)+(Number(sub.d)||0);
  var now=Math.floor(Date.now()/1000);
  var hasPlan=planId>0;
  var permanent=expiredAt<=0;
  var remainingDays=hasPlan&&!permanent?Math.ceil((expiredAt-now)/86400):0;
  var expired=hasPlan&&!permanent&&remainingDays<=0;
  var showRenew=hasPlan&&!permanent&&remainingDays>0&&remainingDays<=7;
  var remaining=Math.max(0,total-used);
  var pct=total>0?remaining/total*100:0;
  var depleted=total>0&&remaining<=0;
  var low=!depleted&&pct>0&&pct<=10;
  var showReset=hasPlan&&total>0&&(low||depleted)&&!expired;
  var allowNew=String(sub.allow_new_period==null?u.allow_new_period:sub.allow_new_period)==='1';
  var showNew=allowNew&&showReset;
  $('user-actions').style.display=(showRenew||showReset||showNew)?'':'none';
  $('renew-plan').style.display=showRenew?'':'none';
  $('reset-traffic').style.display=showReset?'':'none';
  $('new-period').style.display=showNew?'':'none';
}
function currentPlan(){
  var u=portal.user||{},sub=portal.subscription||{};
  var pid=Number(sub.plan_id||u.plan_id)||0;
  var p=sub.plan&&typeof sub.plan==='object'?sub.plan:null;
  if(p&&Number(p.id||0)!==pid)p=null;
  if(!p)p=(portal.plans||[]).find(function(x){return Number(x.id)===pid});
  return p||null;
}
/* 续费：打开当前套餐订阅弹窗（与 FlClash 用户中心一致，无购买须知） */
function renewPlan(){
  var plan=currentPlan();
  if(!plan){notice(t('没有可续费的订阅'));return}
  var periods=[['month_price','月付'],['quarter_price','季付'],['half_year_price','半年付'],['year_price','年付']].filter(function(x){return Number(plan[x[0]])>0});
  if(!periods.length){notice(t('当前套餐暂未开放续费'));return}
  ensureShop(true).then(function(){subscribeSheet(plan)});
}
/* 提前开启周期：网站同款「我知道了」两行提示（与 FlClash/EZ 一致）
   - 第一行：普通 + 加粗主题色（扣除一个自然计费月的订阅时长）
   - 第二行：充足时「有效期 X 月 + 点击我知道了立即执行」；不足时整行
     「有效期不足 N 个月（面板阈值）…」，且按钮禁用不可点击
   - N = /user/info new_period_min_remaining_months（默认 2） */
async function startNewPeriodFlow(){
  var u=portal.user||{},sub=portal.subscription||{};
  var minMonths=Number(u.new_period_min_remaining_months)||2;
  var remainMonths=Number(u.new_period_remaining_months)||0;
  if(remainMonths<=0){
    // 后端未下发时本地按到期时间自然月差兜底（不足一个月不算）
    var expiredAt=Number(sub.expired_at||u.expired_at)||0;
    if(expiredAt>0){
      var now=new Date();
      var exp=new Date(expiredAt*1000);
      remainMonths=(exp.getFullYear()-now.getFullYear())*12+(exp.getMonth()-now.getMonth());
      if(exp.getDate()<now.getDate())remainMonths-=1;
      if(remainMonths<0)remainMonths=0;
    }
  }
  var canUse=remainMonths>=minMonths;
  var ok=await _startNewPeriodDialog(canUse,remainMonths,minMonths);
  if(!ok)return;
  try{
    await action('new_period');
    notice(t('提前开启下月成功'));
    portal.user=null;portal.subscription=null;
    await Promise.all([loadStatus(),loadUserBrief(),ensureShop(true)]);
  }catch(e){
    var raw=String(e&&e.message||'');
    var msg=raw.toLowerCase();
    if(/used up|流量尚未用完|流量未用完|尚未用完|没有用完|还未用完|未用完/.test(msg)){notice(t('您的流量尚未用完，无法提前开启下月流量周期'));return}
    if(/enough time|not enough|subscription time|时长不足|时间不足|订阅时长不足|剩余时长/.test(msg)){notice(t('剩余订阅时长不足，无法提前开启下月流量周期'));return}
    if(/not allow|not allowed|not supported|不允许|未开启|不支持/.test(msg)){notice(t('当前不支持提前开启流量周期'));return}
    if(/too frequent|频繁/.test(msg)){notice(t('操作过于频繁，请稍后再试'));return}
    if(/restricted|限制/.test(msg)){notice(t('您已经被限制，请联系管理员'));return}
    notice(raw||t('操作失败，请重试'));
  }
}
/* 提前开启周期确认弹窗（面板新语义：到期日先减 1 个自然月，再把日期改成操作当天；
   不可用时「我知道了」禁用）。文案与 EZ 新版一致，分点说明。 */
function _startNewPeriodDialog(canUse,remainMonths,minMonths){
  return new Promise(function(resolve){
    var d=document.createElement('dialog');
    var line2=canUse
      ? '<p>'+t('您当前的订阅有效期还剩约')+' '+remainMonths+t(' 个月。')+'<strong>'+t('确认无误请点击「我知道了」立即执行。')+'</strong></p>'
      : '<p><strong>'+t('您的订阅有效期不足')+' '+minMonths+t(' 个月。为避免扣除时长后订阅立即到期，系统已禁用此功能，请先续费订阅。')+'</strong></p>';
    d.innerHTML='<div class="dialog-body"><h2>'+t('提前开启周期')+'</h2>'+
      '<p style="margin:0 0 10px">'+t('提前开启流量周期的意思是：立即结束当前流量周期，开始下一个流量周期，不必等到自动重置日。')+'</p>'+
      '<p><strong>'+t('提前开启后，到期日先减 1 个自然月，再把日期调整到操作当天，流量重置日也会随之更新。')+'</strong></p>'+
      '<p><strong>'+t('确认后，系统会同时执行以下操作：')+'</strong></p>'+
      '<p>'+t('1. 到期日先减 1 个自然月，再把日期改成今天；')+'<br>'+t('2. 清零本周期已使用的流量，并按新周期重新计算可用流量。')+'</p>'+
      '<p>'+t('本次操作不额外收费，消耗的是您已购买的订阅时长。')+'</p>'+
      '<p><strong>'+t('操作一经确认立即生效，无法撤销，已扣除的订阅时长不予退还，请确认后再执行。')+'</strong></p>'+
      line2+
      '<div class="dialog-actions"><button class="quiet btn sm" id="np-cancel">'+t('取消')+'</button><button class="btn sm" id="np-ok"'+(canUse?'':' disabled')+'>'+t('我知道了')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    d.querySelector('#np-ok').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(true)};
    d.querySelector('#np-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};resolve(false)};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};resolve(false)});
  });
}
/* 重置流量：3秒倒计时确认 → 支付须知 → create_order(reset_price) → 选支付方式 → 支付 */
async function resetTrafficFlow(){
  var u=portal.user||{};
  var pid=Number((portal.subscription||{}).plan_id||u.plan_id)||0;
  var plan=currentPlan();
  if(!pid){notice(t('没有可重置的订阅'));return}
  if(!plan||Number(plan.reset_price||0)<=0){notice(t('当前订阅不支持流量重置'));return}
  var ok=await resetTrafficConfirm();
  if(!ok)return;
  var pn=await showPaymentNotice();if(!pn||!pn.ok)return;
  try{
    var trade=await action('create_order',{plan_id:pid,period:'reset_price'});
    var tradeNo=(trade&&(trade.trade_no||trade))||'';
    if(!tradeNo)throw Error(t('未获取订单号'));
    await payOrderDialog(tradeNo,pn.win||null);
  }catch(e){
    var msg=e.message||'';
    var hint=(msg.indexOf('未付款')>=0||msg.indexOf('未完成')>=0||msg.indexOf('开通中')>=0)?(' '+t('存在未完成的订单，请到订单记录处理。')):'';
    notice(msg+hint);
  }
}
/* 重置流量确认弹窗（与 FlClash/EZ 一致）：
   - 第一行：普通 + 加粗主题色（但并不会延长您的订阅有效期！）
   - 第二行：临近到期(重置日) → 整行「到期日(流量重置日)太近，不允许重置流量！避免浪费资金」且按钮禁用；
     否则「不建议…购买！+ 本月周期剩余 N 天，+ 是否继续？」
   - 剩余天数 = /user/info reset_day；最小天数 = reset_traffic_min_remaining_days（默认 5） */
function resetTrafficConfirm(){
  return new Promise(function(resolve){
    var u=portal.user||{};
    var resetDay=Number(u.reset_day)||0;
    var minDays=Number(u.reset_traffic_min_remaining_days)||5;
    var blocked=resetDay>0&&resetDay<=minDays;
    var d=document.createElement('dialog');
    var n=3;
    var body=(blocked
      ? '<strong>'+t('到期日(流量重置日)太近，不允许重置流量！避免浪费资金')+'</strong>'
      : t('不建议到期日(流量重置日)临近时购买！')+'<strong>'+t('本月周期剩余')+' '+resetDay+t(' 天，')+'</strong>'+t('是否继续？'));
    d.innerHTML='<div class="dialog-body"><h2>'+t('确认重置流量')+'</h2>'+
      '<p style="margin:0 0 10px">'+t('此操作将会清零您当月已使用的流量，')+'<strong>'+t('但并不会延长您的订阅有效期！')+'</strong></p>'+
      '<p>'+body+'</p>'+
      '<div class="dialog-actions"><button class="quiet btn sm" id="rt-cancel">'+t('取消')+'</button><button class="btn sm" id="rt-ok" disabled>'+(blocked?t('不允许重置'):t('确认 (')+n+')')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    var timer=null;
    if(!blocked){
      timer=setInterval(function(){
        n--;var b=d.querySelector('#rt-ok');
        if(n>0){b.textContent=t('确认 (')+n+')';b.disabled=true}
        else{clearInterval(timer);timer=null;b.textContent=t('确定');b.disabled=false}
      },1000);
    }
    d.querySelector('#rt-ok').onclick=function(){if(timer)clearInterval(timer);d.close();try{d.remove()}catch(_){};resolve(true)};
    d.querySelector('#rt-cancel').onclick=function(){if(timer)clearInterval(timer);d.close();try{d.remove()}catch(_){};resolve(false)};
    addDialogX(d,function(){if(timer)clearInterval(timer);d.close();try{d.remove()}catch(_){};resolve(false)});
  });
}
/* 选择支付方式并支付（用户中心流程，与 FlClash _payOrder 一致） */
/* 支付防重复：同一订单发起 checkout 后 2 分钟内不再重复跳转（FlClash 面板侧对未支付
   订单重复 checkout 会重复生成支付链接，这里按用户要求拦截重复跳转） */
var payGuard={};var PAY_GUARD_MS=2*60*1000;
function payGuardActive(tradeNo){var ts=payGuard[tradeNo];return !!(ts&&Date.now()-ts<PAY_GUARD_MS)}
function payGuardMark(tradeNo){payGuard[tradeNo]=Date.now()}
function payOrderDialog(tradeNo,win){
  return new Promise(function(resolve,reject){
    var methods=portal.payment_methods||[];
    if(!methods.length){reject(new Error(t('暂无可用支付方式')));return}
    if(payGuardActive(tradeNo)){
      notice(t('该订单正在支付中，请查看已打开的支付页面完成支付；如长时间未支付可取消订单后重新购买'));reject(new Error(t('已取消')));return;
    }
    var sel=Number(methods[0].id);
    var d=document.createElement('dialog');
    d.innerHTML='<div class="dialog-body"><h2>'+t('确认支付')+'</h2><div class="muted" style="font-size:12px;margin-bottom:8px">'+t('订单 ')+esc(String(tradeNo))+'</div>'+
      methods.map(function(m){return '<label style="display:flex;align-items:center;gap:8px;margin:6px 0;font-size:13px"><input type="radio" name="pay-method" value="'+esc(m.id)+'" '+(Number(sel)===Number(m.id)?'checked':'')+'> '+esc(m.name||m.payment||m.id)+'</label>'}).join('')+
      '<div class="dialog-actions"><button class="quiet btn sm" id="pm-cancel">'+t('取消')+'</button><button class="btn sm" id="pm-ok">'+t('确认支付')+'</button></div></div>';
    document.body.appendChild(d);d.showModal();
    d.querySelectorAll('input[name="pay-method"]').forEach(function(r){r.onchange=function(){sel=r.value}});
    d.querySelector('#pm-cancel').onclick=function(){d.close();try{d.remove()}catch(_){};reject(new Error(t('已取消')))};
    addDialogX(d,function(){d.close();try{d.remove()}catch(_){};reject(new Error(t('已取消')))});
    d.querySelector('#pm-ok').onclick=async function(){
      var btn=this;
      if(btn.__busy)return;btn.__busy=true;btn.disabled=true;btn.textContent=t('正在打开支付…');
      setTimeout(function(){if(d&&d.open){btn.__busy=false;btn.disabled=false;btn.textContent=t('确认支付')}},8000);
      d.close();try{d.remove()}catch(_){};
      try{var result=await action('checkout_order',{trade_no:tradeNo,payment_method:Number(sel)});payGuardMark(tradeNo);handlePayResult(result,tradeNo,win||null);resolve()}
      catch(e){reject(e)}
    };
  });
}
/* 支付结果统一处理：免费成功 / https 跳转 / 微信或二维码弹窗 + 轮询 */
function handlePayResult(result,tradeNo,win){
  var type=Number(result&&result.type);
  var data=result&&result.data;
  if(type===-1||data===true){notice(t('支付成功')+' · '+t('订单已完成支付'));portal.user=null;portal.subscription=null;portal.orders=null;portal.payment_methods=null;portal.coupons=null;portal.plans=null;Promise.all([loadStatus(),loadUserBrief(),ensureShop(true),loadPlans()]);return}
  var qr=result&&result.qr;
  var payUrl=(result&&(result.pay_url||result.url))||(typeof data==='string'?data:'');
  if(!qr&&payUrl&&/^https?:/i.test(String(payUrl))){if(win){try{win.location=payUrl}catch(_){win=null}}if(!win)try{window.open(payUrl,'_blank')}catch(_){}return}
  // 非跳转（扫码/空结果）：占位窗口没有可用跳转目标，关闭以免一直显示“正在准备支付”
  if(win){try{win.close()}catch(_){}}
  var wechat=!!qr||/^(weixin:|wechat)/i.test(String(payUrl||''));
  var pd=document.createElement('dialog');pd.innerHTML='<div class="dialog-body"><h2>'+(wechat?t('微信扫码支付'):t('扫码支付'))+'</h2><div class="muted" style="font-size:12px;margin-bottom:10px">'+t('订单 ')+esc(String(tradeNo))+'</div>'+(qr?'<img src="'+esc(qr)+'" style="width:220px;display:block;margin:0 auto;border-radius:8px">':'<p class="muted" style="text-align:center;font-size:13px">'+esc(payUrl||'')+'</p>')+(wechat?'<p class="muted" style="text-align:center;font-size:12px;margin-top:8px">'+t('请使用微信「扫一扫」完成支付')+'</p>':'')+'<div class="dialog-actions"><button class="btn sm secondary" id="pay-done">'+t('我已支付')+'</button></div></div>';
  document.body.appendChild(pd);pd.showModal();
  pd.querySelector('#pay-done').onclick=function(){pd.close();try{pd.remove()}catch(_){}};
  addDialogX(pd);
  pollOrder(tradeNo,pd);
}

/* ============ support ============ */
async function loadChatwoot(){
  try{
    // Open the tab synchronously so the popup blocker doesn't kill it after await.
    var win=null;try{win=window.open('about:blank','_blank')}catch(_){}
    showWinLoading(win,t('正在打开在线客服'));
    var res=await postJSON('/api/chatwoot/open',{});
    var chatURL=res&&res.url?res.url:'';
    if(!chatURL){if(win)try{win.close()}catch(_){};return}
    if(win){try{win.location=chatURL}catch(_){win=null}}
    if(!win)window.open(chatURL,'_blank');
  }catch(e){notice(e.message)}
}

/* ============ dev mode ============ */
var devEnabled=false;
/* 验证密码是否已设置为自定义值（/api/dev/status 的 has_password）。
   决定修改密码表单是否要求输入当前密码（后端在已设自定义密码时强制校验）。 */
var devHasPassword=false;
function bindBrandTaps(){
  var brand=$('brand'),taps=0,timer=null;
  brand.addEventListener('click',function(){
    taps++;clearTimeout(timer);
    timer=setTimeout(function(){taps=0},2500);
    if(taps>=5){taps=0;openDevDialog()}
  });
}
async function openDevDialog(){
  try{
    $('dev-dialog-title').textContent=t('验证模式');
    $('dev-dialog-body').innerHTML='<label>'+t('请输入验证密码')+'</label><input id="dev-password" type="password" autocomplete="off">';
    var dd=$('dev-dialog');dd.showModal();dd.__openedAt=Date.now();
  }catch(e){notice(e.message)}
}
async function confirmDev(){
  var p=$('dev-password').value;
  try{
    var res=await postJSON('/api/dev/verify',{password:p});
    if(!res||!res.ok){notice(t('密码错误'));return}
    devEnabled=true;
    try{localStorage.setItem('router_dev','1')}catch(_){}
    document.querySelectorAll('.dev-only').forEach(function(b){b.classList.remove('hidden')});
    loadStatus();
    $('dev-dialog').close();notice(t('验证模式已开启'));
  }catch(e){notice(e.message)}
}
async function loadDevStatus(){
  try{var s=await getJSON('/api/dev/status');$('dev-status').textContent=s.has_password?t('已设置自定义密码'):t('未设置自定义密码');devHasPassword=!!s.has_password;if($('dev-old-password'))$('dev-old-password').style.display=devHasPassword?'':'none'}catch(e){$('dev-status').textContent=e.message}
  // 系统信息卡片：填充 CPU/负载/内核/主机名/运行时长
  try{
    var r=await getJSON('/api/resources');
    $('sys-info').innerHTML='<div>'+esc(r.cpu_model||'-')+'<br>'+r.cpu_cores+' '+t('核心数')+' · '+t('负载')+' '+r.load1+' / '+r.load5+' / '+r.load15+'<br>'+esc(r.kernel||'')+' · '+esc(r.hostname||'')+'<br>'+t('运行时长')+' '+fmtUptime(r.uptime_s)+'</div>';
  }catch(e){$('sys-info').textContent=e.message}
}
function disableDev(){
  devEnabled=false;
  try{localStorage.removeItem('router_dev')}catch(_){}
  document.querySelectorAll('.dev-only').forEach(function(b){b.classList.add('hidden')});
  updateNavVisibility();
  loadStatus();
  notice(t('验证模式已关闭'));
}
function bindDevTools(){
  $('dev-save-password').onclick=async function(){try{var body={password:$('dev-new-password').value};if(devHasPassword)body.old_password=$('dev-old-password')?$('dev-old-password').value:'';await postJSON('/api/dev/password',body);$('dev-new-password').value='';if($('dev-old-password'))$('dev-old-password').value='';notice(t('验证密码已更新'));loadDevStatus()}catch(e){notice(e.message)}};
  $('dev-disable').onclick=function(){disableDev()};
  $('dev-test-notice').onclick=function(){notice(t('这是一条测试消息'))};
  $('dev-test-log').onclick=function(){var l=$('logs-box');l.dataset.bound='1';for(var i=0;i<50;i++)appendLog({time:new Date().toISOString(),level:'info',message:t('测试日志 ')+i})};
}
function bindDevFilters(){
  [['conn-search','input','connections','search'],['conn-network','change','connections','network'],['request-search','input','requests','search'],['request-network','change','requests','network'],['log-search','input','logs','search'],['log-level','change','logs','level']].forEach(function(binding){
    var el=$(binding[0]);if(!el)return;
    el.addEventListener(binding[1],function(){
      devFilters[binding[2]][binding[3]]=el.value;
      if(binding[2]==='connections')renderConnections(devTelemetry.connections);
      else if(binding[2]==='requests')renderRequests(devTelemetry.connections);
      else renderLogs(devTelemetry.logs);
    });
  });
}

/* ============ connections / requests (dev) ============ */
var devPollTimer=null;
function startDevPoll(){clearInterval(devPollTimer);devPollTimer=setInterval(function(){if(!devEnabled)return;try{loadConnections()}catch(_){}},2000)}
function stopDevPoll(){if(devPollTimer){clearInterval(devPollTimer);devPollTimer=null}}
async function loadConnections(){
  try{
    var t=await getJSON('/api/telemetry');
    devTelemetry.connections=t.connections||[];devTelemetry.logs=t.logs||[];
    renderConnections(devTelemetry.connections);renderRequests(devTelemetry.connections);
    if(t.logs&&t.logs.length){renderLogs(devTelemetry.logs)}
  }catch(e){$('connections').innerHTML='<div class="empty">'+esc(e.message)+'</div>'}
}
/* 连接目标：host 优先，IP 回退，附带端口；避免显示 "-" */
function targetOf(m){
  var h=String((m&&(m.host||m.destinationIP))||'');
  if(!h)return '-';
  var p=m&&m.destinationPort;p=String(p||'');
  return h+(p?':'+p:'');
}
/* 来源设备：透明代理下就是哪台局域嘷机器在用（sourceIP）。 */
function sourceOf(m){
  var ip=String((m&&(m.sourceIP||m.sourceAddress))||'');
  if(!ip)return '-';
  var p=String((m&&m.sourcePort)||'');
  return p?ip+':'+p:ip;
}
/* 出口链路：chains 是「内→外」，第一项才是真正跑的节点，后面是外层分组。
   之前取最后一项，于是只看得到分组名、看不到分组里的具体节点。 */
function chainOf(c){
  var ch=((c&&c.chains)||[]).map(function(x){return String(x==null?'':x)}).filter(function(x){return x!==''});
  if(!ch.length)return '-';
  return ch.slice().reverse().join(' → ');
}
function renderConnections(conns){
  var source=conns||[];
  devFilters.connections.network=refreshFilterOptions('conn-network',source.map(networkOf),'全部网络');
  var rows=filterConnections(source,'connections');
  $('conn-count').textContent=rows.length?t('共 ')+rows.length+t(' 条'):'';
  filterCount('conn-filter-count',rows.length,source.length);
  $('connections').innerHTML='<table class="table"><thead><tr><th>'+t('来源')+'</th><th>'+t('目标')+'</th><th>'+t('节点')+'</th><th>'+t('网络')+'</th><th>'+t('上传')+'</th><th>'+t('下载')+'</th><th>'+t('开始时间')+'</th></tr></thead><tbody>'+(rows.map(function(c){
    return '<tr><td class="mono">'+esc(sourceOf(c.metadata))+'</td><td class="mono">'+esc(targetOf(c.metadata))+'</td><td>'+esc(chainOf(c))+'</td><td>'+esc(c.metadata&&c.metadata.network||'-')+'</td><td>'+fmtBytes(c.upload||0)+'</td><td>'+fmtBytes(c.download||0)+'</td><td>'+dateText(c.start||'')+'</td></tr>';
  }).join(''))+'</tbody></table>'+(rows.length?'':'<div class="empty">'+t('暂无活动连接')+'</div>');
}
function renderRequests(conns){
  var source=conns||[];
  devFilters.requests.network=refreshFilterOptions('request-network',source.map(networkOf),'全部网络');
  var filtered=filterConnections(source,'requests');
  var byHost={};
  filtered.forEach(function(c){
    var m=c.metadata||{};
    /* 按「来源设备 + 目标」聚合：同一个目标被不同的机器访问要分开看。 */
    var src=sourceOf(m);
    var h=targetOf(m);
    var key=src+'|'+h;
    var e=byHost[key]||(byHost[key]={source:src,host:h,chain:chainOf(c),count:0,upload:0,download:0,start:c.start||''});
    e.count++;e.upload+=Number(c.upload)||0;e.download+=Number(c.download)||0;
  });
  var rows=Object.keys(byHost).map(function(k){return byHost[k]});
  filterCount('request-filter-count',filtered.length,source.length);
  $('requests').innerHTML=rows.length?'<table class="table"><thead><tr><th>'+t('来源')+'</th><th>'+t('目标')+'</th><th>'+t('节点')+'</th><th>'+t('连接次数')+'</th><th>'+t('上传')+'</th><th>'+t('下载')+'</th><th>'+t('开始时间')+'</th></tr></thead><tbody>'+
    rows.map(function(r){return '<tr><td class="mono">'+esc(r.source)+'</td><td class="mono">'+esc(r.host)+'</td><td>'+esc(r.chain||'-')+'</td><td>'+r.count+'</td><td>'+fmtBytes(r.upload)+'</td><td>'+fmtBytes(r.download)+'</td><td>'+dateText(r.start)+'</td></tr>'}).join('')+'</tbody></table>':'<div class="empty">'+t('暂无请求记录')+'</div>';
}
async function loadRequests(){
  try{var t=await getJSON('/api/telemetry');devTelemetry.connections=t.connections||[];devTelemetry.logs=t.logs||[];renderRequests(devTelemetry.connections)}
  catch(e){$('requests').innerHTML='<div class="empty">'+esc(e.message)+'</div>'}
}
function loadLogs(){var box=$('logs-box');box.dataset.bound='1';renderLogs(devTelemetry.logs)}
var resourcesTimer=null;
function fmtUptime(s){s=Number(s)||0;if(s<=0)return '-';var d=Math.floor(s/86400),h=Math.floor(s%86400/3600),m=Math.floor(s%3600/60);if(d)return d+t('天')+' '+h+t('小时');if(h)return h+t('小时')+' '+m+t('分钟');return m+t('分钟')}
function resourceCard(title,html){return '<div class="card"><h2>'+t(title)+'</h2><div style="font-size:13px;line-height:1.7">'+html+'</div></div>'}
/* 上下布局：label 小字一行，值一行 */
function resourceRow(label,value){return '<div style="margin-top:6px"><span class="muted" style="font-size:11px;display:block">'+label+'</span><span style="display:block">'+value+'</span></div>'}
async function loadResources(){
  var box=$('resources');if(!box)return;
  try{
    var r=await getJSON('/api/resources');
    var conns=devTelemetry.connections||[];
    // CPU 与内存并排一行（自适应，窄屏自动换行）；其余卡片上下堆叠
    var top='<div class="dash-cards">';
    top+=resourceCard('CPU', resourceRow(t('型号'),esc(r.cpu_model||'-'))+resourceRow(t('核心数'),r.cpu_cores)+resourceRow(t('负载 1/5/15'),r.load1+' / '+r.load5+' / '+r.load15));
    top+=resourceCard('内存', resourceRow(t('已用 / 共'),fmtSize(r.memory_used_mb)+' / '+fmtSize(r.memory_total_mb)));
    top+='</div>';
    var rest='';
    rest+=resourceCard('存储', resourceRow(t('路径'),'<span class="mono">'+esc(r.disk_path||'/')+'</span>')+resourceRow(t('已用 / 总量'),fmtSize(r.disk_used_mb)+' / '+fmtSize(r.disk_total_mb)));
    rest+=resourceCard('系统', resourceRow(t('内核'),esc(r.kernel||'-'))+resourceRow(t('主机名'),esc(r.hostname||'-'))+resourceRow(t('平台'),esc(r.go_os)+'/'+esc(r.go_arch))+resourceRow(t('运行时长'),fmtUptime(r.uptime_s)));
    rest+=resourceCard('代理', resourceRow(t('活动连接'),'<strong>'+conns.length+'</strong>'));
    var ifaces=(r.ifaces||[]).map(function(iface){return resourceRow(esc(iface.name)+(iface.mac?' ('+esc(iface.mac)+')':''),'<span class="mono">'+esc((iface.ips||[]).join(' · '))+'</span>')}).join('');
    rest+=resourceCard('网络接口',ifaces||resourceRow('-','-'));
    box.innerHTML=top+rest;
  }catch(e){box.innerHTML='<div class="empty">'+esc(e.message)+'</div>'}
}

/* ============ init ============ */
function init(){
  bindBrandTaps();bindDevTools();bindDevFilters();
  // dev flag restore
  try{if(localStorage.getItem('router_dev')==='1'){devEnabled=true;document.querySelectorAll('.dev-only').forEach(function(b){b.classList.remove('hidden')})}}catch(_){}
  document.querySelectorAll('.nav-item[data-view]').forEach(function(b){
    b.onclick=function(){setView(b.dataset.view)}
  });
  // Sidebar support entry opens the Chatwoot support chat directly in the browser.
  var supportNav=document.querySelector('.nav-item[data-view="support"]');
  if(supportNav)supportNav.onclick=function(){loadChatwoot()};
  $('btn-lang').onclick=function(){
    var next=currentLang()==='en'?'zh':'en';
    try{localStorage.setItem('router_lang',next)}catch(_){}
    location.reload();
  };
  if($('btn-refresh'))$('btn-refresh').onclick=function(){refreshSub()};
  $('btn-logout').onclick=async function(){try{await postJSON('/api/logout',{});CSRF='';try{localStorage.removeItem('router_csrf')}catch(_){};loadStatus()}catch(e){notice(e.message)}};
  $('lg-submit').onclick=function(){
    var email=$('lg-email').value.trim(),p=$('lg-password').value;
    if(!email||!p){notice(t('请输入邮箱和密码'));return}
    doLogin(email,p).catch(function(e){notice(e.message);loadStatus()});
  };
  ['lg-email','lg-password'].forEach(function(id){
    var el=$(id);if(el)el.addEventListener('keydown',function(e){if(e.key==='Enter'){$('lg-submit').click()}});
  });
  ['fg-email','fg-code','fg-password','fg-confirm'].forEach(function(id){
    var el=$(id);if(el)el.addEventListener('keydown',function(e){if(e.key==='Enter'){$('fg-submit').click()}});
  });
  ['rg-user','rg-password','rg-confirm','rg-invite','rg-code'].forEach(function(id){
    var el=$(id);if(el)el.addEventListener('keydown',function(e){if(e.key==='Enter'){$('rg-submit').click()}});
  });
  $('lg-goto-register').onclick=function(){$('login-card').classList.add('hidden');$('register-card').classList.remove('hidden');$('forget-card').classList.add('hidden');$('login-title').textContent=t('注册')};
  $('lg-goto-forget').onclick=function(){$('login-card').classList.add('hidden');$('register-card').classList.add('hidden');$('forget-card').classList.remove('hidden')};
  $('rg-goto-login').onclick=function(){$('register-card').classList.add('hidden');$('login-card').classList.remove('hidden')};
  $('fg-goto-login').onclick=function(){$('forget-card').classList.add('hidden');$('login-card').classList.remove('hidden')};
  $('rg-send-code').onclick=function(){sendCode(true)};
  $('fg-send-code').onclick=function(){sendCode(false)};
  $('rg-submit').onclick=function(){
    var user=$('rg-user').value.trim(),suffix=$('rg-suffix').value,email=user+'@'+suffix;
    var p=$('rg-password').value,c=$('rg-confirm').value;
    if(p!==c){notice(t('两次密码不一致'));return}
    postJSON('/api/register',{email:email,password:p,invite_code:$('rg-invite').value.trim(),email_code:$('rg-code').value.trim()}).then(function(){
      notice(t('注册成功，请登录'));$('register-card').classList.add('hidden');$('login-card').classList.remove('hidden');$('lg-email').value=email;
    }).catch(function(e){notice(e.message)});
  };
  $('fg-submit').onclick=function(){
    var p=$('fg-password').value,c=$('fg-confirm').value;
    if(p!==c){notice(t('两次密码不一致'));return}
    postJSON('/api/forget',{email:$('fg-email').value.trim(),password:p,email_code:$('fg-code').value.trim()}).then(function(){
      notice(t('密码已重置，请登录'));$('forget-card').classList.add('hidden');$('login-card').classList.remove('hidden');
    }).catch(function(e){notice(e.message)});
  };
  function sendCode(isForget){
    var email=isForget?$('fg-email').value.trim():($('rg-user').value.trim()+'@'+$('rg-suffix').value);
    postJSON('/api/send-email-verify',{email:email,is_forget:isForget}).then(function(){notice(t('验证码已发送'))}).catch(function(e){notice(e.message)});
  }
  // mode buttons
  document.querySelectorAll('#mode-seg button').forEach(function(b){
    b.onclick=async function(){try{await postJSON('/api/mode',{mode:b.dataset.mode});curMode=b.dataset.mode;document.querySelectorAll('#mode-seg button').forEach(function(x){x.classList.toggle('active',x===b)});notice(t('模式已应用'));await loadGroups();loadSystemInfo();loadDetect();loadConnectivity()}catch(e){notice(e.message)}}
  });
  $('btn-theme').onclick=toggleTheme;
  $('btn-accent').onclick=openAccentPicker;
  $('switch-node-btn').onclick=openNodePicker;
  $('net-detect-refresh').onclick=function(){loadDetect()};
  $('conn-check-refresh').onclick=function(){loadConnectivity()};
  var spo=$('speed-proxy-only');
  if(spo){spo.checked=speedProxyOnly();spo.addEventListener('change',function(){try{localStorage.setItem('router_speed_proxy_only',spo.checked?'1':'0')}catch(_){};loadTelemetry()})}
  $('proxy-toggle').onchange=async function(){try{await postJSON('/api/proxy-enabled',{enabled:$('proxy-toggle').checked,ipv4:!!($('proxy-ipv4')&&$('proxy-ipv4').checked),ipv6:!!($('proxy-ipv6')&&$('proxy-ipv6').checked)});notice($('proxy-toggle').checked?t('代理已开启'):t('代理已关闭'));await loadStatus()}catch(e){notice(e.message);$('proxy-toggle').checked=!$('proxy-toggle').checked}};
  if($('proxy-ipv4'))$('proxy-ipv4').onchange=async function(){try{await postJSON('/api/proxy-enabled',{enabled:$('proxy-toggle').checked,ipv4:$('proxy-ipv4').checked,ipv6:$('proxy-ipv6').checked});notice(t('IPv4 ')+($('proxy-ipv4').checked?t('代理已开启'):t('代理已关闭')));await loadStatus()}catch(e){notice(e.message);$('proxy-ipv4').checked=!$('proxy-ipv4').checked}};
  if($('proxy-ipv6'))$('proxy-ipv6').onchange=async function(){try{await postJSON('/api/proxy-enabled',{enabled:$('proxy-toggle').checked,ipv4:$('proxy-ipv4').checked,ipv6:$('proxy-ipv6').checked});notice(t('IPv6 ')+($('proxy-ipv6').checked?t('代理已开启'):t('代理已关闭')));await loadStatus()}catch(e){notice(e.message);$('proxy-ipv6').checked=!$('proxy-ipv6').checked}};
  if($('q-restart-core'))$('q-restart-core').onclick=async function(){
    if(!confirm(t('重启内核将短暂中断代理连接，确认？')))return;
    try{
      $('q-restart-core').disabled=true;
      await postJSON('/api/dev/restart-core',{});
      notice(t('内核已重启，新设置生效'));
      setTimeout(loadStatus,5000);
    }catch(e){notice(e.message)}
    finally{$('q-restart-core').disabled=false}
  };
  if($('q-check-update'))$('q-check-update').onclick=function(){refreshSub()};
  $('shop-coupons').onclick=function(){closeAllSlides();ensureShop().then(function(){showCoupons()})};
  $('checkin-lucky').onclick=async function(){
    var v=await luckyCheckinDialog();if(!v)return;
    try{var r=await action('checkin',{checkin_type:2,input:v});notice((r&&r.message)||t('签到成功'));await Promise.all([loadUserBrief(),ensureShop(true)])}catch(e){notice(e.message)}
  };
  $('user-logout').onclick=async function(){try{await postJSON('/api/logout',{});CSRF='';try{localStorage.removeItem('router_csrf')}catch(_){};loadStatus()}catch(e){notice(e.message)}};
  $('open-devices').onclick=function(){closeAllSlides();openSubView('devices-card',t('设备管理'))};
  $('open-security').onclick=openSecurityFlow;
  document.querySelectorAll('[data-tile]').forEach(function(b){
    b.onclick=function(){var key=b.dataset.tile;closeAllSlides();
      if(key==='wallet')showWallet();
      else if(key==='orders')showOrders();
      else if(key==='invite')showInvite();
      else if(key==='traffic')openSubView('traffic-card',t('流量明细'));
      else if(key==='tickets')openSubView('tickets-card',t('我的工单'));
      else if(key==='unlock')openSubView('unlock-card',t('节点解锁检测'));
      else if(key==='website')openWebsite();
      else if(key==='join')openJoinGroup();
      else if(key==='knowledge')openKnowledgeView();
      else if(key==='toolbox')openToolbox();
      else if(key==='update')openCheckUpdate();
    };
  });
  $('unlock-refresh').onclick=function(){loadUnlock()};
  $('checkin').onclick=async function(){try{var r=await action('checkin',{checkin_type:1});notice((r&&r.message)||t('签到成功'));await Promise.all([loadUserBrief(),ensureShop(true)])}catch(e){notice(e.message)}};
  $('checkin-quota').onclick=async function(){try{var r=await action('checkin',{checkin_type:2,input:$('checkin-input').value.trim()});notice((r&&r.message)||t('签到成功'));await Promise.all([loadUserBrief(),ensureShop(true)])}catch(e){notice(e.message)}};
  $('redeem').onclick=async function(){try{await action('redeem_giftcard',{giftcard:$('giftcard').value.trim()});notice(t('兑换成功'));await Promise.all([loadUserBrief(),ensureShop(true)])}catch(e){notice(e.message)}};
  $('new-period').onclick=function(){startNewPeriodFlow()};
  $('renew-plan').onclick=function(){renewPlan()};
  $('reset-traffic').onclick=function(){resetTrafficFlow()};
  $('ticket-new').onclick=function(){newTicketPanel()};
  $('ticket-refresh').onclick=function(){loadPortal()};
  $('save-settings').onclick=async function(){try{await action('update_user',{auto_renewal:$('auto-renewal').checked?1:0,remind_expire:$('remind-expire').checked?1:0,remind_traffic:$('remind-traffic').checked?1:0});
    // 乐观更新本地用户状态（面板回读可能滞后），立即反映保存结果
    portal.user=Object.assign({},portal.user,{auto_renewal:$('auto-renewal').checked?1:0,remind_expire:$('remind-expire').checked?1:0,remind_traffic:$('remind-traffic').checked?1:0});
    renderAccount();notice(t('设置已保存'))}catch(e){notice(e.message)}};
  $('open-chatwoot').onclick=function(){loadChatwoot()};
  $('notice-banner').onclick=openNoticeDialog;
  addDialogX($('notice-dialog'),function(){$('notice-dialog').close()});
  addDialogX($('payment-dialog'),function(){$('payment-dialog').close()});
  addDialogX($('dev-dialog'),function(){$('dev-dialog').close()});
  $('dev-confirm').onclick=confirmDev;
  loadGuestConfig();
  applyTheme();
  // 检测卡片：进入仪表盘立刻把**所有行**渲染出来（值留置灰的 "-"），探测结果
  // 随后填入。以前卡片初始是个转圈图标、重测时又整块换成「检测中…」，而探测
  // 本身最长 12~30 秒 —— 用户看到的就是「一直转圈然后突然出结果」。
  renderDetectSkeleton();
  renderConnectivitySkeleton();
  // 首屏看门狗：body.boot 会隐藏登录界面（CSS body.boot #view-login>div），
  // 只等 /api/status 解除；实测首访该接口可到 ~1s（慢网更久，超时上限 15s），
  // 期间所有按钮都点不了。800ms 后无条件放行 UI，状态到了再更新控件。
  setTimeout(function(){try{document.body.classList.remove('boot')}catch(_){}},800);
  loadStatus().then(function(){telemetryPoll.start();loadGroups();systemInfoPoll.start();setTimeout(loadDetect,3000);setTimeout(loadConnectivity,3500);liveQuotaPoll.start();if(state.loggedIn){loadPlans();loadUserBrief();setTimeout(checkSubscriptionReminder,2000)}});	applyI18n();
  /* 实时刷新：仪表盘可见时每 60 秒静默重跑网络检测/访问检查（OpenClash 式） */
  setInterval(function(){
    var v=$('view-dashboard');
    if(v&&v.classList.contains('active')){loadDetect(true);loadConnectivity(true)}
  },60000);
}

/* ============ i18n (zh / en) ============ */
/* The HTML template is written in Chinese; I18N_EN translates zh source
   strings into English. t() is used for dynamically rendered strings so
   they follow the selected language. In zh mode no translation is applied. */
var I18N_EN = {
  '局域网域名':'LAN domains',
  '域名解析':'Domain overrides',
  '把域名指向局域网 IP，设备配公共 DNS 也生效':'Point a domain at a LAN IP; works even when the device uses a public DNS',
  '局域网域名解析':'LAN domain overrides',
  '每行一条，格式：域名 IP（示例：router.lan 192.168.1.1）。保存后立即生效，无需重启内核。':'One entry per line: domain IP (e.g. router.lan 192.168.1.1). Applies immediately; no core restart.',
  '支持精确域名或 *.域名 通配；删除对应行即取消该条。':'Exact names and *.domain wildcards are supported; delete a line to remove it.',
  '格式不对（需要「域名 IP」）：':'Bad line (expected "domain IP"): ',
  '域名解析已保存':'Domain overrides saved',
  '仪表盘':'Dashboard','商店':'Shop','用户中心':'User','支持':'Support','验证':'Verification',
  '连接':'Connections','请求':'Requests','工具':'Tools','日志':'Logs','资源':'Resources',
  '检测中':'Checking…','内核':'Core','刷新':'Refresh','退出':'Logout',
  '登录':'Sign in','邮箱':'Email','密码':'Password','注册':'Register','忘记密码':'Forgot password',
  '邮箱前缀':'Email username','后缀':'Domain','密码（至少':'Password (min ','位）':')','确认密码':'Confirm password',
  '邀请码（可选/必填）':'Invite code','邮箱验证码':'Email code','发送':'Send','返回登录':'Back to sign in',
  '新密码（至少 8 位）':'New password (min 8)','确认新密码':'Confirm new password','重置密码':'Reset password',
  '开始':'Start','修改密码':'Change password','修改登录密码':'Change the sign-in password','更换邮箱':'Change email','更换绑定邮箱（需邮箱验证码）':'Change the bound email (verification code required)','重置安全密码':'Reset security password','重置安全相关设置（将退出所有会话）':'Resets security settings and signs out all sessions','当前密码':'Current password','密码长度不足':'Password too short','密码修改成功，请重新登录':'Password changed; please sign in again','新邮箱':'New email','发送验证码':'Send code','请输入正确的邮箱':'Please enter a valid email','请输入邮箱和验证码':'Enter email and code','邮箱已更新':'Email updated','此操作将重置安全相关设置并退出所有已登录会话，请谨慎操作。':'This resets security-related settings and signs out all sessions. Proceed with caution.','确认重置':'Confirm reset','安全密码已重置，请重新登录':'Security password reset; please sign in again','输入要获得的流量大小（如 100MB / 2GB）':'Enter the traffic amount to claim (e.g. 100MB / 2GB)','邮箱验证码':'Email code',
  '账户':'Account','剩余流量':'Remaining','订阅流量':'Subscription traffic','实时速度':'Speed','代理状态':'Proxy status','代理控制':'Proxy control',  '简单':'Simple','分流':'Split','全局':'Global','开启':'On','策略组':'Groups','正在加载':'Loading…',
  '公告':'Announcements','加载中…':'Loading…','套餐商店':'Plans','优惠码':'Coupon','正在加载套餐':'Loading plans',
  '账户概览':'Account overview','自动续费':'Auto renew','到期提醒':'Expiry reminder','流量提醒':'Traffic reminder',
  '保存设置':'Save','账户操作':'Account actions','签到流量（可选 MB/GB）':'Check-in traffic','签到':'Check in',
  '礼品卡':'Gift card','兑换':'Redeem','提前开启周期':'Start period ahead','设备':'Devices','工单':'Tickets',
  '新工单主题':'New ticket subject','优先级':'Priority','低':'Low','中':'Medium','高':'High','内容':'Message',
  '提交工单':'Submit ticket','流量明细':'Traffic details','节点解锁检测':'Unlock check',
  '选择服务筛选支持解锁的节点（数据来自面板检测）':'Filter nodes by service','单选':'Single','多选':'Multiple','全部':'All','流媒体':'Streaming','流媒体 / AI':'Streaming / AI','暂无解锁检测数据':'No unlock data',
  '邀请好友赚佣金':'Invite friends & earn commission','已注册用户':'Registered users','有效佣金':'Valid commission','确认中的佣金':'Pending commission','佣金比例':'Commission rate','可用佣金':'Available commission','我的邀请码':'My invite codes','生成':'Generate','暂无邀请码':'No invite codes','邀请记录':'Invite records','暂无邀请记录':'No invite records','佣金':'Commission','暂无请求记录':'No request records','连接次数':'Connections','全屏':'Fullscreen','退出全屏':'Exit fullscreen',
  '待回复':'Awaiting reply','已关闭':'Closed','关闭工单':'Close ticket','确认关闭该工单？关闭后不可再回复。':'Close this ticket? You cannot reply after closing.','工单已关闭':'Ticket closed','请输入回复内容':'Please enter a reply','删除':'Delete','重试':'Retry','订单 ':'Order ',' 尚未支付，无法重复购买。':' is unpaid; you cannot buy again.',
  '在线客服与知识库':'Support & knowledge','客服与知识库将在浏览器新标签页中打开':'Opens in a new tab',
  '在线客服':'Live chat','知识库':'Knowledge base','知识库文章':'Knowledge articles','活动连接':'Active connections',
  '请求记录':'Requests','最近连接元数据':'Recent connections','验证模式':'Verification mode',
  '修改验证密码':'Change verification password','保存':'Save','系统信息':'System info','测试':'Test',
  '安装进度':'Installation progress','立即更新':'Update now','安装脚本':'Install script','安装日志':'Install log',
  '正在安装…':'Installing…','更新完成':'Update finished','更新失败':'Update failed','暂无更新记录':'No update record yet',
  '刷新页面':'Reload page','复制日志':'Copy log','日志已复制':'Log copied','等待安装脚本输出…':'Waiting for script output…',
  '结束':'End','退出码':'Exit code','运行中':'Running',
  '服务正在重启，请稍候…安装脚本会自行完成剩余步骤。':'The service is restarting, please wait… the install script will finish the remaining steps.',
  '安装进行中：安装脚本可能会重启本服务，页面暂时失去响应属正常现象，请勿断电。':'Installing: the script may restart this service. A brief page outage is normal — do not power off.',
  '更新完成，建议刷新页面确认版本。':'Update finished. Reload the page to confirm the version.',
  '更新未成功：请复制下方日志反馈，我们会据此排查。':'The update failed. Please copy the log below and report it so we can investigate.',
  '还没有安装记录。':'No update has been run yet.',
  '确认开始更新？安装过程中代理会短暂中断。':'Start the update? Proxying will be interrupted briefly.',
  '无法开始更新：':'Cannot start the update: ','已有更新正在进行':'An update is already running',
  '面板未提供安装脚本地址':'The panel did not provide an install script URL',
  '安装脚本地址不合法（需 http/https）':'Invalid install script URL (http/https only)',
  '更新会下载上面这个脚本并执行它，效果与你手动运行脚本完全一样；安装过程会实时显示，失败时可直接复制日志反馈。':'The update downloads and runs the script above — exactly the same as running it yourself. Progress is shown live; if it fails you can copy the log and report it.',
  '面板未提供安装脚本地址，请到面板查看升级方式。':'The panel did not provide an install script URL; check the upgrade instructions there.',
  '发送测试消息':'Send test message','生成测试日志':'Generate test logs','内核日志':'Core logs','暂无日志':'No logs',
  '资源状态':'Resources','工单详情':'Ticket detail','回复':'Reply','关闭':'Close','发起支付':'Checkout',
  '继续支付':'Continue payment','取消':'Cancel','确认':'Confirm','请输入验证密码':'Enter verification password',
  '暂无公告':'No announcements','公告加载失败：':'Failed to load: ','暂无可选策略组':'No groups',
  '内核策略暂不可用':'Groups unavailable','余额':'Balance','佣金余额':'Commission','流量总额':'Total traffic',
  '设备上限':'Device limit','到期时间':'Expires','注册时间':'Registered','设备':'Device','解绑':'Unbind',
  '暂无绑定设备':'No bound devices','主题':'Subject','状态':'Status','更新时间':'Updated','查看':'View',
  '暂无工单':'No tickets','日期':'Date','上行':'Up','下行':'Down','倍率':'Ratio','暂无流量记录':'No traffic records',
  '节点':'Node','流媒体':'Media','暂无匹配节点':'No matching nodes','暂无消息':'No messages','暂不可购':'Not available',
  '购买':'Buy','暂无可购套餐':'No plans','选择周期':'Choose period','订单 ':'Order ','默认':'Default',
  '正在等待支付…':'Waiting for payment…','请使用对应客户端扫码支付':'Scan with payment app','打开':'Open',
  '暂无知识库文章':'No articles','暂无活动连接':'No connections','目标':'Target','网络':'Network','搜索目标、网络、规则':'Search target, network, or rule','搜索时间、级别、内容':'Search time, level, or message','网络筛选':'Network filter','日志级别':'Log level','全部网络':'All networks','全部级别':'All levels','显示 ':'Showing ',' / ':' / ','仅代理':'Proxy only','Web':'Web','内核':'Core','已用':'Used','共':'Total','客户端':'Client','其他':'Other','型号':'Model','核心数':'Cores','负载 1/5/15':'Load 1/5/15','已用 / 共':'Used / Total','路径':'Path','已用 / 总量':'Used / Total','平台':'Platform','核心数':'Cores','负载':'Load','存储':'Storage','系统':'System','运行时长':'Uptime','网络接口':'Interfaces','天':'d','小时':'h','分钟':'m','CPU':'CPU','活动连接':'Active connections',
  '上传':'Upload','下载':'Download','开始时间':'Started','来自内核资源监控（开发中，请查看日志页）':'Core resources',
  '该套餐暂不可购':'Plan not available',
  '确认密码':'Confirm password','登录成功':'Signed in','注册成功，请登录':'Registered, sign in',
  '密码已重置，请登录':'Password reset, sign in','验证码已发送':'Code sent','节点已切换':'Node switched',
  '模式已应用':'Mode applied','代理已开启':'Proxy enabled','代理已关闭':'Proxy disabled','设置已保存':'Settings saved',
  '工单已提交':'Ticket submitted','已回复':'Replied','兑换成功':'Redeemed','已提前开启周期':'Period started early','我知道了':'I understand','提前开启下月成功':'Next month period activated successfully','您的流量尚未用完，无法提前开启下月流量周期':'Your traffic is not used up yet; cannot activate the next period ahead','剩余订阅时长不足，无法提前开启下月流量周期':'Not enough subscription time left to activate the next period ahead','当前不支持提前开启流量周期':'Activating a period ahead is not supported','点击「我知道了」将会扣除一个自然计费月的订阅时长，并重置您的当前已使用流量。':'Clicking "I understand" deducts one natural billing month and resets your current used traffic.','若剩余订阅时长不足一个自然计费月，则无法使用此功能。':'This feature is unavailable when less than one natural billing month remains.','建议订阅时长不足 2 个月的不要使用此功能，避免扣除时长后立即到期！':'Not recommended with less than 2 months left — avoid immediate expiry after deduction!',
  '提前开启流量周期的意思是：立即结束当前流量周期，开始下一个流量周期，不必等到自动重置日。':'Starting the traffic period ahead means ending the current period immediately and beginning the next one without waiting for the automatic reset day.',
  '提前开启后，到期日先减 1 个自然月，再把日期调整到操作当天，流量重置日也会随之更新。':'After starting ahead, the expiry date is first moved back by one calendar month, then set to the day of the operation; the traffic reset day is updated accordingly.',
  '确认后，系统会同时执行以下操作：':'Once confirmed, the system will:',
  '1. 到期日先减 1 个自然月，再把日期改成今天；':'1. Move the expiry date back by one calendar month, then set the day to today;',
  '2. 清零本周期已使用的流量，并按新周期重新计算可用流量。':'2. Clear the traffic used in this period and recalculate the available traffic for the new period.',
  '本次操作不额外收费，消耗的是您已购买的订阅时长。':'This operation is free and consumes the subscription time you have already purchased.',
  '操作一经确认立即生效，无法撤销，已扣除的订阅时长不予退还，请确认后再执行。':'This takes effect immediately and cannot be undone; the deducted subscription time is not refundable. Please confirm before proceeding.',
  '您当前的订阅有效期还剩约':'Your current subscription has about',
  ' 个月。':' month(s) left.',
  '确认无误请点击「我知道了」立即执行。':'If this is correct, click "I understand" to proceed.',
  '您的订阅有效期不足':'Your subscription has less than',
  ' 个月。为避免扣除时长后订阅立即到期，系统已禁用此功能，请先续费订阅。':' month(s) left. To avoid immediate expiry after deduction, this feature is disabled; please renew first.',
  '签到成功':'Checked in','设备已解绑':'Device unbound',
  /* dynamic / status strings */
  '未登录':'Not signed in','未连接':'Offline','站点就绪':'Ready','站点未配置':'Not configured',
  '运行中':'Running','已关闭':'Off','已登录 · ':'Signed in · ',' 个策略组':' groups',' · 当前：':' · Current: ',
  '注册规则：':'Sign-up rules: ','邮箱验证':'Email verify','邀请码必填':'Invite required','注册已关闭':'Registration closed','、':', ','到期 ':'Expires ',
  '您的订阅已过期，续费后即可继续使用。':'Your subscription has expired. Renew it to continue.',
  '您的流量已用完，续费后即可继续使用。':'Your traffic has been used up. Renew it to continue.',
  '订阅将于 {days} 天后到期，请及时续费。':'Your subscription expires in {days} days. Please renew in time.',
  '流量已使用 {pct}%，请关注剩余用量。':'{pct}% of your traffic has been used. Please watch your remaining data.',
  '无法读取站点配置：':'Failed to load site config: ','请输入邮箱和密码':'Enter email and password',
  '两次密码不一致':'Passwords do not match','两次输入的密码不一致':'Passwords do not match',
  '无法获取授权地址':'Unable to get auth URL','已刷新':'Refreshed','未获取订单号':'No order number',
  '套餐已开通，订阅已刷新':'Plan activated, subscription refreshed','订单状态：':'Order status: ',
  '这是 一条测试消息':'This is a test message','测试日志 ':'Test log ','已设置自定义密码':'Custom password set','测速':'Test',
  '未设置自定义密码':'No custom password set','设置验证密码':'Set verification password',
  '密码':'Password','再输入一次':'Enter again','验证模式已开启':'Verification mode enabled','退出验证模式':'Exit verification mode','验证模式已关闭':'Verification mode disabled',
  '验证密码已更新':'Verification password updated','共 ':'Total ',' 条':'','匹配 ':'Matched ','有解锁 ':'Unlocked ',
  '返回':'Back',
  '（本周期剩余解绑 ':' (unbinds left this period: ',' 次）':' times)','新建工单':'New ticket','请输入工单主题':'Please enter a subject','佣金划转至余额':'Transfer commission to balance','提现':'Withdraw','提现金额（元）':'Withdraw amount (CNY)','提现方式':'Method','未配置提现方式':'No withdrawal method configured','收款账号':'Account','申请提现':'Apply','请输入提现金额':'Enter an amount','请输入收款账号':'Enter the account','提现申请已提交':'Withdrawal request submitted','请输入转账金额':'Enter the transfer amount','佣金已划转':'Commission transferred','生成邀请码':'Generate code','邀请码已删除':'Invite code deleted','邀请码已生成':'Invite code generated','加入 Telegram 群组':'Join Telegram Group','复制绑定命令':'Copy bind command','绑定命令已复制':'Bind command copied','获取邮箱验证码':'Get email code','验证码已发送至邮箱，5 分钟内有效':'Code sent to email, valid for 5 minutes','绑定机器人 @':'Bind bot @','当前账号已绑定到 Telegram（ID：':'This account is bound to Telegram (ID: ','。是否解绑？':'). Unbind it?',
  '上传图片':'Upload image','图片上传失败':'Image upload failed','图片加载失败':'[Image failed to load]','图片':'Image','支持 JPG/PNG/GIF/WebP/BMP，将以内联图片插入（最多 5MB）':'Supports JPG/PNG/GIF/WebP/BMP, inserted inline (max 5MB)','请等待技术支持回复':'Please wait for technical support to reply','时间':'Time','类型':'Type','普通签到':'Standard check-in','剩余流量':'Remaining','暂无签到记录':'No check-in records','已绑定 Telegram':'Telegram bound','当前账号已绑定 Telegram（ID：':'This account is bound to Telegram (ID: ','）。是否解绑？':'). Unbind?','解绑成功':'Unbound','绑定机器人':'Bot','打开机器人发送':'Send to the bot:','请先关注并联系客服获取绑定机器人。':'Please contact support to get the bot first.','交流群组':'Community group','我的邀请码':'My invite codes','未使用':'Unused','已使用':'Used','复制链接':'Copy link','复制邀请码':'Copy code','邀请记录':'Invite records','暂无邀请记录':'No invite records','已注册':'Registered','未注册':'Not registered','邮箱':'Email','充值金额':'Amount','自定义金额（元）':'Custom amount (CNY)','充值后请在支付方式页完成支付，余额将自动到账。':'Complete payment in the payment method step; balance arrives automatically.','请输入充值金额':'Please enter an amount','重置 UUID/Token 和密码，并退出所有会话':'Resets UUID/Token and password, signs out all sessions','重置安全将同时重置 UUID/Token 和登录密码，并退出所有已登录会话。请设置新密码。':'Resetting security resets UUID/Token and the login password, then signs out all sessions. Set a new password.',
  '退出登录':'Sign out','用户':'User','刷新订阅':'Refresh subscription','白天/黑夜':'Light / dark','Language / 语言':'Language / 语言','在线客服 / Live chat':'Live chat / 在线客服','加入群组':'Join group','官网':'Website','解锁检测':'Unlock check','提醒设置':'Reminder settings','我的工单':'My tickets','检查更新':'Check for updates','检测中…':'Detecting…','正在验证登录状态…':'Verifying sign-in…','新密码（至少 4 位）':'New password (min 4 characters)','留空普通签到':'Leave empty for standard check-in','本次运行累计：下载':'Since core start: Download','核心启动至今的累计流量；重启内核或设备后清零':'Total since the core started (resets on core restart)','· 上传':' · Upload','密码错误':'Wrong password','已完成':'Completed','支付方式':'Payment method','存在未完成的订单，请到订单记录完成支付或取消后再购买。':'There is a pending order; complete or cancel it in order records before buying again.','确认 (':'Confirm (',
  '工单 #':'Ticket #','状态 ':'Status ','月付':'Monthly','季付':'Quarterly','半年付':'Semi-annual','年付':'Annual','两年付':'Two-year','三年付':'Three-year','一次性':'One-time','流量重置包':'Traffic reset pack','充值':'Top-up','套餐':'Plan','订单号：':'Order No: ','下单时间：':'Ordered: ','待支付':'Pending payment','充值中':'Recharging','已退款':'Refunded','查看订单记录':'View order records','存在未完成的订单':'Pending order exists','尚未支付，无法重复购买。':'is unpaid and cannot be re-ordered.','本客户端不会自动取消或替换未支付订单。':'This client will not auto-cancel or replace the pending order.','订单 ':'Order ','订单详情':'Order details','取消订单':'Cancel order','金额':'Amount','周期':'Period','状态':'Status','仅在尚未支付时取消。支付回调可能晚到，是否继续？':'Cancel only before payment. Payment callback may arrive late. Continue?',
  '重置':'Reset',' 台设备':' devices',
  '流量重置日剩':'Traffic resets in','天':'day(s)','优惠码（可选）':'Coupon (optional)','已用':'Used',
  '测速':'Test','测速中…':'Testing…','展开全部':'Show all','收起':'Collapse','未配置在线客服':'Support not configured',
  '优惠券':'Coupons','可用优惠券':'Available coupons','暂无可用优惠券':'No coupons available','复制':'Copy','已复制':'Copied',
  '运气签到':'Lucky check-in','设备管理':'Device management','账户安全':'Account security','请在套餐商店刷新订阅，或联系在线客服处理账户安全事项。':'Refresh subscription in shop, or contact support for account security.','请输入签到码':'Enter lucky check-in code',
  '查看订单历史':'View order history','查看流量使用':'View traffic usage','联系客服':'Contact support','访问官方网站':'Visit official website','加入交流群':'Join community group','查看余额':'View balance','邀请好友':'Invite friends','使用教程':'Guides','流媒体解锁':'Streaming unlock','设置与工具':'Settings & tools','检查新版本':'Check for updates','设置':'Settings','其他':'Other','语言':'Language','主题设置':'Theme','基本配置':'Basic config','高级配置':'Advanced config','应用设置':'App settings','关于':'About','颜色与明暗外观':'Colors & appearance','订阅与分流配置':'Subscription & routing','内核、网络与检测':'Core, network & diagnostics','代理、提醒与偏好':'Proxy, reminders & preferences','版本与账户信息':'Version & account info','验证工具与密码':'Verification tools & password','管理节点':'Manage nodes','外网 IP':'WAN IP','订阅':'Subscription','代理':'Proxy','提醒':'Reminders','开启代理':'Enable proxy','加载失败':'Load failed','未配置官网地址':'Website URL not configured','未配置群组链接':'Group link not configured','工单内容至少':'Ticket message must be','个字符':'characters','浅色模式':'Light mode','深色模式':'Dark mode','账户信息':'Account info','工具箱':'Toolbox','正在加载…':'Loading…','当前版本':'Current version','内核版本':'Core version','要求版本':'Required version','来源':'Source','节点':'Node','检测到强制更新，请尽快联系站长升级':'Forced update detected; please upgrade soon','最新版本':'Latest version','发现新版本':'New version available','发现新版本 ':'New version ','，可在「工具箱 → 检查更新」中查看':' — open Toolbox → Check for updates','下载地址':'Download URL','打开下载地址':'Open download URL','忽略此版本':'Ignore this version','取消忽略':'Unignore','已忽略该版本':'Version ignored','已取消忽略':'Unignored','面板未提供下载地址，请到面板查看升级方式。':'The panel did not provide a download URL; check the panel for the upgrade method.','面板未提供版本信息，无法判断是否有新版本。':'The panel did not provide version information, so a newer build cannot be determined.','检测到强制更新，请尽快升级':'Forced update detected; please upgrade soon','请通过站长提供的升级方式更新，本界面不提供在线升级。':'Update via the admin-provided upgrade; this UI does not provide online update.','当前已是最新版本。':'You are on the latest version.','进阶设置':'Advanced settings','内存限制与 Geo 数据':'Memory limits & Geo data','内存限制':'Memory limits','内核内存天花板':'Core memory ceiling','内存限制（高级）':'Memory limits (advanced)','自动':'Auto','自定义':'Custom','自定义上限 (32~1024 MB)':'Custom ceiling (32~1024 MB)','不限':'Unlimited',' 可用':' available','默认 32':'default 32','默认 50':'default 50','默认 64':'default 64','128MB':'128MB','256MB':'256MB','512MB':'512MB','1024MB':'1024MB','下面三项直接控制两个进程的 Go 运行时内存行为；不填 = 全用默认值，多数用户无需改动。':'These three control Go runtime memory for both processes; leave all blank to use defaults — most users need no change.','Web 管理界面进程（lfrouterd）的 Go 堆软上限。设太小 → 界面响应变慢、GC 频繁；设太大 → 会挤占本可留给内核的内存。':'Go heap soft limit for the web UI process (lfrouterd). Too small → sluggish UI and frequent GC; too large → steals memory from the core.','Web 进程的 GC 触发频率：数值越小越省内存、越费 CPU；越大越省 CPU、但内存涨得快。':'GC trigger frequency for the web process: lower saves memory but costs CPU; higher saves CPU but grows memory faster.','内核（实际代理流量的进程）的内存天花板，所有配额都由它推导。留空 = 全自动（按设备实际空闲内存推导，推荐）。':'Memory ceiling for the core (the process actually proxying traffic); every quota is derived from it. Blank = fully automatic (derived from free memory; recommended).','与上方「内核内存天花板」是同一个设置，改任意一处都会同步；填的数字只在设备空闲内存足够大时才会真正生效。':'Same setting as the ceiling above — editing either syncs both. A larger value only takes effect when the device has enough free memory.','内核的 GC 触发频率：数值越小越省内存、越费 CPU。内存紧张的设备可试 30~40。':'GC trigger frequency for the core: lower saves memory but costs CPU. Tight-memory devices can try 30–40.','内核会按这台设备的实际空闲内存自动推导各层配额。这里可以在自动推导之上再放宽上限（配置高的设备可调大，配置低的建议保持自动）。':'The core derives every quota from this device’s actual free memory. You may raise the ceiling above that here (raise it on powerful devices; keep Auto on weak ones).','恢复默认':'Reset to defaults','流 ':'streams ','当前：全自动推导（推荐）':'Current: fully automatic (recommended)','已选择固定上限，内核仍需重启生效':'Fixed ceiling selected; the core still needs a restart to apply','正在计算联动结果…':'Calculating linked quotas…','联动预览不可用：':'Preview unavailable: ','设备内存：':'Device memory: ','Go 堆预算：':'Go heap budget: ','UDP 会话（NAT）：全局 ':'UDP sessions (NAT): total ','隔离隧道会话：live ':'Tunnel sessions: live ','TCP 连接：全局 ':'TCP connections: total ','单设备 ':'per device ','（受设备空闲内存限制，上限未生效）':'(limited by free device memory; ceiling not in effect)','不限':'Unlimited',' 可用':' available','设置 web/内核 Go 堆软限制（GOMEMLIMIT），0 = 使用默认值。修改后内核需重启生效。':'Set web/core Go heap soft limits (GOMEMLIMIT); 0 = default. Core changes need a restart.','web 堆上限 (MB)':'Web heap limit (MB)','web GOGC (%)':'Web GOGC (%)','内核 GOGC (%)':'Core GOGC (%)','保存内存设置':'Save memory settings','已保存；web 进程即时生效，内核需重启生效':'Saved; web applies live, core needs restart','已清空为默认值，点击保存后生效':'Cleared to defaults; click save to apply','Geo 数据':'Geo data','精简版约 0.8MB（适合小存储设备），完整版约 13MB（全球 IP 库）。切换后需重启内核。':'Lite ~0.8MB (small storage), full ~13MB (global IP). Restart core after switching.','完整版':'Full','精简版':'Lite','保存 Geo 设置':'Save geo settings','已保存：':'Saved: ','点击下方按钮重启内核生效':'click below to restart the core','重启内核生效':'Restart core to apply','重启内核将短暂中断代理连接，确认？':'Restarting the core briefly interrupts proxy connections. Continue?','内核重启中…':'Restarting core…','内核已重启，新设置生效':'Core restarted; new settings applied',
  '订阅已到期':'Subscription expired','您的订阅已过期，续费后即可继续使用。':'Your subscription has expired. Renew it to continue.','流量已用完':'Traffic used up','您的流量已用完，续费后即可继续使用。':'Your traffic has been used up. Renew it to continue.','设备数量已达上限':'Device limit reached','您的在线设备数量已达上限，请在用户中心解绑闲置设备。':'Your online devices reached the limit. Please unbind unused devices in user center.','设备数量已超出上限':'Device over limit','您的设备已绑定 ':'Your bound devices: ',' 台，超出上限 ':' · limit ',' 台，已无法连接节点。请前往用户中心解绑设备后重试。':' — over the limit, cannot connect to nodes. Please unbind devices in User Center.','去商店购买':'Go to shop','去设备管理':'Go to device management','稍后':'Later','订阅即将到期':'Subscription expiring soon','您的订阅将在 ':'Your subscription expires in ',' 天后到期，请及时续费。':' day(s). Please renew in time.','流量即将用完':'Traffic almost used up','您的剩余流量已不足 ':'Your remaining traffic is below ','%，请留意使用。':'%. Please use it wisely.',
  '立即订阅':'Subscribe','我的钱包':'Wallet','订单记录':'Order records','邀请管理':'Invites','邀请链接':'Invite link','邀请码':'Invite code','佣金说明':'Commission','暂无订单':'No orders','订阅已刷新':'Subscription refreshed','正在更新订阅…':'Updating subscription…','正在拉取订阅…':'Pulling subscription…','订阅拉取失败：':'Subscription pull failed: ',
  '确认订阅':'Confirm subscription','应用':'Apply','确认支付':'Pay now','扫码支付':'Scan to pay','我已支付':'I have paid','请选择支付方式':'Please select a payment method','暂无可用支付方式':'No payment method available','优惠码无效':'Invalid coupon','支付成功':'Payment successful','您当前有未过期的订阅，购买不同套餐将覆盖现有订阅。':'You have an active subscription; buying another plan will replace it.','存在未完成的订单，请到订单记录处理。':'There is a pending order; finish it in order records.','正在打开支付…':'Opening payment…','该订单正在支付中，请查看已打开的支付页面完成支付；如长时间未支付可取消订单后重新购买':'This order is being paid; complete it in the opened payment page, or cancel and retry later.',
  '连点 5 次进入验证模式':'Tap 5 times for verification mode',' (剩余解绑 ':' (unbinds left ',
  /* 补漏：这些是 t() 直调但字典先前缺失的条目（静态文本由 walker 处理，不经 t()）。 */
  '订单号':'Order No.','下单时间':'Order time','主机名':'Hostname','代理模式':'Proxy mode','流量':'Traffic','网络错误':'Network error','操作失败，请重试':'Operation failed, please try again','图片上传中…':'Uploading image…','图片已附加':'Image attached','这是一条测试消息':'This is a test message',
  '香港':'Hong Kong','台湾':'Taiwan','日本':'Japan','美国':'United States','新加坡':'Singapore',
  '中国大陆':'Mainland China','韩国':'South Korea','英国':'United Kingdom','加拿大':'Canada',
  '澳大利亚':'Australia','德国':'Germany','法国':'France','荷兰':'Netherlands','意大利':'Italy',
  '西班牙':'Spain','印度':'India','巴西':'Brazil','俄罗斯':'Russia','土耳其':'Türkiye','泰国':'Thailand',
  '马来西亚':'Malaysia','印度尼西亚':'Indonesia','越南':'Vietnam','菲律宾':'Philippines','阿根廷':'Argentina',
  '墨西哥':'Mexico','南非':'South Africa','波兰':'Poland','瑞典':'Sweden','瑞士':'Switzerland','芬兰':'Finland',
  '丹麦':'Denmark','挪威':'Norway','爱尔兰':'Ireland','新西兰':'New Zealand',
  '购买须知':'Purchase notice','知道了':'Got it','支付须知':'Payment notice','输入优惠码':'Enter coupon code','原价 ':'Original ','订单已完成支付':'Order completed','微信扫码支付':'WeChat pay','请使用微信「扫一扫」完成支付':'Scan with WeChat to complete payment','订单已取消':'Order cancelled',
  '续费套餐':'Renew plan','重置流量':'Reset traffic','确认重置流量':'Confirm traffic reset','此操作将重置已使用的流量，但并不会增加订阅时长！':'This resets used traffic but does NOT extend the subscription!','不建议到期日(流量重置日)将近的购买！是否继续？':'Avoid buying near expiry/reset day. Continue?','重置仅影响已使用流量，不会延长订阅有效期':'Reset only affects used traffic, not the expiry.','当前订阅不支持流量重置':'Traffic reset is not supported for this subscription','没有可续费的订阅':'No renewable subscription','当前套餐暂未开放续费':'Renewal is not available for this plan','没有可重置的订阅':'No resettable subscription','已取消':'Cancelled','确定':'OK',
  '此操作将会':'This operation will ','扣除一个自然计费月的订阅时长':'deduct one natural billing month of subscription duration','，并清零您的当月已使用流量。':', and reset your used traffic this month.','您当前的剩余订阅有效期为':'Your current remaining subscription validity is',' 月，':' month(s), ','点击「我知道了」立即执行！':'Click "I understand" to execute immediately!','您当前剩余订阅有效期不足':'Your current remaining subscription validity is less than',' 个月，不能使用此功能，避免扣除时长后立即到期！':' month(s); this feature cannot be used to avoid immediate expiry after deduction!','此操作将会清零您当月已使用的流量，':'This operation will clear your used traffic this month, ','但并不会延长您的订阅有效期！':'but will NOT extend your subscription expiry!','不建议到期日(流量重置日)临近时购买！':'It is not recommended to buy near the expiry (traffic reset day)!','本月周期剩余':'Current period has ',' 天，':' day(s) left, ','是否继续？':'Continue?','到期日(流量重置日)太近，不允许重置流量！避免浪费资金':'The expiry (traffic reset day) is too close. Traffic reset is not allowed; avoid wasting money!','不允许重置':'Reset not allowed',
  '1、已有未过期订阅时，购买同等级订阅<strong>会被视为续费并追加订阅时长</strong>。':'1. Buying the same tier with an active subscription <strong>renews and extends the duration</strong>.',
  '2、<strong>续费不会重置当月已使用流量</strong>，流量用完后需另行购买重置流量包。':'2. <strong>Renewal does not reset used traffic</strong>; buy a reset pack when traffic runs out.',
  '3、购买不同等级订阅会<strong>覆盖当前订阅</strong>，请谨慎选择。':'3. Buying a different tier <strong>replaces the current subscription</strong>. Choose carefully.',
  '4、重置流量包会清零当期已使用流量，但<strong>不会延长订阅到期日</strong>，到期日临近时不建议购买。':'4. A reset pack clears used traffic but <strong>does not extend the expiry</strong>; avoid it near expiry.',
  '5、常规套餐每月在订单日<strong>自动重置流量</strong>，未用完的流量不会累积到下个月。':'5. Regular plans <strong>auto-reset traffic</strong> on the monthly order day; leftover traffic does not roll over.',
  '6、续费、新开通或重置流量后请等待约<strong>5 分钟</strong>再连接节点，并建议重启设备。':'6. Wait about <strong>5 minutes</strong> after renewing/activating/resetting before connecting, and restart your device.',
  '1、<strong>本站使用国际收费渠道，实际付款金额可能随实时汇率浮动。</strong>':'1. <strong>This site uses international payment channels; the amount may fluctuate with exchange rates.</strong>',
  '2、购买前请务必确保您熟悉 PC/Mac、移动设备等基础操作，并有阅读理解文字和图片的基础能力，能看懂本站的图文教程。':'2. Make sure you are familiar with basic PC/Mac and mobile operations and can read the tutorials before purchasing.',
  '3、如您无法阅读理解教程，请以您的具体设备型号及具体故障信息在搜索引擎获取相关案例及解决信息。':'3. If you cannot understand the tutorials, search using your device model and the error you see.',
  '4、<strong>在确保本站节点正常的前提下，本站不会因教程的理解问题提供技术支持，不因个人不会使用、或超出价格预期的要求而退款；请您务必知晓！您所购买的是线路节点服务，而非专业技术服务。</strong>':'4. <strong>Provided nodes work, no support or refund for tutorial comprehension issues or price expectations. What you buy is node service, not professional technical service.</strong>',
  '您已有一个有效订阅':'You already have an active subscription','购买不同的订阅将会覆盖当前订阅。不可恢复，请谨慎选择！':'Buying a different plan will replace your current subscription. This cannot be undone.','折抵逻辑会按最近一次付款金额 ÷ 购买月份 × 剩余月份结算残值并抵扣新订单，如有多余金额会退回余额。':'The offset uses your last payment ÷ months × remaining months as credit toward the new order; any surplus is refunded to balance.','已使用时间未满一个月也按一个月计算。':'Partial months count as a full month.',
  '使用次数：':'Usage: ','套餐：':'Plans: ','周期：':'Periods: ',' 张可用优惠券':' coupon(s) available','本年度还可使用 ':'Remaining this year: ','累计还可使用 ':'Remaining total: ',' 次':' time(s)','不限次数':'Unlimited','已用完':'Used up','全部套餐':'All plans','全部周期':'All periods','优惠码 ':'Coupon ',' 已复制':' copied',
  '简单模式':'Simple mode','分流模式':'Split mode','全局模式':'Global mode','全局代理':'Global proxy','自动选择':'Auto select','切换节点':'Switch node','切换节点关闭旧连接':'Close old connections on switch','切换节点后立即断开该策略组已建立的连接，让新节点马上生效；其它分组与直连不受影响。':'Drops the connections that policy group already established, so the new node takes effect at once. Other groups and direct traffic are left alone.','切换节点时将关闭该组旧连接':'Old connections of that group will be closed on switch','切换节点时保留旧连接':'Old connections are kept after switching','会话共享':'Session sharing','让一个内核会话同时承载多条连接，减少向节点新建 TCP 会话的数量。关闭后每条连接独占一个会话。只对之后建立的连接生效，可随时切回；内存压力升高时内核会自动上调。':'Lets one core session carry several connections, cutting how many TCP sessions the router opens towards the nodes. When off, each connection gets its own session. Applies to connections opened afterwards and can be switched back at any time; the core raises it automatically under memory pressure.','已开启会话共享':'Session sharing enabled','已关闭会话共享':'Session sharing disabled','当前每会话最多 ':'Up to ',' 条连接':' connections per session','设备管理':'Device manager','局域网设备黑白名单':'LAN device allow/block list','白名单非空时，只有名单内的设备走代理；名单为空时所有设备走代理，名单内的设备则直连。选「走代理」会同时写入设备的 IP 与 MAC，MAC 条目对 IPv6 也生效。':'While the allow list is non-empty only the listed devices use the proxy; when it is empty every device uses the proxy except the blocked ones. Choosing "Proxy" stores both the IP and the MAC, and a MAC entry covers IPv6 as well.','当前模式':'Current mode','白名单模式（仅名单内代理）':'Allow list (listed devices only)','黑名单模式（全部代理）':'Block list (all devices proxied)','局域网设备':'LAN devices','未发现设备（设备需近期有网络活动）':'No devices found (they must have been active recently)','名单条目':'List entries','白名单':'Allow list','黑名单':'Block list','IP、网段或 MAC':'IP, subnet or MAC','加白名单':'Allow','加黑名单':'Block','P2P 保护':'P2P protection','单设备 UDP 并发阈值':'Per-device UDP concurrency','保存':'Save','某台设备的 UDP 并发超过该值就判定为 P2P/下载类：它的 UDP 直连、不进内核，P2P 停下 10 分钟后自动恢复代理。实测普通设备只有个位数并发，默认 120；填 0 关闭该保护。':'A device whose UDP concurrency exceeds this value is treated as P2P/download traffic: its UDP goes direct instead of entering the core, and proxying resumes 10 minutes after the P2P stops. Ordinary devices measured only single-digit concurrency; the default is 120, and 0 disables the protection.','暂无':'None','默认':'Default','走代理':'Proxy','不代理':'Direct','已设为走代理':'Set to proxy','已设为不代理':'Set to direct','已恢复默认':'Reset to default','已添加':'Added','已删除':'Removed','请输入 IP、网段或 MAC':'Enter an IP, subnet or MAC','请输入数字':'Enter a number','已保存':'Saved','只代理常用端口（P2P 保护）':'Proxy common ports only (P2P protection)','建议保持开启。只让 22/80/443/8080/8443 等常用端口走代理，P2P、BT 及游戏语音使用的随机高位端口直连、不进内核。关闭后所有端口都走代理，P2P 会占用大量内核内存，可能导致设备上网卡顿或超时。':'Recommended: keep this on. Only well-known ports such as 22/80/443/8080/8443 are proxied; the random high ports used by P2P, BitTorrent and game voice chat stay direct and never enter the core. When off, every port goes through the proxy: P2P then consumes a large amount of core memory, which can make devices time out or stutter.','可选限制，默认关闭：只让 22/80/443/8080/8443 等常用端口走代理，其它端口（含 P2P、游戏语音）直连。正常上网的端口也可能很杂，所以不建议开启；P2P 的保护已由「设备管理」里的 UDP 并发阈值与内核资源上限负责。':'Optional restriction, off by default: only ports such as 22/80/443/8080/8443 are proxied while everything else (including P2P and game voice chat) stays direct. Ordinary browsing also uses all kinds of ports, so this is not recommended; P2P is already handled by the UDP concurrency threshold and the core socket cap in the device manager.','已开启：只代理常用端口':'Enabled: only common ports are proxied','已关闭：所有端口都走代理':'Disabled: every port is proxied','网络检测':'Network detection','访问检查':'Access check','内网 IP':'LAN IP','内存信息':'Memory','服务端口':'Service ports','快速操作':'Quick actions','重启内核':'Restart core','更新订阅':'Update subscription','混合':'Mixed','控制器':'Controller','内核 API':'Core API','负载':'Load','网络异常':'Network error','无网络':'No network','节点信息':'Node info','检测':'Detect','测试延时':'Test latency','剩余 ':'Remaining ','主题颜色':'Theme color','展开':'Expand','收起':'Collapse','于 ':'In ',' 日后重置流量':' days','今日重置流量':'Resets today','成功':'Success','失败':'Failed','复制失败':'Copy failed','无':'None','超时':'Timeout','百度搜索':'Baidu','网易云音乐':'NetEase Music','连接正常':'Connected','连接异常':'Failed','正在准备支付':'Preparing payment','正在打开在线客服':'Opening live chat'
};
function currentLang(){
  var lang;
  try{lang=localStorage.getItem('router_lang')}catch(_){}
  if(!lang)lang=(navigator.language||'zh-CN').toLowerCase().indexOf('en')===0?'en':'zh';
  return lang==='en'?'en':'zh';
}
/* Translate a dynamic string; zh returns the source unchanged. */
function t(s){
  if(currentLang()!=='en')return s;
  return I18N_EN[s]!=null?I18N_EN[s]:s;
}
function applyI18n(){
  var en=currentLang()==='en';
  document.documentElement.lang=en?'en':'zh-CN';
  var btn=$('btn-lang');
  if(btn)btn.textContent=en?'中文':'EN';
  var dict=I18N_EN;
  // Translate static text nodes (skip script/style and dynamic containers).
  // First call stores the original text on the node so switching back to
  // zh-CN restores it exactly (no one-way translation).
  var walker=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT,{acceptNode:function(n){
    if(!n.nodeValue||!n.nodeValue.trim())return NodeFilter.FILTER_REJECT;
    if(n.parentElement&&(n.parentElement.closest('script')||n.parentElement.closest('style')||n.parentElement.closest('#notice')))return NodeFilter.FILTER_REJECT;
    return NodeFilter.FILTER_ACCEPT;
  }});
  var nodes=[];
  while(walker.nextNode())nodes.push(walker.currentNode);
  nodes.forEach(function(n){
    var text=n.nodeValue.trim();
    if(n.__origI18n==null)n.__origI18n=n.nodeValue;
    if(dict[text]!=null)n.nodeValue=en?n.__origI18n.replace(text,dict[text]):n.__origI18n;
  });
  // Translate attributes (title/placeholder) bidirectionally.
  document.querySelectorAll('[title],[placeholder]').forEach(function(el){
    if(!el.__origAttrs)el.__origAttrs={};
    ['title','placeholder'].forEach(function(attr){
      var v=el.getAttribute(attr);
      if(el.__origAttrs[attr]==null)el.__origAttrs[attr]=v;
      var orig=el.__origAttrs[attr]||v;
      if(dict[orig]!=null)el.setAttribute(attr,en?dict[orig]:orig);
    });
  });
}
document.addEventListener('DOMContentLoaded',init);
</script>
</body>
</html>`
